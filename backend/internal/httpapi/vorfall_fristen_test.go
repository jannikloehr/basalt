package httpapi

import (
	"testing"
	"time"
)

func TestMonatsfrist(t *testing.T) {
	b := func(s string) time.Time {
		x, err := time.ParseInLocation("2006-01-02 15:04", s, berlin)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	for _, c := range []struct{ von, bis string }{
		{"2026-03-10 14:30", "2026-04-11 00:00"}, // end of 10 April
		{"2027-01-31 09:00", "2027-03-01 00:00"}, // 31 Jan → end of 28 Feb
		{"2028-01-31 09:00", "2028-03-01 00:00"}, // leap year: end of 29 Feb
		{"2028-01-29 09:00", "2028-03-01 00:00"}, // 29 Jan → end of 29 Feb
		{"2026-12-15 23:59", "2027-01-16 00:00"}, // over the year
		{"2026-03-29 01:30", "2026-04-30 00:00"}, // DST switch on 29 March
	} {
		if got := monatsfrist(b(c.von)); !got.Equal(b(c.bis)) {
			t.Errorf("%s: %s, erwartet %s", c.von, got.In(berlin), c.bis)
		}
	}
	// UTC input is read in German time (23:30 UTC on 31 Jan = 1 Feb in Berlin).
	if got := monatsfrist(time.Date(2027, 1, 31, 23, 30, 0, 0, time.UTC)); !got.Equal(b("2027-03-02 00:00")) {
		t.Errorf("UTC: %s", got.In(berlin))
	}
}

func TestMeldefristen(t *testing.T) {
	kenntnis := time.Date(2026, 3, 28, 22, 0, 0, 0, berlin) // DST switch in the 24 h
	jetzt := kenntnis.Add(30 * time.Hour)
	art := func(fs []VorfallFrist, a string) *VorfallFrist {
		for i := range fs {
			if fs[i].Art == a {
				return &fs[i]
			}
		}
		return nil
	}

	// Not a NIS2 entity or not significant: no NIS2 periods.
	if fs := meldefristen(fristVorfall{Nis2: false, Erheblich: true, KenntnisAm: &kenntnis}, jetzt); len(fs) != 0 {
		t.Errorf("nicht betroffen: %+v", fs)
	}
	if fs := meldefristen(fristVorfall{Nis2: true, Erheblich: false, KenntnisAm: &kenntnis}, jetzt); len(fs) != 0 {
		t.Errorf("nicht erheblich: %+v", fs)
	}

	v := fristVorfall{Nis2: true, Erheblich: true, KenntnisAm: &kenntnis, Gesendet: map[string]time.Time{}}
	fs := meldefristen(v, jetzt)
	// 24 hours are 24 hours, also across the clock change.
	if f := art(fs, "fruehe_erstmeldung"); f == nil || !f.Faellig.Equal(kenntnis.Add(24*time.Hour)) || f.Status != "ueberfaellig" {
		t.Errorf("frühe Erstmeldung: %+v", f)
	}
	if f := art(fs, "meldung"); f == nil || f.Status != "offen" {
		t.Errorf("Meldung: %+v", f)
	}
	if f := art(fs, "abschlussmeldung"); f == nil || f.Faellig != nil || f.Status != "spaeter" {
		t.Errorf("Abschluss vor der Meldung: %+v", f)
	}

	// The month runs from sending the Meldung, not from becoming aware.
	gemeldet := kenntnis.Add(70 * time.Hour)
	v.Gesendet["fruehe_erstmeldung"] = kenntnis.Add(20 * time.Hour)
	v.Gesendet["meldung"] = gemeldet
	fs = meldefristen(v, gemeldet.Add(time.Hour))
	if f := art(fs, "fruehe_erstmeldung"); f.Status != "erledigt" {
		t.Errorf("erledigt: %+v", f)
	}
	if f := art(fs, "abschlussmeldung"); f.Faellig == nil || !f.Faellig.Equal(monatsfrist(gemeldet)) || f.Hinweis == "" {
		t.Errorf("Abschluss: %+v", f)
	}
	// Ongoing at the deadline: progress report, final report after handling.
	v.Gesendet["fortschrittsmeldung"] = monatsfrist(gemeldet).Add(-time.Hour)
	if f := art(meldefristen(v, jetzt), "abschlussmeldung"); f.Faellig != nil || f.Status != "spaeter" {
		t.Errorf("nach Fortschrittsmeldung: %+v", f)
	}
	ende := time.Date(2026, 6, 30, 12, 0, 0, 0, berlin)
	v.Abgeschlossen = &ende
	if f := art(meldefristen(v, jetzt), "abschlussmeldung"); f.Faellig == nil || !f.Faellig.Equal(monatsfrist(ende)) {
		t.Errorf("nach Abschluss: %+v", f)
	}

	// GDPR: from discovering the breach, independent of NIS2.
	entdeckt := kenntnis.Add(-5 * time.Hour)
	g := meldefristen(fristVorfall{Personenbezogen: true, EntdecktAm: entdeckt}, jetzt)
	if len(g) != 1 || g[0].Art != "dsgvo" || !g[0].Faellig.Equal(entdeckt.Add(72*time.Hour)) {
		t.Errorf("DSGVO: %+v", g)
	}
}
