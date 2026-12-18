package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// Evidence files for the IT-Grundschutz-Check. Uploads are limited in size
// and type (detected from the content, not the name); downloads are always
// attachments with nosniff and a sandboxing CSP, so a file is never
// rendered in the context of the application.

const maxNachweis = 10 << 20

type Nachweis struct {
	ID            uuid.UUID  `json:"id"`
	ZielobjektID  *uuid.UUID `json:"zielobjektId"`
	AnforderungID uuid.UUID  `json:"anforderungId"`
	Dateiname     string     `json:"dateiname"`
	Mime          string     `json:"mime"`
	Groesse       int32      `json:"groesse"`
	SHA256        string     `json:"sha256"`
	Beschreibung  string     `json:"beschreibung"`
	CreatedBy     string     `json:"createdBy"`
	CreatedAt     time.Time  `json:"createdAt"`
}

// erlaubterTyp returns the MIME type for allowed evidence files, detected
// from the content; OOXML and text formats are told apart by extension.
func erlaubterTyp(name string, data []byte) (string, bool) {
	ext := strings.ToLower(filepath.Ext(name))
	sniff := http.DetectContentType(data)
	switch {
	case sniff == "application/pdf":
		return sniff, true
	case sniff == "image/png" || sniff == "image/jpeg":
		return sniff, true
	case sniff == "application/zip" && ext == ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document", true
	case sniff == "application/zip" && ext == ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", true
	case sniff == "application/zip" && ext == ".pptx":
		return "application/vnd.openxmlformats-officedocument.presentationml.presentation", true
	case strings.HasPrefix(sniff, "text/plain") && (ext == ".txt" || ext == ".csv" || ext == ".md" || ext == ".log"):
		return "text/plain; charset=utf-8", true
	}
	return "", false
}

// sichererDateiname keeps the base name and drops control and path characters.
func sichererDateiname(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	var b strings.Builder
	for _, r := range name {
		if unicode.IsControl(r) || r == '/' || r == '"' {
			continue
		}
		b.WriteRune(r)
	}
	s := strings.TrimSpace(b.String())
	if s == "" || s == "." || s == ".." {
		s = "nachweis"
	}
	return truncateRunes(s, 200)
}

func toNachweis(n db.ListNachweiseRow) Nachweis {
	return Nachweis{ID: n.ID, ZielobjektID: uuidPtr(n.ZielobjektID), AnforderungID: n.AnforderungID, Dateiname: n.Dateiname, Mime: n.Mime,
		Groesse: n.Groesse, SHA256: n.Sha256, Beschreibung: n.Beschreibung, CreatedBy: n.CreatedBy, CreatedAt: n.CreatedAt}
}

func (s *Server) listNachweise(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var anf pgtype.UUID
	if a := r.URL.Query().Get("anforderung"); a != "" {
		id, err := uuid.Parse(a)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid anforderung")
			return
		}
		anf = pgtype.UUID{Bytes: id, Valid: true}
	}
	out := []Nachweis{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		rows, err := q.ListNachweise(r.Context(), db.ListNachweiseParams{TenantID: sc.TenantID, VerbundID: vid, AnforderungID: anf})
		for _, n := range rows {
			out = append(out, toNachweis(n))
		}
		return err
	})
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) uploadNachweis(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxNachweis+1<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		writeProblem(w, http.StatusRequestEntityTooLarge, "Datei zu groß (höchstens 10 MB) oder kein multipart/form-data")
		return
	}
	defer r.MultipartForm.RemoveAll()
	anf, err := uuid.Parse(r.FormValue("anforderungId"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "anforderungId fehlt oder ist ungültig")
		return
	}
	var ziel *uuid.UUID
	if z := r.FormValue("zielobjektId"); z != "" {
		id, err := uuid.Parse(z)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "zielobjektId ist ungültig")
			return
		}
		ziel = &id
	}
	beschreibung := strings.TrimSpace(r.FormValue("beschreibung"))
	if len([]rune(beschreibung)) > 2000 {
		writeProblem(w, http.StatusUnprocessableEntity, "Beschreibung höchstens 2000 Zeichen")
		return
	}
	f, hdr, err := r.FormFile("datei")
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "Feld 'datei' fehlt")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxNachweis+1))
	if err != nil || len(data) == 0 || len(data) > maxNachweis {
		writeProblem(w, http.StatusRequestEntityTooLarge, "Datei leer oder größer als 10 MB")
		return
	}
	name := sichererDateiname(hdr.Filename)
	mime, ok := erlaubterTyp(name, data)
	if !ok {
		writeProblem(w, http.StatusUnsupportedMediaType, "Erlaubt sind PDF, PNG, JPEG, DOCX, XLSX, PPTX sowie Text (TXT, CSV, MD, LOG)")
		return
	}
	sum := sha256.Sum256(data)
	sc := scope(r)
	sc.Reason = truncate("Nachweis hochgeladen: "+name, maxReasonLen)
	p := principal(r)
	var out Nachweis
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		if _, err := q.GetAnforderung(r.Context(), anf); err != nil { // RLS: system or own catalogue
			return err
		}
		row, err := q.InsertNachweis(r.Context(), db.InsertNachweisParams{TenantID: sc.TenantID, VerbundID: vid, ZielobjektID: optUUID(ziel),
			AnforderungID: anf, Dateiname: name, Mime: mime, Groesse: int32(len(data)), Sha256: hex.EncodeToString(sum[:]),
			Beschreibung: beschreibung, CreatedBy: p.Username})
		if err != nil {
			return err
		}
		out = Nachweis{ID: row.ID, ZielobjektID: ziel, AnforderungID: anf, Dateiname: name, Mime: mime, Groesse: int32(len(data)),
			SHA256: hex.EncodeToString(sum[:]), Beschreibung: beschreibung, CreatedBy: p.Username, CreatedAt: row.CreatedAt}
		return q.InsertNachweisDatei(r.Context(), db.InsertNachweisDateiParams{NachweisID: row.ID, TenantID: sc.TenantID, Inhalt: data})
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "Informationsverbund oder Anforderung nicht gefunden")
		return
	case pgCode(err) == pgForeignKeyViolation:
		writeProblem(w, http.StatusUnprocessableEntity, "Zielobjekt gehört nicht zu diesem Informationsverbund")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) downloadNachweis(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var d db.GetNachweisDateiRow
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		d, err = q.GetNachweisDatei(r.Context(), db.GetNachweisDateiParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "Nachweis nicht gefunden")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	// Integrity: the stored checksum must still match the content.
	if sum := sha256.Sum256(d.Inhalt); hex.EncodeToString(sum[:]) != d.Sha256 {
		s.log.Error("security", "event", "nachweis_pruefsumme", "tenant", sc.TenantID, "nachweis", id)
		writeProblem(w, http.StatusInternalServerError, "Prüfsumme des Nachweises stimmt nicht")
		return
	}
	h := w.Header()
	h.Set("Content-Type", d.Mime)
	h.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", asciiName(d.Dateiname), url.PathEscape(d.Dateiname)))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "no-store")
	h.Set("Digest", "sha-256="+d.Sha256)
	_, _ = io.Copy(w, bytes.NewReader(d.Inhalt))
}

func (s *Server) deleteNachweis(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		n, err = q.DeleteNachweis(r.Context(), db.DeleteNachweisParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if n == 0 {
		writeProblem(w, http.StatusNotFound, "Nachweis nicht gefunden")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
