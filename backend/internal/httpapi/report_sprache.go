package httpapi

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/jannikloehr/basalt/backend/internal/report"
	"github.com/jannikloehr/basalt/backend/internal/risiko"
)

// Reports are built in German and translated as a whole before rendering:
// every text of the document (titles, column heads, cells, notes) is looked
// up in report_en.json. Keys are the German texts; "{n}" in a key stands for
// a number, "{}" for any variable part (name, date, label), which is carried
// over and itself looked up. Patterns around counts use "{n}", so that a
// catalog title like "Einsatz von Druckern" never matches "{n} von {n}". Texts that are not in the dictionary – catalog content, names
// and descriptions entered by users – stay as they are.

//go:embed report_en.json
var reportENJSON []byte

type reportMuster struct {
	re   *regexp.Regexp
	ziel []string // target split at "{}"
}

type reportWoerterbuch struct {
	fest   map[string]string
	muster map[string][]reportMuster // by literal prefix (up to 3 runes; "" = starts with a placeholder)
}

var (
	woerterbuchEN     reportWoerterbuch
	woerterbuchENOnce sync.Once
)

func reportEN() *reportWoerterbuch {
	woerterbuchENOnce.Do(func() {
		var raw map[string]string
		if err := json.Unmarshal(reportENJSON, &raw); err != nil {
			panic("report_en.json: " + err.Error())
		}
		// Elementary threats in "G 0.x Title" cells. Not the bare title:
		// a cell "Wasser" may well be a name entered by a person.
		for k, de := range risiko.Elementare {
			raw[k+" "+de] = k + " " + risiko.ElementareEN[k]
		}
		woerterbuchEN = neuesWoerterbuch(raw)
	})
	return &woerterbuchEN
}

var platzhalter = regexp.MustCompile(`\{n?\}`)

func neuesWoerterbuch(raw map[string]string) reportWoerterbuch {
	w := reportWoerterbuch{fest: map[string]string{}, muster: map[string][]reportMuster{}}
	for de, en := range raw {
		if !platzhalter.MatchString(de) {
			w.fest[de] = en
			continue
		}
		teile := platzhalter.Split(de, -1)
		arten := platzhalter.FindAllString(de, -1)
		var b strings.Builder
		b.WriteString("^")
		for i, t := range teile {
			if i > 0 {
				if arten[i-1] == "{n}" {
					b.WriteString(`(\d+(?:[.,]\d+)?)`) // numbers only: never swallows words of catalog titles
				} else {
					b.WriteString("(.+?)")
				}
			}
			b.WriteString(regexp.QuoteMeta(t))
		}
		b.WriteString("$")
		w.muster[musterPraefix(teile[0])] = append(w.muster[musterPraefix(teile[0])],
			reportMuster{re: regexp.MustCompile(b.String()), ziel: platzhalter.Split(en, -1)})
	}
	return w
}

func musterPraefix(s string) string {
	r := []rune(s)
	if len(r) > 3 {
		r = r[:3]
	}
	return string(r)
}

// text translates one text; ok reports whether it was found.
func (w *reportWoerterbuch) text(s string) (string, bool) { return w.textTiefe(s, 2) }

// textTiefe translates s; variable parts are translated up to tiefe levels
// deep. A text built from several sentences is translated sentence by
// sentence if it has no entry as a whole.
func (w *reportWoerterbuch) textTiefe(s string, tiefe int) (string, bool) {
	if s == "" {
		return s, true
	}
	if en, ok := w.fest[s]; ok {
		return en, true
	}
	r := []rune(s)
	var kandidaten []reportMuster
	for n := 3; n >= 0; n-- {
		if n <= len(r) {
			kandidaten = append(kandidaten, w.muster[string(r[:n])]...)
		}
	}
	for _, m := range kandidaten {
		teil := m.re.FindStringSubmatch(s)
		if teil == nil || len(teil)-1 != len(m.ziel)-1 {
			continue
		}
		var b strings.Builder
		for i, z := range m.ziel {
			if i > 0 {
				v := teil[i]
				if tiefe > 0 {
					v, _ = w.textTiefe(v, tiefe-1)
				} else if en, ok := w.fest[v]; ok {
					v = en
				}
				b.WriteString(v)
			}
			b.WriteString(z)
		}
		return b.String(), true
	}
	if saetze := strings.SplitAfter(s, ". "); len(saetze) > 1 {
		for i, satz := range saetze {
			rest := strings.TrimSuffix(satz, " ")
			en, ok := w.textTiefe(rest, tiefe)
			if !ok {
				return s, false
			}
			saetze[i] = en + satz[len(rest):]
		}
		return strings.Join(saetze, ""), true
	}
	return s, false
}

// zeilen translates line by line (paragraphs and cells may hold several).
func (w *reportWoerterbuch) zeilen(s string, fehlt func(string)) string {
	if !strings.Contains(s, "\n") {
		out, ok := w.text(s)
		if !ok && fehlt != nil {
			fehlt(s)
		}
		return out
	}
	ls := strings.Split(s, "\n")
	for i, l := range ls {
		ls[i] = w.zeilen(l, fehlt)
	}
	return strings.Join(ls, "\n")
}

// uebersetzeDokument translates doc into sprache ("de" leaves it as is).
// fehlt, if set, receives every text without a translation.
// struktur marks headings, column heads and key figure labels – texts that
// never come from data and therefore must all be in the dictionary.
func uebersetzeDokument(doc *report.Dokument, sprache string, fehlt func(text string, struktur bool)) {
	doc.Sprache = sprache
	if sprache != "en" {
		return
	}
	w := reportEN()
	var fd, fs func(string)
	if fehlt != nil {
		fd = func(x string) { fehlt(x, false) }
		fs = func(x string) { fehlt(x, true) }
	}
	t := func(s *string) { *s = w.zeilen(*s, fd) }
	ts := func(s *string) { *s = w.zeilen(*s, fs) }
	ts(&doc.Titel)
	for i := range doc.Abschnitte {
		a := &doc.Abschnitte[i]
		ts(&a.Titel)
		for j := range a.Absaetze {
			ts(&a.Absaetze[j]) // paragraphs are written by the builders, data only inside patterns
		}
		for j := range a.Kennzahlen {
			k := &a.Kennzahlen[j]
			ts(&k.Titel)
			t(&k.Wert)
			t(&k.Hinweis)
		}
		for j := range a.Balken {
			ts(&a.Balken[j].Titel)
			t(&a.Balken[j].Text)
		}
		for j := range a.Grafiken {
			t(&a.Grafiken[j].Titel)
		}
		for j := range a.Tabellen {
			tb := &a.Tabellen[j]
			ts(&tb.Titel)
			ts(&tb.BlattName)
			for k := range tb.Spalten {
				ts(&tb.Spalten[k])
			}
			for _, z := range tb.Zeilen {
				for k := range z {
					t(&z[k].Text)
				}
			}
		}
	}
}

// reportFehlt receives texts without translation (set by tests).
var reportFehlt func(text string, struktur bool)

// reportSprache picks the report language: ?sprache=, then Accept-Language
// (the web app sends its UI language), then German.
func reportSprache(r *http.Request) string {
	switch r.URL.Query().Get("sprache") {
	case "de":
		return "de"
	case "en":
		return "en"
	}
	al := strings.ToLower(strings.TrimSpace(r.Header.Get("Accept-Language")))
	if strings.HasPrefix(al, "en") {
		return "en"
	}
	return "de"
}
