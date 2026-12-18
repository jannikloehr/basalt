package zeitstempel_test

import (
	"context"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/digitorus/timestamp"

	"github.com/jannikloehr/grisma/backend/internal/zeitstempel"
	"github.com/jannikloehr/grisma/backend/internal/zeitstempel/zeitstempeltest"
)

func TestStempeln(t *testing.T) {
	tsa := zeitstempeltest.NeueTSA(t)
	daten := zeitstempel.Daten("muster", 42, make([]byte, 32))
	if got := string(daten); got != "basalt-audit-v1|muster|42|"+strings.Repeat("0", 64) {
		t.Fatalf("Daten: %q", got)
	}
	ctx := context.Background()

	c := &zeitstempel.Client{URL: tsa.Server.URL, Roots: tsa.Roots}
	st, err := c.Stempeln(ctx, daten)
	if err != nil {
		t.Fatal(err)
	}
	if st.Kette != zeitstempel.KetteGeprueft || time.Since(st.Zeit) > time.Minute {
		t.Errorf("Stempel: %+v", st)
	}
	// The stored answer can be checked again later, also without roots.
	if _, _, err := zeitstempel.Pruefen(st.Antwort, daten, tsa.Roots); err != nil {
		t.Errorf("Prüfen: %v", err)
	}
	if st2, _, err := zeitstempel.Pruefen(st.Antwort, daten, nil); err != nil || st2.Kette != zeitstempel.KetteUngeprueft {
		t.Errorf("Prüfen ohne Roots: %v %+v", err, st2)
	}
	// Another head (recomputed chain) does not match the stamp.
	if _, _, err := zeitstempel.Pruefen(st.Antwort, zeitstempel.Daten("muster", 42, []byte(strings.Repeat("x", 32))), nil); err == nil {
		t.Error("Stempel passt zu anderem Hash")
	}
	// Foreign roots: the TSA is not trusted.
	fremd := zeitstempeltest.NeueTSA(t)
	if _, _, err := zeitstempel.Pruefen(st.Antwort, daten, fremd.Roots); err == nil {
		t.Error("fremde CA akzeptiert")
	}
	// Tampered bytes break the signature.
	kaputt := append([]byte(nil), st.Antwort...)
	kaputt[len(kaputt)-10] ^= 0xff
	if _, _, err := zeitstempel.Pruefen(kaputt, daten, nil); err == nil {
		t.Error("manipulierte Antwort akzeptiert")
	}
}

func TestStempelnLehntFalscheAntwortenAb(t *testing.T) {
	ctx := context.Background()
	daten := zeitstempel.Daten("muster", 1, make([]byte, 32))

	tsa := zeitstempeltest.NeueTSA(t)
	tsa.Manipulieren = func(ts *timestamp.Timestamp) { ts.Nonce = big.NewInt(7) }
	if _, err := (&zeitstempel.Client{URL: tsa.Server.URL}).Stempeln(ctx, daten); err == nil || !strings.Contains(err.Error(), "Nonce") {
		t.Errorf("falsche Nonce: %v", err)
	}
	tsa.Manipulieren = func(ts *timestamp.Timestamp) { ts.HashedMessage = make([]byte, 32) }
	if _, err := (&zeitstempel.Client{URL: tsa.Server.URL}).Stempeln(ctx, daten); err == nil {
		t.Error("fremder Hash akzeptiert")
	}
	fehler := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusServiceUnavailable)
	}))
	defer fehler.Close()
	if _, err := (&zeitstempel.Client{URL: fehler.URL}).Stempeln(ctx, daten); err == nil {
		t.Error("Fehlerstatus akzeptiert")
	}
}

// TestEchteTSA checks interoperability with a real time stamp authority:
// GRC_TSA_LIVE_URL=http://timestamp.digicert.com go test ./internal/zeitstempel/
// Only the hash of a test string is sent.
func TestEchteTSA(t *testing.T) {
	u := os.Getenv("GRC_TSA_LIVE_URL")
	if u == "" {
		t.Skip("GRC_TSA_LIVE_URL not set")
	}
	c := &zeitstempel.Client{URL: u, HTTP: &http.Client{Timeout: 20 * time.Second}}
	daten := zeitstempel.Daten("grisma-test", 1, make([]byte, 32))
	st, err := c.Stempeln(context.Background(), daten)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(st.Zeit); d < -time.Minute || d > time.Minute {
		t.Errorf("TSA-Zeit weicht ab: %v", st.Zeit)
	}
	if _, _, err := zeitstempel.Pruefen(st.Antwort, daten, nil); err != nil {
		t.Errorf("erneute Prüfung: %v", err)
	}
	t.Logf("%s: %v, %d Bytes", u, st.Zeit, len(st.Antwort))
}
