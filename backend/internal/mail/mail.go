// Package mail sends plain-text notifications over SMTP.
//
//	request ──► Postausgang.Einreihen ──► queue (bounded) ──► worker ──► SMTP
//	                 (never blocks)                       retries 3×, logged
//
// Messages are plain text (no HTML, no tracking). Header values are
// checked for line breaks (header injection); addresses are parsed with
// net/mail. The SMTP connection uses STARTTLS or implicit TLS; plaintext is
// only allowed when explicitly configured (development with Mailpit).
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Nachricht is one plain-text mail to one recipient.
type Nachricht struct {
	An      string // address, optionally with display name
	Betreff string
	Text    string
	// Art categorises the message for logs and metrics (zuweisung, erwaehnung, erinnerung, test).
	Art string
}

// Config of the SMTP relay.
type Config struct {
	Host     string
	Port     int    // default 587
	User     string // empty = no authentication
	Password string
	Absender string // From, e.g. "Grisma <grisma@example.org>"
	TLS      string // starttls (default) | tls | none
	Timeout  time.Duration
}

var ErrUngueltig = errors.New("mail: invalid message")

// SMTP sends messages synchronously.
type SMTP struct {
	cfg   Config
	von   *mail.Address
	dial  func(ctx context.Context, network, addr string) (net.Conn, error)
	nonce func() string
}

func NewSMTP(cfg Config) (*SMTP, error) {
	if cfg.Host == "" {
		return nil, errors.New("mail: host required")
	}
	if cfg.Port == 0 {
		cfg.Port = 587
	}
	if cfg.TLS == "" {
		cfg.TLS = "starttls"
	}
	if cfg.TLS != "starttls" && cfg.TLS != "tls" && cfg.TLS != "none" {
		return nil, fmt.Errorf("mail: TLS must be starttls, tls or none")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 20 * time.Second
	}
	von, err := mail.ParseAddress(cfg.Absender)
	if err != nil {
		return nil, fmt.Errorf("mail: sender: %w", err)
	}
	d := &net.Dialer{Timeout: cfg.Timeout}
	return &SMTP{cfg: cfg, von: von, dial: d.DialContext, nonce: func() string {
		b := make([]byte, 12)
		_, _ = rand.Read(b)
		return hex.EncodeToString(b)
	}}, nil
}

// bauen renders the message (RFC 5322, UTF-8, quoted-printable).
func (s *SMTP) bauen(n Nachricht, an *mail.Address) ([]byte, error) {
	// Line breaks in a subject (e.g. from a Verbund name) would open new
	// header lines: flatten them instead of dropping the mail.
	n.Betreff = strings.Join(strings.Fields(n.Betreff), " ")
	var b bytes.Buffer
	kopf := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	kopf("From", s.von.String())
	kopf("To", an.String())
	kopf("Subject", mime.QEncoding.Encode("utf-8", n.Betreff))
	kopf("Date", time.Now().Format(time.RFC1123Z))
	domain := s.von.Address[strings.LastIndex(s.von.Address, "@")+1:]
	kopf("Message-ID", "<"+s.nonce()+"@"+domain+">")
	kopf("MIME-Version", "1.0")
	kopf("Content-Type", "text/plain; charset=utf-8")
	kopf("Content-Transfer-Encoding", "quoted-printable")
	// Automatic notification: no auto-replies, no out-of-office loops.
	kopf("Auto-Submitted", "auto-generated")
	kopf("X-Auto-Response-Suppress", "All")
	b.WriteString("\r\n")
	qp := quotedprintable.NewWriter(&b)
	text := strings.ReplaceAll(strings.ReplaceAll(n.Text, "\r\n", "\n"), "\n", "\r\n")
	if _, err := qp.Write([]byte(text)); err != nil {
		return nil, err
	}
	if err := qp.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Senden delivers one message.
func (s *SMTP) Senden(ctx context.Context, n Nachricht) error {
	an, err := mail.ParseAddress(n.An)
	if err != nil {
		return fmt.Errorf("%w: recipient", ErrUngueltig)
	}
	body, err := s.bauen(n, an)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()
	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	conn, err := s.dial(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	tlsCfg := &tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12}
	if s.cfg.TLS == "tls" {
		tc := tls.Client(conn, tlsCfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			conn.Close()
			return err
		}
		conn = tc
	}
	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if s.cfg.TLS == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("mail: server does not offer STARTTLS")
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return err
		}
	}
	if s.cfg.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.cfg.User, s.cfg.Password, s.cfg.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(s.von.Address); err != nil {
		return err
	}
	if err := c.Rcpt(an.Address); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(body); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// Sender delivers messages (SMTP or a test double).
type Sender interface {
	Senden(ctx context.Context, n Nachricht) error
}

// Postausgang queues messages so requests never wait for the mail server.
type Postausgang struct {
	sender    Sender
	log       *slog.Logger
	schlange  chan Nachricht
	Gesendet  atomic.Int64
	Fehler    atomic.Int64
	Verworfen atomic.Int64
	// beendet: the worker has finished; later mails cannot be delivered.
	beendet atomic.Bool
}

func NewPostausgang(s Sender, log *slog.Logger) *Postausgang {
	return &Postausgang{sender: s, log: log, schlange: make(chan Nachricht, 1000)}
}

// Einreihen queues a message; a full queue drops it (logged).
func (p *Postausgang) Einreihen(n Nachricht) bool {
	if p.beendet.Load() {
		p.Verworfen.Add(1)
		p.log.Warn("mail dropped: shutting down", "art", n.Art)
		return false
	}
	select {
	case p.schlange <- n:
		return true
	default:
		p.Verworfen.Add(1)
		p.log.Warn("mail dropped: queue full", "art", n.Art)
		return false
	}
}

// Platz reports whether a message can be queued now (reminders claim
// their period only when the mail will really be sent).
func (p *Postausgang) Platz() bool { return len(p.schlange) < cap(p.schlange) }

// Starten runs the worker until ctx ends; queued messages are then still
// delivered for up to 15 seconds (graceful shutdown). The returned channel
// closes when the worker has finished; wait for it before exiting.
func (p *Postausgang) Starten(ctx context.Context) <-chan struct{} {
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		for {
			select {
			case <-ctx.Done():
				p.beendet.Store(true)
				p.leeren()
				return
			case n := <-p.schlange:
				p.zustellen(ctx, n)
			}
		}
	}()
	return fertig
}

func (p *Postausgang) leeren() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for {
		select {
		case n := <-p.schlange:
			if err := p.sender.Senden(ctx, n); err != nil {
				p.Fehler.Add(1)
				p.log.Error("mail not delivered at shutdown", "art", n.Art, "err", ohneAdressen(err.Error()))
			} else {
				p.Gesendet.Add(1)
			}
		default:
			return
		}
		if ctx.Err() != nil {
			if k := len(p.schlange); k > 0 {
				p.Verworfen.Add(int64(k))
				p.log.Warn("mails not delivered at shutdown", "anzahl", k)
			}
			return
		}
	}
}

func (p *Postausgang) zustellen(ctx context.Context, n Nachricht) {
	var err error
	for versuch := range 3 {
		if err = p.sender.Senden(ctx, n); err == nil || errors.Is(err, ErrUngueltig) {
			break
		}
		select {
		case <-ctx.Done():
			// Shutting down: hand the message to the final drain.
			select {
			case p.schlange <- n:
			default:
				p.Verworfen.Add(1)
				p.log.Warn("mail dropped at shutdown: queue full", "art", n.Art)
			}
			return
		case <-time.After(time.Duration(versuch+1) * 5 * time.Second):
		}
	}
	if err != nil {
		p.Fehler.Add(1)
		// SMTP replies often quote the recipient: no addresses in the log.
		p.log.Error("mail not delivered", "art", n.Art, "err", ohneAdressen(err.Error()))
		return
	}
	p.Gesendet.Add(1)
	// No recipient address or content in the log (personal data).
	p.log.Info("mail sent", "art", n.Art)
}

// SofortSenden delivers synchronously (test mail: the person sees errors).
func (p *Postausgang) SofortSenden(ctx context.Context, n Nachricht) error {
	err := p.sender.Senden(ctx, n)
	if err == nil {
		p.Gesendet.Add(1)
	} else {
		p.Fehler.Add(1)
	}
	return err
}

var reAdresse = regexp.MustCompile(`[^\s<>"@]+@[^\s<>"@]+`)

// ohneAdressen removes e-mail addresses from log text.
func ohneAdressen(s string) string { return reAdresse.ReplaceAllString(s, "<adresse>") }
