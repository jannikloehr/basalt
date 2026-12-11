package catalog

import (
	"bytes"
	"strings"
	"testing"
)

// Fuzzing the catalogue parsers: uploaded files must never crash the server.

func FuzzParseCatalog(f *testing.F) {
	f.Add([]byte(`{"catalog":{"uuid":"u","metadata":{"title":"T","version":"1"},"groups":[{"id":"G","title":"g","controls":[{"id":"A.1","title":"x","props":[{"name":"threats","value":"G 0.1"}],"parts":[{"name":"statement","prose":"Text {{ insert: param, p1 }}"}],"params":[{"id":"p1","label":"x"}]}]}]}}`))
	f.Add([]byte(`{"catalog":{"uuid":"u","metadata":{"title":"T"},"controls":[{"id":"T-1","class":"threat","title":"t"}]}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := ParseCatalog(bytes.NewReader(data))
		if err == nil && c == nil {
			t.Fatal("nil catalog without error")
		}
	})
}

func FuzzParseCSV(f *testing.F) {
	f.Add("Kennung;Titel;Text;Modalverb;Gefährdungen\nA.1;Titel;Text;MUSS;G 0.1, KI-1\n")
	f.Add("Kennung,Titel\nA.1,x\nA.1.1,y\n")
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = ParseCSV(strings.NewReader(s))
	})
}

func FuzzParseXLSX(f *testing.F) {
	var vorlage bytes.Buffer
	if err := Vorlage(&vorlage); err != nil {
		f.Fatal(err)
	}
	f.Add(vorlage.Bytes())
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseXLSX(bytes.NewReader(data))
	})
}
