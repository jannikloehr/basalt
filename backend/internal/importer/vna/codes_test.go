package vna

import (
	"testing"
	"time"
)

func TestParseProtectionLevel(t *testing.T) {
	for in, want := range map[string]ProtectionLevel{
		"": ProtectionUnedited, "0": ProtectionUnedited, "1": ProtectionLow,
		"2": ProtectionNormal, "3": ProtectionHigh, "4": ProtectionVeryHigh,
	} {
		if got, err := ParseProtectionLevel(in); err != nil || got != want {
			t.Errorf("%q: got %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"5", "-1", "hoch"} {
		if _, err := ParseProtectionLevel(bad); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func TestParseDerivation(t *testing.T) {
	tests := []struct {
		typ, valueMethod, method string
		want                     DerivationMethod
	}{
		{"bp_application", "1", "0", DerivedMaximum},
		{"bp_application", "1", "2", DerivedMaximum}, // method ignored when derived
		{"bp_application", "", "", DerivedMaximum},   // default 1
		{"bp_businessprocess", "", "", ManualNoEffect},
		{"bp_itsystem", "0", "1", ManualDistribution},
		{"bp_itsystem", "0", "2", ManualAccumulation},
	}
	for _, tt := range tests {
		got, err := ParseDerivation(tt.typ, tt.valueMethod, tt.method)
		if err != nil || got != tt.want {
			t.Errorf("%+v: got %v, %v", tt, got, err)
		}
	}
	if _, err := ParseDerivation("bp_itsystem", "0", "3"); err == nil {
		t.Error("expected error for method 3")
	}
}

func TestParseOptionIDs(t *testing.T) {
	if s, _ := ParseImplementationStatus("bp_requirement_implementation_status_partially"); s != StatusPartially {
		t.Errorf("status: %v", s)
	}
	if s, _ := ParseImplementationStatus("bp_safeguard_implementation_status_na"); s != StatusNA {
		t.Errorf("safeguard status: %v", s)
	}
	if s, err := ParseImplementationStatus(""); err != nil || s != StatusNotAssessed {
		t.Errorf("empty status: %v %v", s, err)
	}
	if _, err := ParseImplementationStatus("bp_requirement_implementation_status_maybe"); err == nil {
		t.Error("expected error")
	}
	if q, _ := ParseQualifier("bp_requirement_qualifier_high"); q != QualifierHigh {
		t.Errorf("qualifier: %v", q)
	}
	if r, _ := ParseRiskTreatment("bp_threat_risk_treatment_option_transfer_of_risk"); r != TreatmentTransfer {
		t.Errorf("treatment: %v", r)
	}
	if n, _ := ParseRiskLevel("frequency", "frequency03"); n != 3 {
		t.Errorf("frequency: %d", n)
	}
	if _, err := ParseRiskLevel("risk", "impact01"); err == nil {
		t.Error("expected prefix mismatch error")
	}
}

func TestParseBCMAndDates(t *testing.T) {
	if _, ok, _ := ParseMTPD("-1"); ok {
		t.Error("-1 must be not assessed")
	}
	if d, ok, _ := ParseMTPD("2"); !ok || d != 72*time.Hour {
		t.Errorf("mtpd 2: %v %v", d, ok)
	}
	if d, ok, _ := ParseMTPD("0"); !ok || d != 0 {
		t.Errorf("mtpd 0 (keine MTPD): %v %v", d, ok)
	}
	if l, ok, _ := ParseRPO("4"); !ok || l != "täglich (Werktag)" {
		t.Errorf("rpo: %q", l)
	}
	ts, ok, err := ParseDate("1792065600000")
	if err != nil || !ok || ts.Year() != 2026 {
		t.Errorf("date: %v %v %v", ts, ok, err)
	}
}
