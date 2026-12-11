package vna

// Decoding of verinice attribute values for the modernized IT-Grundschutz
// (bp_*) object types.
//
// Source of truth: SNCA.xml in the verinice repository
// (sernet.gs.server/WebContent/WEB-INF/SNCA.xml, commit 09d0417, 2025-11-18)
// plus sernet.gs.service/src/sernet/verinice/model/bp/** for risk and dates.

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ProtectionLevel is verinice's numericoption 0..4 for bp_X_value_{confidentiality,integrity,availability}.
type ProtectionLevel int

const (
	ProtectionUnedited ProtectionLevel = 0 // "Unbearbeitet" – not set
	ProtectionLow      ProtectionLevel = 1 // "Unkritisch"
	ProtectionNormal   ProtectionLevel = 2
	ProtectionHigh     ProtectionLevel = 3 // "Hoch"
	ProtectionVeryHigh ProtectionLevel = 4 // "Sehr hoch"
)

// ParseProtectionLevel treats a missing/empty value as unedited.
func ParseProtectionLevel(v string) (ProtectionLevel, error) {
	if v == "" {
		return ProtectionUnedited, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > 4 {
		return 0, fmt.Errorf("vna: invalid protection level %q", v)
	}
	return ProtectionLevel(n), nil
}

// DerivationMethod combines bp_X_value_method_<goal> (1 = maximum principle)
// with bp_X_method_<goal> (0 none, 1 distribution effect, 2 accumulation effect),
// which only applies when the value is entered manually.
type DerivationMethod string

const (
	DerivedMaximum       DerivationMethod = "maximum"      // inherited via maximum principle
	ManualNoEffect       DerivationMethod = "manual"       // entered by hand
	ManualDistribution   DerivationMethod = "distribution" // Verteilungseffekt (downgrade)
	ManualAccumulation   DerivationMethod = "accumulation" // Kumulationseffekt (upgrade)
	defaultValueMethodBP                  = "0"            // bp_businessprocess defaults to manual
)

// ParseDerivation decodes the two method attributes. objectType is needed
// because the default for an absent value_method differs (1, except 0 for
// bp_businessprocess).
func ParseDerivation(objectType, valueMethod, method string) (DerivationMethod, error) {
	if valueMethod == "" {
		valueMethod = "1"
		if objectType == "bp_businessprocess" {
			valueMethod = defaultValueMethodBP
		}
	}
	switch valueMethod {
	case "1":
		return DerivedMaximum, nil
	case "0":
	default:
		return "", fmt.Errorf("vna: invalid value_method %q", valueMethod)
	}
	switch method {
	case "", "0":
		return ManualNoEffect, nil
	case "1":
		return ManualDistribution, nil
	case "2":
		return ManualAccumulation, nil
	}
	return "", fmt.Errorf("vna: invalid derivation method %q", method)
}

// ImplementationStatus of a bp_requirement (or bp_safeguard). "" = not assessed.
type ImplementationStatus string

const (
	StatusNotAssessed ImplementationStatus = ""
	StatusYes         ImplementationStatus = "yes"
	StatusPartially   ImplementationStatus = "partially"
	StatusNo          ImplementationStatus = "no"
	StatusNA          ImplementationStatus = "na" // entbehrlich / not applicable
)

// ParseImplementationStatus accepts bp_requirement_implementation_status_* and
// bp_safeguard_implementation_status_* option ids.
func ParseImplementationStatus(v string) (ImplementationStatus, error) {
	if v == "" {
		return StatusNotAssessed, nil
	}
	_, suffix, ok := strings.Cut(v, "_implementation_status_")
	if ok {
		switch s := ImplementationStatus(suffix); s {
		case StatusYes, StatusPartially, StatusNo, StatusNA:
			return s, nil
		}
	}
	return "", fmt.Errorf("vna: invalid implementation status %q", v)
}

// Qualifier is the requirement category (Basis/Standard/erhöhter Schutzbedarf).
type Qualifier string

const (
	QualifierNone     Qualifier = ""
	QualifierBasic    Qualifier = "basic"
	QualifierStandard Qualifier = "standard"
	QualifierHigh     Qualifier = "high"
)

func ParseQualifier(v string) (Qualifier, error) {
	if v == "" {
		return QualifierNone, nil
	}
	_, suffix, ok := strings.Cut(v, "_qualifier_")
	if ok {
		switch q := Qualifier(suffix); q {
		case QualifierBasic, QualifierStandard, QualifierHigh:
			return q, nil
		}
	}
	return "", fmt.Errorf("vna: invalid qualifier %q", v)
}

// RiskTreatment is bp_threat_risk_treatment_option.
type RiskTreatment string

const (
	TreatmentNone      RiskTreatment = ""
	TreatmentAvoid     RiskTreatment = "avoid"
	TreatmentReduce    RiskTreatment = "reduce"
	TreatmentTransfer  RiskTreatment = "transfer"
	TreatmentAccept    RiskTreatment = "accept"
	treatmentOptPrefix               = "bp_threat_risk_treatment_option_"
)

func ParseRiskTreatment(v string) (RiskTreatment, error) {
	switch strings.TrimPrefix(v, treatmentOptPrefix) {
	case "":
		return TreatmentNone, nil
	case "risk_avoidance":
		return TreatmentAvoid, nil
	case "risk_reduction":
		return TreatmentReduce, nil
	case "transfer_of_risk":
		return TreatmentTransfer, nil
	case "risk_acceptance":
		return TreatmentAccept, nil
	}
	return "", fmt.Errorf("vna: invalid risk treatment %q", v)
}

// ParseRiskLevel decodes frequencyNN / impactNN / riskNN ids into a 1-based
// index. The labels and the matrix are configurable per IT network in
// verinice, so the index must be interpreted with that network's risk
// configuration (default: 4 levels each).
func ParseRiskLevel(prefix, v string) (int, error) {
	if v == "" {
		return 0, nil
	}
	num, ok := strings.CutPrefix(v, prefix)
	n, err := strconv.Atoi(num)
	if !ok || err != nil || n < 1 {
		return 0, fmt.Errorf("vna: invalid %s level %q", prefix, v)
	}
	return n, nil
}

// MTPD is the maximum tolerable period of disruption (BSI 200-4).
// ok=false means "not assessed" (-1 or empty). A zero duration with ok=true
// means "keine MTPD".
func ParseMTPD(v string) (d time.Duration, ok bool, err error) {
	durations := map[string]time.Duration{
		"0": 0, "1": 24 * time.Hour, "2": 3 * 24 * time.Hour, "3": 7 * 24 * time.Hour,
		"4": 14 * 24 * time.Hour, "5": 30 * 24 * time.Hour,
	}
	if v == "" || v == "-1" || v == "6" { // 6 = "-" (no change, mtpd2 only)
		return 0, false, nil
	}
	d, found := durations[v]
	if !found {
		return 0, false, fmt.Errorf("vna: invalid MTPD %q", v)
	}
	return d, true, nil
}

// RPO labels (bp_X_bcm_rpo); index 0 = "-", -1/empty = not assessed.
var rpoLabels = map[string]string{
	"0": "-", "1": "transaktionsgenau", "2": "stündlich", "3": "12:00 am Tag",
	"4": "täglich (Werktag)", "5": "täglich (Kalendertag)", "6": "wöchentlich",
	"7": "monatlich", "8": "quartalsweise", "9": "jährlich",
}

func ParseRPO(v string) (label string, ok bool, err error) {
	if v == "" || v == "-1" {
		return "", false, nil
	}
	l, found := rpoLabels[v]
	if !found {
		return "", false, fmt.Errorf("vna: invalid RPO %q", v)
	}
	return l, true, nil
}

// ParseDate decodes verinice date attributes (epoch milliseconds as string).
func ParseDate(v string) (t time.Time, ok bool, err error) {
	if v == "" {
		return time.Time{}, false, nil
	}
	ms, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("vna: invalid date %q", v)
	}
	return time.UnixMilli(ms).UTC(), true, nil
}
