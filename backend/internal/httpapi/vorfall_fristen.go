package httpapi

import (
	"time"
	_ "time/tzdata" // German time also in minimal container images
)

// Reporting periods of a security incident (§ 32 BSIG, NIS2 Art. 23; GDPR
// Art. 33):
//   - frühe Erstmeldung: 24 hours after becoming aware of the significant
//     incident (kenntnis),
//   - Meldung: 72 hours after kenntnis,
//   - Abschlussmeldung: one month after the Meldung was sent; if the
//     incident is still ongoing then, a Fortschrittsmeldung instead and the
//     Abschlussmeldung after the handling is finished (§ 32 Abs. 2 BSIG;
//     Art. 23(4)(e) NIS2: within one month of the handling),
//   - GDPR Art. 33: 72 hours after becoming aware of the breach.
// Hour periods run from the exact moment; a month ends with the day of
// the same number in the following month, or the last day of that month
// if it has none (§ 188 Abs. 2, 3 BGB), in German time.

var berlin = func() *time.Location {
	l, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err) // embedded time zone data: cannot happen
	}
	return l
}()

// monatsfrist returns the end of a one-month period starting at t: the end
// of the corresponding day of the next month (the start of the day after),
// in German time.
func monatsfrist(t time.Time) time.Time {
	l := t.In(berlin)
	y, m, d := l.Date()
	zielJahr, zielMonat := y, m+1
	if zielMonat > 12 {
		zielJahr, zielMonat = y+1, 1
	}
	// Last day of the target month.
	letzter := time.Date(zielJahr, zielMonat+1, 0, 0, 0, 0, 0, berlin).Day()
	tag := min(d, letzter)
	return time.Date(zielJahr, zielMonat, tag, 0, 0, 0, 0, berlin).AddDate(0, 0, 1)
}

// VorfallFrist is one reporting obligation of an incident.
type VorfallFrist struct {
	Art string `json:"art"` // fruehe_erstmeldung | meldung | abschlussmeldung | fortschrittsmeldung | dsgvo
	// Faellig: the deadline; nil when it is not determined yet (e.g. the
	// Abschlussmeldung before the Meldung was sent).
	Faellig *time.Time `json:"faellig"`
	// Erfuellt: when the report was sent.
	Erfuellt *time.Time `json:"erfuellt"`
	Status   string     `json:"status"` // offen | ueberfaellig | erledigt | spaeter
	Hinweis  string     `json:"hinweis,omitempty"`
}

// fristVorfall is what the periods depend on.
type fristVorfall struct {
	Nis2            bool // the tenant is a wichtige or besonders wichtige Einrichtung
	Erheblich       bool
	KenntnisAm      *time.Time
	EntdecktAm      time.Time
	Personenbezogen bool
	Abgeschlossen   *time.Time
	// Gesendet: first sending time per report type.
	Gesendet map[string]time.Time
}

func zeitp(t time.Time) *time.Time { return &t }

// meldefristen lists the reporting obligations and their state at jetzt.
func meldefristen(v fristVorfall, jetzt time.Time) []VorfallFrist {
	var out []VorfallFrist
	frist := func(art string, faellig *time.Time, hinweis string) {
		f := VorfallFrist{Art: art, Faellig: faellig, Hinweis: hinweis, Status: "offen"}
		if t, ok := v.Gesendet[art]; ok {
			f.Erfuellt, f.Status = zeitp(t), "erledigt"
		} else if faellig == nil {
			f.Status = "spaeter"
		} else if jetzt.After(*faellig) {
			f.Status = "ueberfaellig"
		}
		out = append(out, f)
	}
	if v.Nis2 && v.Erheblich && v.KenntnisAm != nil {
		k := *v.KenntnisAm
		frist("fruehe_erstmeldung", zeitp(k.Add(24*time.Hour)), "")
		frist("meldung", zeitp(k.Add(72*time.Hour)), "")
		meldung, gemeldet := v.Gesendet["meldung"]
		_, fortschritt := v.Gesendet["fortschrittsmeldung"]
		switch {
		case !gemeldet:
			frist("abschlussmeldung", nil, "einen Monat nach Übermittlung der Meldung")
		case fortschritt && v.Abgeschlossen == nil:
			frist("abschlussmeldung", nil, "nach Abschluss der Bearbeitung (Fortschrittsmeldung übermittelt)")
		case fortschritt:
			frist("abschlussmeldung", zeitp(monatsfrist(*v.Abgeschlossen)), "einen Monat nach Abschluss der Bearbeitung")
		default:
			f := monatsfrist(meldung)
			hinweis := ""
			if v.Abgeschlossen == nil {
				hinweis = "Ist der Vorfall dann noch nicht abgeschlossen, stattdessen eine Fortschrittsmeldung"
			}
			frist("abschlussmeldung", &f, hinweis)
		}
	}
	if v.Personenbezogen {
		// Conservative: from discovering the incident (Art. 33 counts from
		// becoming aware of the personal data breach, which may be later).
		frist("dsgvo", zeitp(v.EntdecktAm.Add(72*time.Hour)), "Art. 33 DSGVO, vorsichtig ab Entdeckung gerechnet: an die Datenschutz-Aufsichtsbehörde, sofern ein Risiko für Betroffene besteht")
	}
	return out
}
