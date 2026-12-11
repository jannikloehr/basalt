// Package nis2 implements the applicability check of the NIS2 directive
// (EU) 2022/2555, Art. 2 and 3 with Annex I/II, using the size thresholds
// of Recommendation 2003/361/EC. German terms: "besonders wichtige" and
// "wichtige Einrichtung". The result is an indication, not legal advice.
package nis2

import (
	"fmt"
	"slices"
)

type Sektor struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Anhang int    `json:"anhang"` // 1 = hohe Kritikalität, 2 = sonstige kritische Sektoren
}

var Sektoren = []Sektor{
	{"energie", "Energie (Elektrizität, Fernwärme, Erdöl, Gas, Wasserstoff)", 1},
	{"verkehr", "Verkehr (Luft, Schiene, Schifffahrt, Straße)", 1},
	{"bankwesen", "Bankwesen", 1},
	{"finanzmarkt", "Finanzmarktinfrastrukturen", 1},
	{"gesundheit", "Gesundheitswesen", 1},
	{"trinkwasser", "Trinkwasser", 1},
	{"abwasser", "Abwasser", 1},
	{"digitale_infrastruktur", "Digitale Infrastruktur (IXP, Rechenzentren, CDN, Cloud, Vertrauensdienste, DNS, TLD, elektronische Kommunikation)", 1},
	{"ikt_dienste", "Verwaltung von IKT-Diensten (B2B, Managed Services und Managed Security Services)", 1},
	{"oeffentliche_verwaltung", "Öffentliche Verwaltung", 1},
	{"weltraum", "Weltraum", 1},
	{"post", "Post- und Kurierdienste", 2},
	{"abfall", "Abfallbewirtschaftung", 2},
	{"chemie", "Produktion, Herstellung und Handel mit chemischen Stoffen", 2},
	{"lebensmittel", "Produktion, Verarbeitung und Vertrieb von Lebensmitteln", 2},
	{"verarbeitendes_gewerbe", "Verarbeitendes Gewerbe (Medizinprodukte, DV-/elektronische/optische Erzeugnisse, elektrische Ausrüstung, Maschinenbau, Fahrzeugbau)", 2},
	{"digitale_dienste", "Anbieter digitaler Dienste (Online-Marktplätze, Suchmaschinen, soziale Netzwerke)", 2},
	{"forschung", "Forschung", 2},
	{"keiner", "Keiner der genannten Sektoren", 0},
}

type Sonderfall string

const (
	KRITIS           Sonderfall = "kritis"            // Betreiber kritischer Anlagen
	Vertrauensdienst Sonderfall = "vertrauensdienst"  // qualifizierter Vertrauensdiensteanbieter
	TLDDNS           Sonderfall = "tld_dns"           // TLD-Namenregister, DNS-Diensteanbieter
	OeffentlicheTK   Sonderfall = "oeffentliche_tk"   // öffentliche elektronische Kommunikationsnetze/-dienste
	EinzigerAnbieter Sonderfall = "einziger_anbieter" // einziger Anbieter eines wesentlichen Dienstes
)

var Sonderfaelle = []Sonderfall{KRITIS, Vertrauensdienst, TLDDNS, OeffentlicheTK, EinzigerAnbieter}

type Angaben struct {
	Sektor        string       `json:"sektor"`
	Beschaeftigte int          `json:"beschaeftigte"`
	UmsatzMio     float64      `json:"umsatzMio"` // Jahresumsatz in Mio. EUR
	BilanzMio     float64      `json:"bilanzMio"` // Jahresbilanzsumme in Mio. EUR
	Sonderfaelle  []Sonderfall `json:"sonderfaelle"`
}

type Groesse string

const (
	Klein  Groesse = "klein"
	Mittel Groesse = "mittel"
	Gross  Groesse = "gross"
)

type Ergebnis struct {
	Kategorie string   `json:"kategorie"` // besonders_wichtig, wichtig, nicht_betroffen
	Groesse   Groesse  `json:"groesse"`
	Anhang    int      `json:"anhang"`
	Gruende   []string `json:"gruende"`
}

// GroesseVon classifies the size (Recommendation 2003/361/EC): large from 250
// employees or turnover > 50 Mio and balance sheet > 43 Mio; medium from 50
// employees or turnover and balance sheet > 10 Mio.
func GroesseVon(a Angaben) Groesse {
	switch {
	case a.Beschaeftigte >= 250 || (a.UmsatzMio > 50 && a.BilanzMio > 43):
		return Gross
	case a.Beschaeftigte >= 50 || (a.UmsatzMio > 10 && a.BilanzMio > 10):
		return Mittel
	}
	return Klein
}

// Pruefen evaluates the applicability.
func Pruefen(a Angaben) Ergebnis {
	g := GroesseVon(a)
	e := Ergebnis{Kategorie: "nicht_betroffen", Groesse: g}
	for _, s := range Sektoren {
		if s.Key == a.Sektor {
			e.Anhang = s.Anhang
		}
	}
	hat := func(x Sonderfall) bool { return slices.Contains(a.Sonderfaelle, x) }
	gl := map[Groesse]string{Klein: "Klein- bzw. Kleinstunternehmen", Mittel: "mittleres Unternehmen", Gross: "großes Unternehmen"}[g]
	e.Gruende = append(e.Gruende, fmt.Sprintf("Größe: %s (%d Beschäftigte, Umsatz %.1f Mio. €, Bilanzsumme %.1f Mio. €).", gl, a.Beschaeftigte, a.UmsatzMio, a.BilanzMio))
	switch {
	case hat(KRITIS):
		e.Kategorie = "besonders_wichtig"
		e.Gruende = append(e.Gruende, "Betreiber kritischer Anlagen – unabhängig von der Größe besonders wichtige Einrichtung.")
	case hat(Vertrauensdienst) || hat(TLDDNS):
		e.Kategorie = "besonders_wichtig"
		e.Gruende = append(e.Gruende, "Qualifizierter Vertrauensdiensteanbieter bzw. TLD-Namenregister/DNS-Diensteanbieter – unabhängig von der Größe (Art. 3 Abs. 1 b).")
	case hat(OeffentlicheTK) && g != Klein:
		e.Kategorie = "besonders_wichtig"
		e.Gruende = append(e.Gruende, "Anbieter öffentlicher elektronischer Kommunikationsnetze/-dienste, mindestens mittleres Unternehmen (Art. 3 Abs. 1 c).")
	case hat(OeffentlicheTK):
		e.Kategorie = "wichtig"
		e.Gruende = append(e.Gruende, "Anbieter öffentlicher elektronischer Kommunikationsnetze/-dienste unterhalb der Größenschwelle (Art. 2 Abs. 2 a).")
	case e.Anhang == 1 && g == Gross:
		e.Kategorie = "besonders_wichtig"
		e.Gruende = append(e.Gruende, "Sektor mit hoher Kritikalität (Anhang I) und Großunternehmen (Art. 3 Abs. 1 a).")
	case e.Anhang == 1 && g == Mittel:
		e.Kategorie = "wichtig"
		e.Gruende = append(e.Gruende, "Sektor mit hoher Kritikalität (Anhang I) und mittleres Unternehmen (Art. 3 Abs. 2).")
	case e.Anhang == 2 && g != Klein:
		e.Kategorie = "wichtig"
		e.Gruende = append(e.Gruende, "Sonstiger kritischer Sektor (Anhang II) und mindestens mittleres Unternehmen (Art. 3 Abs. 2).")
	case e.Anhang > 0:
		e.Gruende = append(e.Gruende, "Sektor nach Anhang "+map[int]string{1: "I", 2: "II"}[e.Anhang]+", aber unterhalb der Größenschwelle (Art. 2 Abs. 1).")
	default:
		e.Gruende = append(e.Gruende, "Kein Sektor nach Anhang I oder II.")
	}
	if hat(EinzigerAnbieter) && e.Kategorie == "nicht_betroffen" {
		e.Kategorie = "wichtig"
		e.Gruende = append(e.Gruende, "Einziger Anbieter eines wesentlichen Dienstes bzw. erhebliche Auswirkungen eines Ausfalls – Einstufung durch die Behörde möglich (Art. 2 Abs. 2 b–e); vorsorglich als wichtige Einrichtung behandelt.")
	}
	return e
}
