// Package risiko implements the risk assessment of BSI-Standard 200-3:
// a configurable 4x4 matrix of frequency (Eintrittshäufigkeit) and impact
// (Schadensauswirkung) mapped to four risk categories.
package risiko

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Matrix is the risk matrix; Zellen[h-1][a-1] is the category (1..4) for
// frequency h and impact a. Categories at or below AkzeptanzBis are
// considered acceptable without further treatment.
type Matrix struct {
	Haeufigkeiten []string  `json:"haeufigkeiten"`
	Auswirkungen  []string  `json:"auswirkungen"`
	Kategorien    []string  `json:"kategorien"`
	Zellen        [4][4]int `json:"zellen"`
	AkzeptanzBis  int       `json:"akzeptanzBis"`
}

// Default returns the matrix of BSI-Standard 200-3 (Tabelle "Matrix zur
// Einstufung von Gefährdungen").
func Default() Matrix {
	return Matrix{
		Haeufigkeiten: []string{"selten", "mittel", "häufig", "sehr häufig"},
		Auswirkungen:  []string{"vernachlässigbar", "begrenzt", "beträchtlich", "existenzbedrohend"},
		Kategorien:    []string{"gering", "mittel", "hoch", "sehr hoch"},
		Zellen: [4][4]int{
			{1, 1, 1, 2}, // selten
			{1, 2, 2, 3}, // mittel
			{1, 2, 3, 4}, // häufig
			{1, 3, 4, 4}, // sehr häufig
		},
		AkzeptanzBis: 1,
	}
}

var ErrUngueltig = errors.New("risiko: ungültige Matrix")

// Validate checks labels and that the matrix is monotonic (a higher
// frequency or impact never lowers the category).
func (m Matrix) Validate() error {
	for name, ls := range map[string][]string{"Häufigkeiten": m.Haeufigkeiten, "Auswirkungen": m.Auswirkungen, "Kategorien": m.Kategorien} {
		if len(ls) != 4 {
			return fmt.Errorf("%w: %s brauchen genau 4 Stufen", ErrUngueltig, name)
		}
		for _, l := range ls {
			if strings.TrimSpace(l) == "" || utf8.RuneCountInString(l) > 60 {
				return fmt.Errorf("%w: Bezeichnungen der %s: 1–60 Zeichen", ErrUngueltig, name)
			}
		}
	}
	for h := range 4 {
		for a := range 4 {
			c := m.Zellen[h][a]
			if c < 1 || c > 4 {
				return fmt.Errorf("%w: Zellen 1–4", ErrUngueltig)
			}
			if (h > 0 && c < m.Zellen[h-1][a]) || (a > 0 && c < m.Zellen[h][a-1]) {
				return fmt.Errorf("%w: Risikokategorie darf mit steigender Häufigkeit oder Auswirkung nicht sinken", ErrUngueltig)
			}
		}
	}
	if m.AkzeptanzBis < 1 || m.AkzeptanzBis > 4 {
		return fmt.Errorf("%w: Akzeptanzgrenze 1–4", ErrUngueltig)
	}
	return nil
}

// Kategorie returns the risk category (1..4) or 0 if not assessed.
func (m Matrix) Kategorie(h, a *int) int {
	if h == nil || a == nil || *h < 1 || *h > 4 || *a < 1 || *a > 4 {
		return 0
	}
	return m.Zellen[*h-1][*a-1]
}

// Flat/FromFlat convert to the database representation (row-major).
func (m Matrix) Flat() []int16 {
	out := make([]int16, 0, 16)
	for h := range 4 {
		for a := range 4 {
			out = append(out, int16(m.Zellen[h][a]))
		}
	}
	return out
}

func (m *Matrix) FromFlat(v []int16) {
	for i, c := range v {
		if i < 16 {
			m.Zellen[i/4][i%4] = int(c)
		}
	}
}

// Behandlung options of 200-3 (Kap. 7).
var Behandlungen = []string{"offen", "vermeidung", "reduktion", "transfer", "akzeptanz"}

var reGef = regexp.MustCompile(`^G 0\.(\d+)$`)

// SortKey orders elementary threats numerically, own threats afterwards.
func SortKey(kennung string) string {
	if m := reGef.FindStringSubmatch(kennung); m != nil {
		n, _ := strconv.Atoi(m[1])
		return fmt.Sprintf("0-%03d", n)
	}
	prefix := "2-"
	if IstKI(kennung) {
		prefix = "1-" // AI threats right after the elementary ones
	}
	// Natural order for own ids too: KI-G 0.2 before KI-G 0.10.
	return prefix + reZahl.ReplaceAllStringFunc(strings.ToLower(kennung), func(z string) string {
		return fmt.Sprintf("%06s", z)
	})
}

var reZahl = regexp.MustCompile(`\d+`)

func SortKennungen(ks []string) {
	sort.Slice(ks, func(i, j int) bool { return SortKey(ks[i]) < SortKey(ks[j]) })
}

// IstElementar reports whether k is an elementary threat (G 0.x).
func IstElementar(k string) bool { return reGef.MatchString(k) }

var reKI = regexp.MustCompile(`^KI-G[ .]?\d`)

// IstKI reports whether k is an AI-specific threat (KI-G 0.x, KI-G.01 …),
// e.g. from the A5 catalog: listed next to the elementary threats.
func IstKI(k string) bool { return reKI.MatchString(k) }

// Art classifies a threat: "elementar", "ki" or "eigen".
func Art(k string) string {
	switch {
	case IstElementar(k):
		return "elementar"
	case IstKI(k):
		return "ki"
	}
	return "eigen"
}

// Elementare are the titles of the elementary threats (IT-Grundschutz-
// Kompendium, G 0.1–G 0.47); used when the threat catalog is not imported.
var Elementare = map[string]string{
	"G 0.1": "Feuer", "G 0.2": "Ungünstige klimatische Bedingungen", "G 0.3": "Wasser",
	"G 0.4": "Verschmutzung, Staub, Korrosion", "G 0.5": "Naturkatastrophen", "G 0.6": "Katastrophen im Umfeld",
	"G 0.7": "Großereignisse im Umfeld", "G 0.8": "Ausfall oder Störung der Stromversorgung",
	"G 0.9": "Ausfall oder Störung von Kommunikationsnetzen", "G 0.10": "Ausfall oder Störung von Versorgungsnetzen",
	"G 0.11": "Ausfall oder Störung von Dienstleistern", "G 0.12": "Elektromagnetische Störstrahlung",
	"G 0.13": "Abfangen kompromittierender Strahlung", "G 0.14": "Ausspähen von Informationen (Spionage)",
	"G 0.15": "Abhören", "G 0.16": "Diebstahl von Geräten, Datenträgern oder Dokumenten",
	"G 0.17": "Verlust von Geräten, Datenträgern oder Dokumenten", "G 0.18": "Fehlplanung oder fehlende Anpassung",
	"G 0.19": "Offenlegung schützenswerter Informationen", "G 0.20": "Informationen oder Produkte aus unzuverlässiger Quelle",
	"G 0.21": "Manipulation von Hard- oder Software", "G 0.22": "Manipulation von Informationen",
	"G 0.23": "Unbefugtes Eindringen in IT-Systeme", "G 0.24": "Zerstörung von Geräten oder Datenträgern",
	"G 0.25": "Ausfall von Geräten oder Systemen", "G 0.26": "Fehlfunktion von Geräten oder Systemen",
	"G 0.27": "Ressourcenmangel", "G 0.28": "Software-Schwachstellen oder -Fehler",
	"G 0.29": "Verstoß gegen Gesetze oder Regelungen", "G 0.30": "Unberechtigte Nutzung oder Administration von Geräten und Systemen",
	"G 0.31": "Fehlerhafte Nutzung oder Administration von Geräten und Systemen", "G 0.32": "Missbrauch von Berechtigungen",
	"G 0.33": "Personalausfall", "G 0.34": "Anschlag", "G 0.35": "Nötigung, Erpressung oder Korruption",
	"G 0.36": "Identitätsdiebstahl", "G 0.37": "Abstreiten von Handlungen", "G 0.38": "Missbrauch personenbezogener Daten",
	"G 0.39": "Schadprogramme", "G 0.40": "Verhinderung von Diensten (Denial of Service)", "G 0.41": "Sabotage",
	"G 0.42": "Social Engineering", "G 0.43": "Einspielen von Nachrichten", "G 0.44": "Unbefugtes Eindringen in Räumlichkeiten",
	"G 0.45": "Datenverlust", "G 0.46": "Integritätsverlust schützenswerter Informationen",
	"G 0.47": "Schädliche Seiteneffekte IT-gestützter Angriffe",
}

// ElementareEN are the English titles of the elementary threats as in the
// BSI's English "Threats Catalogue – Elementary Threats" (T 0.1–T 0.46;
// "Reputation of Actions" there is corrected to "Repudiation"). G 0.47 came
// with the Kompendium 2023 and has no official English title; translated
// here. Only the German titles are authoritative (BSI).
var ElementareEN = map[string]string{
	"G 0.1":  "Fire",
	"G 0.2":  "Unfavourable Climatic Conditions",
	"G 0.3":  "Water",
	"G 0.4":  "Pollution, Dust, Corrosion",
	"G 0.5":  "Natural Disasters",
	"G 0.6":  "Environmental Disasters",
	"G 0.7":  "Major Events in the Environment",
	"G 0.8":  "Failure or Disruption of the Power Supply",
	"G 0.9":  "Failure or Disruption of Communication Networks",
	"G 0.10": "Failure or Disruption of Mains Supply",
	"G 0.11": "Failure or Disruption of Service Providers",
	"G 0.12": "Interfering Radiation",
	"G 0.13": "Intercepting Compromising Emissions",
	"G 0.14": "Interception of Information / Espionage",
	"G 0.15": "Eavesdropping",
	"G 0.16": "Theft of Devices, Storage Media and Documents",
	"G 0.17": "Loss of Devices, Storage Media and Documents",
	"G 0.18": "Bad Planning or Lack of Adaption",
	"G 0.19": "Disclosure of Sensitive Information",
	"G 0.20": "Information or Products from an Unreliable Source",
	"G 0.21": "Manipulation of Hardware or Software",
	"G 0.22": "Manipulation of Information",
	"G 0.23": "Unauthorised Access to IT Systems",
	"G 0.24": "Destruction of Devices or Storage Media",
	"G 0.25": "Failure of Devices or Systems",
	"G 0.26": "Malfunction of Devices or Systems",
	"G 0.27": "Lack of Resources",
	"G 0.28": "Software Vulnerabilities or Errors",
	"G 0.29": "Violation of Laws or Regulations",
	"G 0.30": "Unauthorised Use or Administration of Devices and Systems",
	"G 0.31": "Incorrect Use or Administration of Devices and Systems",
	"G 0.32": "Abuse of Authorisations",
	"G 0.33": "Absence of Personnel",
	"G 0.34": "Attack",
	"G 0.35": "Coercion, Extortion or Corruption",
	"G 0.36": "Identity Theft",
	"G 0.37": "Repudiation of Actions",
	"G 0.38": "Abuse of Personal Data",
	"G 0.39": "Malicious Software",
	"G 0.40": "Denial of Service",
	"G 0.41": "Sabotage",
	"G 0.42": "Social Engineering",
	"G 0.43": "Replaying Messages",
	"G 0.44": "Unauthorised Entry to Premises",
	"G 0.45": "Data Loss",
	"G 0.46": "Loss of Integrity of Sensitive Information",
	"G 0.47": "Harmful Side Effects of IT-Supported Attacks",
}
