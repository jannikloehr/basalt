// Package zeitstempel requests and checks RFC 3161 time stamps for the heads
// of the audit chain. A time stamp authority (TSA) signs the SHA-256 of a
// canonical text naming tenant, chain position and head hash, so an auditor
// can check the proof with openssl alone:
//
//	printf '%s' 'basalt-audit-v1|<tenant>|<id>|<hash hex>' > daten.txt
//	openssl ts -verify -in stempel.tsr -data daten.txt -CAfile tsa-ca.pem
package zeitstempel

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/digitorus/pkcs7"
	"github.com/digitorus/timestamp"
)

// maxAntwort limits the TSA response (token plus certificate chain).
const maxAntwort = 1 << 20

// Daten is the canonical text that is time-stamped for a chain head.
func Daten(tenant string, letzteID int64, hash []byte) []byte {
	return []byte("basalt-audit-v1|" + tenant + "|" + strconv.FormatInt(letzteID, 10) + "|" + hex.EncodeToString(hash))
}

// Kette tells how far the TSA certificate was checked.
type Kette string

const (
	// KetteGeprueft: signature and certificate chain up to a configured root.
	KetteGeprueft Kette = "geprueft"
	// KetteUngeprueft: signature valid with the certificate in the token; no
	// roots configured (GRC_TSA_CA), so the TSA itself is not authenticated.
	KetteUngeprueft Kette = "ungeprueft"
)

// Client requests time stamps from one TSA.
type Client struct {
	URL string
	// Roots of the TSA certificate chain (optional).
	Roots *x509.CertPool
	// Basic auth for TSAs that need an account (optional).
	Benutzer, Passwort string
	HTTP               *http.Client
}

// New returns a client; caFile is an optional PEM bundle with the TSA roots.
func New(url, caFile string) (*Client, error) {
	c := &Client{URL: url, HTTP: &http.Client{Timeout: 15 * time.Second}}
	if caFile != "" {
		pemData, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("TSA-CA: %w", err)
		}
		c.Roots = x509.NewCertPool()
		if !c.Roots.AppendCertsFromPEM(pemData) {
			return nil, fmt.Errorf("TSA-CA %s: kein Zertifikat gefunden", caFile)
		}
	}
	return c, nil
}

// Stempel is a checked time stamp.
type Stempel struct {
	Antwort []byte // DER TimeStampResp as received
	Zeit    time.Time
	Kette   Kette
}

// Stempeln requests a time stamp for daten and checks the answer.
func (c *Client) Stempeln(ctx context.Context, daten []byte) (*Stempel, error) {
	digest := sha256.Sum256(daten)
	nonce, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 64))
	if err != nil {
		return nil, err
	}
	anfrage, err := (&timestamp.Request{HashAlgorithm: crypto.SHA256, HashedMessage: digest[:], Certificates: true, Nonce: nonce}).Marshal()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(anfrage))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/timestamp-query")
	req.Header.Set("Accept", "application/timestamp-reply")
	if c.Benutzer != "" {
		req.SetBasicAuth(c.Benutzer, c.Passwort)
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("TSA antwortet %s", res.Status)
	}
	antwort, err := io.ReadAll(io.LimitReader(res.Body, maxAntwort+1))
	if err != nil {
		return nil, err
	}
	if len(antwort) > maxAntwort {
		return nil, errors.New("TSA-Antwort zu groß")
	}
	st, ts, err := Pruefen(antwort, daten, c.Roots)
	if err != nil {
		return nil, err
	}
	if ts.Nonce == nil || ts.Nonce.Cmp(nonce) != 0 {
		return nil, errors.New("TSA-Antwort: Nonce passt nicht zur Anfrage")
	}
	return st, nil
}

// Pruefen checks a stored response: valid signature, the hash of daten,
// and, with roots, the certificate chain.
func Pruefen(antwort, daten []byte, roots *x509.CertPool) (*Stempel, *timestamp.Timestamp, error) {
	ts, err := timestamp.ParseResponse(antwort)
	if err != nil {
		return nil, nil, fmt.Errorf("TSA-Antwort: %w", err)
	}
	digest := sha256.Sum256(daten)
	if ts.HashAlgorithm != crypto.SHA256 || !bytes.Equal(ts.HashedMessage, digest[:]) {
		return nil, nil, errors.New("TSA-Antwort: Zeitstempel gilt nicht für diesen Kettenkopf")
	}
	st := &Stempel{Antwort: antwort, Zeit: ts.Time, Kette: KetteUngeprueft}
	if roots != nil {
		p7, err := pkcs7.Parse(ts.RawToken)
		if err != nil {
			return nil, nil, fmt.Errorf("TSA-Token: %w", err)
		}
		if err := p7.VerifyWithChain(roots); err != nil {
			return nil, nil, fmt.Errorf("TSA-Zertifikat nicht vertrauenswürdig: %w", err)
		}
		st.Kette = KetteGeprueft
	}
	return st, ts, nil
}
