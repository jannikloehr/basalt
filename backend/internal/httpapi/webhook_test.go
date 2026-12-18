package httpapi

import (
	"net/netip"
	"testing"
	"time"
)

// Webhook targets: never link-local (cloud metadata), multicast or
// unspecified; internal networks only when allowed.
func TestWebhookZiele(t *testing.T) {
	s := &Server{}
	for adr, soll := range map[string][2]bool{ // [extern only, with intern]
		"93.184.216.34":   {true, true},
		"2606:4700::1111": {true, true},
		"127.0.0.1":       {false, true},
		"::1":             {false, true},
		"10.1.2.3":        {false, true},
		"192.168.0.10":    {false, true},
		"100.64.0.1":      {false, true},
		"fd00::1":         {false, true},
		"::ffff:10.0.0.1": {false, true},
		"169.254.169.254": {false, false},
		"fe80::1":         {false, false},
		"0.0.0.0":         {false, false},
		"224.0.0.1":       {false, false},
		// IPv6 forms carrying an IPv4 address are judged by it.
		"64:ff9b::a9fe:a9fe":                   {false, false}, // NAT64 → 169.254.169.254
		"64:ff9b::a00:5":                       {false, true},  // NAT64 → 10.0.0.5
		"64:ff9b::5db8:d822":                   {true, true},   // NAT64 → public
		"64:ff9b:1::a00:1":                     {false, true},
		"2002:a00:1::1":                        {false, true}, // 6to4 → 10.0.0.1
		"2001:0:4136:e378:8000:63bf:f5ff:fffe": {false, true}, // Teredo → 10.0.0.1
		"::a00:1":                              {false, true}, // IPv4-compatible
		// Metadata and reserved addresses: never.
		"fd00:ec2::254":   {false, false},
		"100.100.100.200": {false, false},
		"168.63.129.16":   {false, false},
		"0.1.2.3":         {false, false},
		"255.255.255.255": {false, false},
		"198.18.0.1":      {false, false},
		"fec0::1":         {false, false},
	} {
		ip := netip.MustParseAddr(adr)
		s.Options.WebhookIntern = false
		if got := s.zielErlaubt(ip); got != soll[0] {
			t.Errorf("%s extern: %v", adr, got)
		}
		s.Options.WebhookIntern = true
		if got := s.zielErlaubt(ip); got != soll[1] {
			t.Errorf("%s intern: %v", adr, got)
		}
	}
	s.Options.WebhookIntern = false
	for _, u := range []string{"http://example.org/x", "https://127.0.0.1/x", "https://[::1]/x", "https://a:b@example.org", "https://example.org/#x"} {
		if s.pruefeWebhookURL(u) == "" {
			t.Errorf("%s zugelassen", u)
		}
	}
	if m := s.pruefeWebhookURL("https://cmdb.example.org/grisma?x=1"); m != "" {
		t.Errorf("gültige Adresse abgelehnt: %s", m)
	}
}

func TestWebhookPause(t *testing.T) {
	for n, soll := range map[int32]time.Duration{0: 0, 1: time.Minute, 2: 2 * time.Minute, 9: 256 * time.Minute, 10: webhookMaxPause, 40: webhookMaxPause} {
		if got := webhookPause(n); got != soll {
			t.Errorf("Pause %d: %v, erwartet %v", n, got, soll)
		}
	}
}
