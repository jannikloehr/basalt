package vna

import (
	"regexp"
	"strings"
)

var protectionAttr = regexp.MustCompile(`^bp_[a-z]+_value_(confidentiality|integrity|availability)$`)

// DecodeCheck tries to decode every known coded attribute and returns the
// number of successfully decoded values and failures per attribute name.
// It is part of the import dry-run: failures mean the mapping is incomplete.
func (a *Archive) DecodeCheck() (decoded int, failures map[string]int) {
	failures = map[string]int{}
	try := func(name string, err error) {
		if err != nil {
			failures[name]++
		} else {
			decoded++
		}
	}
	a.Walk(func(o, _ *Object, _ int) bool {
		for name, vals := range o.Attrs {
			for _, v := range vals {
				switch {
				case protectionAttr.MatchString(name):
					_, err := ParseProtectionLevel(v)
					try(name, err)
				case strings.HasSuffix(name, "_implementation_status"):
					_, err := ParseImplementationStatus(v)
					try(name, err)
				case strings.HasSuffix(name, "_qualifier") && o.Type != "bp_itnetwork":
					_, err := ParseQualifier(v)
					try(name, err)
				case name == "bp_threat_risk_treatment_option":
					_, err := ParseRiskTreatment(v)
					try(name, err)
				case strings.HasPrefix(name, "bp_threat_risk_") && strings.HasSuffix(name, "_frequency"):
					_, err := ParseRiskLevel("frequency", v)
					try(name, err)
				case strings.HasPrefix(name, "bp_threat_risk_") && strings.HasSuffix(name, "_impact"):
					_, err := ParseRiskLevel("impact", v)
					try(name, err)
				case strings.HasPrefix(name, "bp_threat_risk_") && strings.HasSuffix(name, "_risk"):
					_, err := ParseRiskLevel("risk", v)
					try(name, err)
				case strings.HasSuffix(name, "_bcm_mtpd1") || strings.HasSuffix(name, "_bcm_mtpd2") || strings.HasSuffix(name, "_bcm_mtpdMIN"):
					_, _, err := ParseMTPD(v)
					try(name, err)
				case strings.HasSuffix(name, "_bcm_rpo"):
					_, _, err := ParseRPO(v)
					try(name, err)
				case strings.HasSuffix(name, "_date"):
					_, _, err := ParseDate(v)
					try(name, err)
				}
			}
		}
		return true
	})
	return decoded, failures
}
