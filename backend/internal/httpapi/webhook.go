package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Webhooks notify another system of changes. A notification names the
// changed object, its type, the action and the Verbund – no contents and no
// person (see migration 00047). Only objects of Verbünde a person without
// special rights could see are reported: restricted Verbünde stay silent,
// like for API tokens. Delivery is at least once: the cursor moves after a
// 2xx answer, so a receiver must tolerate repeated events (event id).

// webhookTypen are the object types a webhook can report: the contents of
// an information domain. Tenant-wide records (incidents, groups, tokens,
// NIS2) and comments are never sent.
var webhookTypen = []string{
	"informationsverbund", "zielobjekt", "beziehung", "schutzbedarf", "umsetzung", "nachweis",
	"risiko", "risiko_objekt", "modellierung_ausnahme", "verbund_katalog", "soa_eintrag",
	"tisax_bewertung", "bia", "bcm_ressource", "audit_vorhaben", "audit_pruefpunkt", "verbund_stand",
}

const (
	webhookSperre  int64 = 0x62617361_6c742d77 // advisory lock "basalt-w"
	webhookStapel        = 100                 // events per request
	webhookTimeout       = 10 * time.Second
	// webhookAbschalten: consecutive failures after which a webhook is
	// switched off (with the back-off about two days).
	webhookAbschalten       = 15
	webhookMaxPause         = 6 * time.Hour
	webhookGeheimnisPraefix = "whsec_"
)

type Webhook struct {
	ID               uuid.UUID  `json:"id"`
	Name             string     `json:"name"`
	URL              string     `json:"url"`
	Ereignisse       []string   `json:"ereignisse"`
	Aktiv            bool       `json:"aktiv"`
	Version          int32      `json:"version"`
	CreatedBy        string     `json:"createdBy"`
	CreatedAt        time.Time  `json:"createdAt"`
	Fehler           int32      `json:"fehler"`
	LetzterFehler    string     `json:"letzterFehler"`
	LetzterVersuch   *time.Time `json:"letzterVersuch"`
	LetzteZustellung *time.Time `json:"letzteZustellung"`
	// Geheimnis signs the requests; returned once, right after creating.
	Geheimnis string `json:"geheimnis,omitempty"`
}

func webhookDTO(w db.ListWebhooksRow) Webhook {
	return Webhook{ID: w.ID, Name: w.Name, URL: w.Url, Ereignisse: w.Ereignisse, Aktiv: w.Aktiv, Version: w.Version,
		CreatedBy: w.CreatedBy, CreatedAt: w.CreatedAt, Fehler: w.Fehler, LetzterFehler: w.LetzterFehler,
		LetzterVersuch: zeitPtr(w.LetzterVersuch), LetzteZustellung: zeitPtr(w.LetzteZustellung)}
}

// WebhookTypen lists the reportable object types (for the form).
func (s *Server) getWebhookTypen(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, webhookTypen)
}

func (s *Server) listWebhooks(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	out := []Webhook{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		rows, err := q.ListWebhooks(r.Context(), sc.TenantID)
		for _, x := range rows {
			out = append(out, webhookDTO(x))
		}
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type WebhookInput struct {
	Name       string   `json:"name"`
	URL        string   `json:"url"`
	Ereignisse []string `json:"ereignisse"`
	Aktiv      *bool    `json:"aktiv"`
	Version    int32    `json:"version"`
}

// pruefeWebhook validates and normalises the input; "" = valid.
func (s *Server) pruefeWebhook(in *WebhookInput) string {
	in.Name, in.URL = strings.TrimSpace(in.Name), strings.TrimSpace(in.URL)
	if in.Name == "" || len([]rune(in.Name)) > 200 {
		return "Name fehlt oder ist zu lang"
	}
	if msg := s.pruefeWebhookURL(in.URL); msg != "" {
		return msg
	}
	if in.Ereignisse == nil {
		in.Ereignisse = []string{}
	}
	slices.Sort(in.Ereignisse)
	in.Ereignisse = slices.Compact(in.Ereignisse)
	for _, e := range in.Ereignisse {
		if !slices.Contains(webhookTypen, e) {
			return "Unbekannter Objekttyp: " + e
		}
	}
	return ""
}

func (s *Server) pruefeWebhookURL(raw string) string {
	u, err := url.Parse(raw)
	switch {
	case err != nil || u.Host == "" || len(raw) > 2000:
		return "Ungültige Adresse"
	case u.User != nil:
		return "Keine Zugangsdaten in der Adresse: der Empfänger prüft die Signatur"
	case u.Scheme == "https":
	case u.Scheme == "http" && s.Options.WebhookIntern:
	default:
		return "Nur https-Adressen"
	}
	if u.Fragment != "" {
		return "Ungültige Adresse"
	}
	if ip, err := netip.ParseAddr(strings.Trim(u.Hostname(), "[]")); err == nil && !s.zielErlaubt(ip) {
		return "Diese Adresse ist als Ziel gesperrt"
	}
	return ""
}

func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request) {
	var in WebhookInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if msg := s.pruefeWebhook(&in); msg != "" {
		writeProblem(w, http.StatusUnprocessableEntity, msg)
		return
	}
	roh := make([]byte, 32)
	if _, err := rand.Read(roh); err != nil {
		s.internalError(w, r, err)
		return
	}
	geheimnis := webhookGeheimnisPraefix + base64.RawURLEncoding.EncodeToString(roh)
	sc := scope(r)
	sc.Reason = "Webhook angelegt"
	var out Webhook
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		id, err := q.CreateWebhook(r.Context(), db.CreateWebhookParams{TenantID: sc.TenantID, Name: in.Name, Url: in.URL,
			Ereignisse: in.Ereignisse, CreatedBy: principal(r).Username})
		if err != nil {
			return err
		}
		if err := q.CreateWebhookZustellung(r.Context(), db.CreateWebhookZustellungParams{WebhookID: id, TenantID: sc.TenantID, Geheimnis: geheimnis}); err != nil {
			return err
		}
		x, err := q.GetWebhook(r.Context(), db.GetWebhookParams{TenantID: sc.TenantID, ID: id})
		out = webhookDTO(db.ListWebhooksRow(x))
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.log.Info("security", "event", "webhook_angelegt", "sub", sc.ActorSub, "tenant", sc.TenantID, "webhook", out.ID,
		"host", hostVon(in.URL), "request_id", middleware.GetReqID(r.Context()))
	out.Geheimnis = geheimnis
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) updateWebhook(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "not found")
		return
	}
	var in WebhookInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if msg := s.pruefeWebhook(&in); msg != "" {
		writeProblem(w, http.StatusUnprocessableEntity, msg)
		return
	}
	sc := scope(r)
	var out Webhook
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		alt, err := q.GetWebhook(r.Context(), db.GetWebhookParams{TenantID: sc.TenantID, ID: id})
		if err != nil {
			return err
		}
		aktiv := alt.Aktiv
		if in.Aktiv != nil {
			aktiv = *in.Aktiv
		}
		n, err := q.UpdateWebhook(r.Context(), db.UpdateWebhookParams{TenantID: sc.TenantID, ID: id, Version: in.Version,
			Name: in.Name, Url: in.URL, Ereignisse: in.Ereignisse, Aktiv: aktiv})
		if err != nil {
			return err
		}
		if n == 0 {
			return errVersionConflict
		}
		// Switched on again: start over with the back-off. Events since
		// switching off are delivered (the cursor stayed).
		if aktiv && !alt.Aktiv {
			if err := q.WebhookFehlerZuruecksetzen(r.Context(), db.WebhookFehlerZuruecksetzenParams{TenantID: sc.TenantID, WebhookID: id}); err != nil {
				return err
			}
		}
		x, err := q.GetWebhook(r.Context(), db.GetWebhookParams{TenantID: sc.TenantID, ID: id})
		out = webhookDTO(db.ListWebhooksRow(x))
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "not found")
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "webhook was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, out)
	}
}

func (s *Server) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "not found")
		return
	}
	sc := scope(r)
	sc.Reason = "Webhook gelöscht"
	var n int64
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		n, err = q.DeleteWebhook(r.Context(), db.DeleteWebhookParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if n == 0 {
		writeProblem(w, http.StatusNotFound, "not found")
		return
	}
	s.log.Info("security", "event", "webhook_geloescht", "sub", sc.ActorSub, "tenant", sc.TenantID, "webhook", id,
		"request_id", middleware.GetReqID(r.Context()))
	w.WriteHeader(http.StatusNoContent)
}

// WebhookTest is the result of a test delivery.
type WebhookTest struct {
	OK     bool   `json:"ok"`
	Status int    `json:"status,omitempty"`
	Fehler string `json:"fehler,omitempty"`
}

// testWebhook sends a "ping" event right away, without moving the cursor.
func (s *Server) testWebhook(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "not found")
		return
	}
	sc := scope(r)
	var hook db.GetWebhookRow
	var geheimnis string
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		if hook, err = q.GetWebhook(r.Context(), db.GetWebhookParams{TenantID: sc.TenantID, ID: id}); err != nil {
			return err
		}
		geheimnis, err = q.WebhookGeheimnis(r.Context(), db.WebhookGeheimnisParams{TenantID: sc.TenantID, WebhookID: id})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	status, err := s.webhookSenden(r.Context(), hook.Url, geheimnis, WebhookNachricht{Webhook: id, Typ: "ping",
		Ereignisse: []WebhookEreignis{}})
	out := WebhookTest{OK: err == nil, Status: status}
	if err != nil {
		out.Fehler = err.Error()
	}
	writeJSON(w, http.StatusOK, out)
}

// --- delivery ---------------------------------------------------------------

// WebhookNachricht is the body of a delivery.
type WebhookNachricht struct {
	Webhook    uuid.UUID         `json:"webhook"`
	Zustellung uuid.UUID         `json:"zustellung"`
	Typ        string            `json:"typ"` // "ereignisse" | "ping"
	Ereignisse []WebhookEreignis `json:"ereignisse"`
}

// WebhookEreignis is one change: object type and id, action, Verbund.
type WebhookEreignis struct {
	ID        int64     `json:"id"` // change log id, increasing; for de-duplication
	Zeit      time.Time `json:"zeit"`
	Typ       string    `json:"typ"`
	ObjektID  uuid.UUID `json:"objektId"`
	Aktion    string    `json:"aktion"` // create | update | delete | restore
	VerbundID uuid.UUID `json:"verbundId"`
}

// Webhooks delivers periodically. Every replica may run it: an advisory
// lock lets only one deliver at a time.
func (s *Server) Webhooks(ctx context.Context, interval time.Duration) {
	sperre, ok := s.tx.(interface {
		MitSperre(ctx context.Context, key int64, fn func() error) (bool, error)
	})
	if !ok || interval <= 0 {
		return
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if _, err := sperre.MitSperre(ctx, webhookSperre, func() error { return s.WebhookRunde(ctx, time.Now()) }); err != nil && ctx.Err() == nil {
			s.log.Error("webhooks: delivery run failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// WebhookRunde delivers the pending events of all active webhooks once.
func (s *Server) WebhookRunde(ctx context.Context, jetzt time.Time) error {
	inst := s.inst
	if inst == nil {
		var ok bool
		if inst, ok = s.tx.(InstanzRunner); !ok {
			return nil
		}
	}
	var mandanten []string
	if err := inst.Instanzweit(ctx, store.Scope{ActorSub: "system:webhook"}, func(q db.Querier) error {
		var err error
		mandanten, err = q.WebhookMandanten(ctx)
		return err
	}); err != nil {
		return err
	}
	for _, m := range mandanten {
		if err := s.webhooksMandant(ctx, m, jetzt); err != nil {
			s.log.Error("webhooks: tenant failed", "tenant", m, "err", err)
		}
	}
	return nil
}

// webhookPause is the back-off after n consecutive failures: 1, 2, 4 …
// minutes, at most webhookMaxPause.
func webhookPause(n int32) time.Duration {
	if n <= 0 {
		return 0
	}
	if n > 12 {
		return webhookMaxPause
	}
	return min(time.Duration(1<<(n-1))*time.Minute, webhookMaxPause)
}

func (s *Server) webhooksMandant(ctx context.Context, mandant string, jetzt time.Time) error {
	// Without special rights: restricted Verbünde are not visible. Each
	// step is a short transaction; the requests go out between them.
	sc := store.Scope{TenantID: mandant, ActorSub: "system:webhook", ActorName: "Webhook-Zustellung", Username: "#webhook"}
	var hooks []db.AktiveWebhooksRow
	if err := s.tx.InTenant(ctx, sc, func(q db.Querier) error {
		var err error
		hooks, err = q.AktiveWebhooks(ctx, mandant)
		return err
	}); err != nil {
		return err
	}
	for _, h := range hooks {
		if h.LetzterVersuch.Valid && h.Fehler > 0 && jetzt.Before(h.LetzterVersuch.Time.Add(webhookPause(h.Fehler))) {
			continue
		}
		if err := s.webhookZustellen(ctx, sc, h); err != nil {
			return err
		}
	}
	return nil
}

// webhookZustellen delivers the next batch of one webhook. Only database
// errors are returned; delivery errors are recorded.
func (s *Server) webhookZustellen(ctx context.Context, sc store.Scope, h db.AktiveWebhooksRow) error {
	var rows []db.WebhookEreignisseRow
	if err := s.tx.InTenant(ctx, sc, func(q db.Querier) error {
		var err error
		rows, err = q.WebhookEreignisse(ctx, db.WebhookEreignisseParams{TenantID: sc.TenantID, Cursor: h.Cursor, Anzahl: webhookStapel})
		return err
	}); err != nil || len(rows) == 0 {
		return err
	}
	msg := WebhookNachricht{Webhook: h.ID, Typ: "ereignisse", Ereignisse: []WebhookEreignis{}}
	for _, e := range rows {
		if e.Verborgen || !slices.Contains(webhookTypen, e.EntityType) ||
			(len(h.Ereignisse) > 0 && !slices.Contains(h.Ereignisse, e.EntityType)) {
			continue
		}
		msg.Ereignisse = append(msg.Ereignisse, WebhookEreignis{ID: e.ID, Zeit: e.OccurredAt, Typ: e.EntityType,
			ObjektID: e.EntityID, Aktion: e.Action, VerbundID: e.VerbundID})
	}
	var sendeFehler error
	if len(msg.Ereignisse) > 0 {
		_, sendeFehler = s.webhookSenden(ctx, h.Url, h.Geheimnis, msg)
	}
	return s.tx.InTenant(ctx, sc, func(q db.Querier) error {
		if sendeFehler == nil {
			return q.WebhookZugestellt(ctx, db.WebhookZugestelltParams{TenantID: sc.TenantID, WebhookID: h.ID,
				Cursor: rows[len(rows)-1].ID, Gesendet: len(msg.Ereignisse) > 0})
		}
		n, err := q.WebhookFehlgeschlagen(ctx, db.WebhookFehlgeschlagenParams{TenantID: sc.TenantID, WebhookID: h.ID,
			LetzterFehler: truncateRunes(sendeFehler.Error(), 500)})
		if err != nil {
			return err
		}
		s.log.Warn("webhook delivery failed", "tenant", sc.TenantID, "webhook", h.ID, "fehler", n, "err", sendeFehler)
		if n < webhookAbschalten {
			return nil
		}
		s.log.Warn("security", "event", "webhook_abgeschaltet", "tenant", sc.TenantID, "webhook", h.ID)
		return q.WebhookAbschalten(ctx, db.WebhookAbschaltenParams{TenantID: sc.TenantID, ID: h.ID})
	})
}

// webhookSignatur signs "t.body" with HMAC-SHA256, like common webhook
// providers: header "t=<unix time>,v1=<hex>". The receiver recomputes it
// and rejects old time stamps (replay).
func webhookSignatur(geheimnis string, t time.Time, body []byte) string {
	ts := strconv.FormatInt(t.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(geheimnis))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	return "t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// webhookSenden posts one message. A non-2xx answer is an error.
func (s *Server) webhookSenden(ctx context.Context, ziel, geheimnis string, msg WebhookNachricht) (int, error) {
	if m := s.pruefeWebhookURL(ziel); m != "" {
		return 0, errors.New(m)
	}
	msg.Zustellung = uuid.New()
	body, err := json.Marshal(msg)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, webhookTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ziel, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Basalt-Webhook/1")
	req.Header.Set("X-Basalt-Zustellung", msg.Zustellung.String())
	req.Header.Set("X-Basalt-Signatur", webhookSignatur(geheimnis, time.Now(), body))
	res, err := s.webhookClient().Do(req)
	if err != nil {
		// Without the address (it may carry parameters).
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, fmt.Errorf("nicht erreichbar: %w", err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return res.StatusCode, fmt.Errorf("Antwort %d", res.StatusCode)
	}
	return res.StatusCode, nil
}

// webhookClient checks every address at connect time, after name
// resolution: a host name that later resolves to an internal address (DNS
// rebinding) is caught as well. No proxy from the environment and no
// redirects, so the checked address is the one the request goes to.
func (s *Server) webhookClient() *http.Client {
	s.webhookOnce.Do(func() {
		d := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, adresse string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(adresse)
			if err != nil {
				return err
			}
			if !s.zielErlaubt(ap.Addr()) {
				return fmt.Errorf("Ziel %s gesperrt", ap.Addr())
			}
			return nil
		}}
		s.webhookHTTP = &http.Client{
			Timeout:       webhookTimeout,
			Transport:     &http.Transport{Proxy: nil, DialContext: d.DialContext, TLSHandshakeTimeout: 5 * time.Second, MaxIdleConns: 10},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	})
	return s.webhookHTTP
}

// zielErlaubt: link-local (cloud metadata), multicast and unspecified
// addresses are never targets; loopback and private networks only with
// Options.WebhookIntern (receivers in the own network).
func (s *Server) zielErlaubt(ip netip.Addr) bool {
	ip = ip.Unmap()
	switch {
	case !ip.IsValid(), ip.IsUnspecified(), ip.IsLinkLocalUnicast(), ip.IsLinkLocalMulticast(),
		ip.IsInterfaceLocalMulticast(), ip.IsMulticast():
		return false
	case ip.IsLoopback(), ip.IsPrivate(), cgnat.Contains(ip):
		return s.Options.WebhookIntern
	}
	return true
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func hostVon(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Host
	}
	return ""
}
