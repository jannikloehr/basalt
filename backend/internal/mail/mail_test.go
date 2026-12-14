package mail

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"mime/quotedprintable"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSMTP accepts one connection per message and records the DATA part.
type fakeSMTP struct {
	ln    net.Listener
	mu    sync.Mutex
	mails []string
	rcpt  []string
}

func starteFake(t *testing.T) *fakeSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{ln: ln}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.bedienen(c)
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return f
}

func (f *fakeSMTP) bedienen(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	w := func(s string) { io.WriteString(c, s+"\r\n") }
	w("220 fake")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			w("250-fake")
			w("250 8BITMIME")
		case strings.HasPrefix(cmd, "MAIL"):
			w("250 ok")
		case strings.HasPrefix(cmd, "RCPT"):
			f.mu.Lock()
			f.rcpt = append(f.rcpt, strings.TrimSpace(line))
			f.mu.Unlock()
			w("250 ok")
		case cmd == "DATA":
			w("354 go")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			f.mu.Lock()
			f.mails = append(f.mails, b.String())
			f.mu.Unlock()
			w("250 queued")
		case cmd == "QUIT":
			w("221 bye")
			return
		default:
			w("250 ok")
		}
	}
}

func TestSenden(t *testing.T) {
	f := starteFake(t)
	_, port, _ := net.SplitHostPort(f.ln.Addr().String())
	var p int
	for _, ch := range port {
		p = p*10 + int(ch-'0')
	}
	s, err := NewSMTP(Config{Host: "127.0.0.1", Port: p, Absender: "Basalt <basalt@example.org>", TLS: "none"})
	if err != nil {
		t.Fatal(err)
	}
	err = s.Senden(context.Background(), Nachricht{An: "Eva Müller <eva@example.org>", Betreff: "Neue Aufgabe: Ü-Test", Text: "Hallo Eva,\nzwei Zeilen = ok.", Art: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.mails) != 1 || !strings.Contains(f.rcpt[0], "<eva@example.org>") {
		t.Fatalf("mails %v rcpt %v", f.mails, f.rcpt)
	}
	m := f.mails[0]
	for _, want := range []string{"Subject: =?utf-8?q?Neue_Aufgabe:_=C3=9C-Test?=", "Auto-Submitted: auto-generated", "Content-Type: text/plain; charset=utf-8"} {
		if !strings.Contains(m, want) {
			t.Errorf("missing %q in\n%s", want, m)
		}
	}
	body := m[strings.Index(m, "\r\n\r\n")+4:]
	text, _ := io.ReadAll(quotedprintable.NewReader(strings.NewReader(body)))
	if !strings.Contains(string(text), "zwei Zeilen = ok.") {
		t.Errorf("body: %q", text)
	}

	// Line breaks in the subject cannot open new header lines.
	if err := s.Senden(context.Background(), Nachricht{An: "eva@example.org", Betreff: "x\r\nBcc: alle@example.org", Text: "t"}); err != nil {
		t.Fatal(err)
	}
	if m := f.mails[1]; strings.Contains(m, "\r\nBcc:") {
		t.Errorf("header injection: %q", m[:200])
	}
	if err := s.Senden(context.Background(), Nachricht{An: "kein@@adresse", Betreff: "x", Text: "t"}); !errors.Is(err, ErrUngueltig) {
		t.Errorf("bad recipient: %v", err)
	}
	if len(f.mails) != 2 {
		t.Errorf("mails: %d", len(f.mails))
	}
	if got := ohneAdressen("550 5.1.1 <eva@example.org>: Recipient rejected"); strings.Contains(got, "eva@") {
		t.Errorf("address in log: %s", got)
	}

	// Queue: delivered asynchronously.
	po := NewPostausgang(s, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	po.Starten(ctx)
	po.Einreihen(Nachricht{An: "eva@example.org", Betreff: "Erinnerung", Text: "t", Art: "erinnerung"})
	for i := 0; i < 50 && po.Gesendet.Load() == 0; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if po.Gesendet.Load() != 1 {
		t.Errorf("queued mail not sent: %d sent, %d failed", po.Gesendet.Load(), po.Fehler.Load())
	}

	// Shutdown: a queue with mails is drained before the worker ends.
	po2 := NewPostausgang(s, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2() // already stopping: everything goes through the final drain
	for range 3 {
		if !po2.Einreihen(Nachricht{An: "eva@example.org", Betreff: "x", Text: "t", Art: "zuweisung"}) {
			t.Fatal("queue rejected a mail")
		}
	}
	select {
	case <-po2.Starten(ctx2):
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not finish")
	}
	if po2.Gesendet.Load() != 3 {
		t.Errorf("drained: %d sent, %d failed", po2.Gesendet.Load(), po2.Fehler.Load())
	}
}

func TestKonfiguration(t *testing.T) {
	if _, err := NewSMTP(Config{Host: "x", Absender: "keine adresse"}); err == nil {
		t.Error("invalid sender accepted")
	}
	if _, err := NewSMTP(Config{Host: "x", Absender: "a@b.de", TLS: "ssl3"}); err == nil {
		t.Error("invalid TLS mode accepted")
	}
	s, err := NewSMTP(Config{Host: "x", Absender: "a@b.de"})
	if err != nil || s.cfg.Port != 587 || s.cfg.TLS != "starttls" {
		t.Errorf("defaults: %+v %v", s, err)
	}
}
