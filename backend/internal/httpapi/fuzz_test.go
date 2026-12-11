package httpapi

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func FuzzSichererDateiname(f *testing.F) {
	for _, s := range []string{"../../etc/passwd", `C:\x\y.pdf`, "a\x00b.pdf", "..", "Richtlinie \"neu\".pdf", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n := sichererDateiname(s)
		if n == "" || n == "." || n == ".." || strings.ContainsAny(n, "/\"") || utf8.RuneCountInString(n) > 200 {
			t.Fatalf("%q -> %q", s, n)
		}
		for _, r := range n {
			if unicode.IsControl(r) {
				t.Fatalf("%q -> %q contains control character", s, n)
			}
		}
	})
}

func FuzzErlaubterTyp(f *testing.F) {
	f.Add("a.pdf", []byte("%PDF-1.4"))
	f.Add("a.docx", []byte("PK\x03\x04"))
	f.Add("a.txt", []byte("<html><script>"))
	f.Fuzz(func(t *testing.T, name string, data []byte) {
		mime, ok := erlaubterTyp(name, data)
		if ok && (strings.Contains(mime, "html") || strings.Contains(mime, "javascript") || strings.Contains(mime, "svg")) {
			t.Fatalf("dangerous type allowed: %q %q", name, mime)
		}
	})
}
