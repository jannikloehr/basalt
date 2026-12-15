package httpapi

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// Chat webhooks (Slack and compatible, Microsoft Teams Workflows): a short
// German summary instead of Basalt's JSON. Like the JSON it names only the
// kinds and numbers of changes and links to Basalt – no names, no contents
// and not who changed what: a chat channel has its own audience.

var chatTypName = map[string][2]string{ // singular, plural
	"informationsverbund":   {"Informationsverbund", "Informationsverbünde"},
	"zielobjekt":            {"Zielobjekt", "Zielobjekte"},
	"beziehung":             {"Beziehung", "Beziehungen"},
	"schutzbedarf":          {"Schutzbedarf", "Schutzbedarfe"},
	"umsetzung":             {"Umsetzungseintrag", "Umsetzungseinträge"},
	"nachweis":              {"Nachweis", "Nachweise"},
	"risiko":                {"Risiko", "Risiken"},
	"risiko_objekt":         {"Risikoobjekt", "Risikoobjekte"},
	"modellierung_ausnahme": {"Modellierungsentscheidung", "Modellierungsentscheidungen"},
	"verbund_katalog":       {"Katalogzuordnung", "Katalogzuordnungen"},
	"soa_eintrag":           {"SoA-Eintrag", "SoA-Einträge"},
	"tisax_bewertung":       {"TISAX-Bewertung", "TISAX-Bewertungen"},
	"tisax_label":           {"TISAX-Label", "TISAX-Labels"},
	"bia":                   {"BIA-Eintrag", "BIA-Einträge"},
	"bcm_ressource":         {"BCM-Ressource", "BCM-Ressourcen"},
	"audit_vorhaben":        {"Audit", "Audits"},
	"audit_pruefpunkt":      {"Prüfpunkt", "Prüfpunkte"},
	"verbund_stand":         {"Stand", "Stände"},
}

var chatAktion = map[string]string{"create": "neu", "update": "geändert", "delete": "gelöscht", "restore": "wiederhergestellt"}

// chatText summarises a delivery, e.g. "Basalt: 4 Änderungen in einem
// Informationsverbund – Zielobjekte: 2 neu, 1 geändert; Risiko: 1 geändert".
func (s *Server) chatText(msg WebhookNachricht) string {
	if msg.Typ == "ping" {
		return "Basalt: Testnachricht – dieser Kanal erhält ab jetzt Hinweise auf Änderungen."
	}
	type zaehler struct {
		typ    string
		aktion map[string]int
		n      int
	}
	var typen []*zaehler
	verbuende := map[uuid.UUID]bool{}
	for _, e := range msg.Ereignisse {
		if e.VerbundID != uuid.Nil {
			verbuende[e.VerbundID] = true
		}
		i := slices.IndexFunc(typen, func(z *zaehler) bool { return z.typ == e.Typ })
		if i < 0 {
			typen = append(typen, &zaehler{typ: e.Typ, aktion: map[string]int{}})
			i = len(typen) - 1
		}
		typen[i].aktion[e.Aktion]++
		typen[i].n++
	}
	slices.SortStableFunc(typen, func(a, b *zaehler) int { return cmp.Compare(b.n, a.n) })
	var teile []string
	for _, z := range typen {
		name := chatTypName[z.typ]
		titel := cmp.Or(name[0], z.typ)
		if z.n > 1 {
			titel = cmp.Or(name[1], z.typ)
		}
		var a []string
		for _, k := range []string{"create", "update", "delete", "restore"} {
			if n := z.aktion[k]; n > 0 {
				a = append(a, fmt.Sprintf("%d %s", n, chatAktion[k]))
			}
		}
		teile = append(teile, titel+": "+strings.Join(a, ", "))
	}
	wo := "einem Informationsverbund"
	if len(verbuende) == 0 {
		wo = "Basalt"
	}
	if len(verbuende) > 1 {
		wo = fmt.Sprintf("%d Informationsverbünden", len(verbuende))
	}
	n := len(msg.Ereignisse)
	wort := "Änderungen"
	if n == 1 {
		wort = "Änderung"
	}
	text := fmt.Sprintf("%d %s in %s – %s", n, wort, wo, strings.Join(teile, "; "))
	if wo != "Basalt" {
		text = "Basalt: " + text
	}
	link := s.appLink("/")
	if len(verbuende) == 1 {
		for id := range verbuende {
			link = s.appLink("/verbuende/" + id.String())
		}
	}
	if link != "" {
		text += "\n\n" + link // Teams renders a single line break as a space
	}
	return text
}

// chatNachricht wraps the text for the chat service.
func chatNachricht(format, text string) any {
	if format == "teams" {
		// Teams Workflows ("Send webhook alerts to a channel"): a message
		// with an Adaptive Card.
		return map[string]any{
			"type": "message",
			"attachments": []any{map[string]any{
				"contentType": "application/vnd.microsoft.card.adaptive",
				"content": map[string]any{
					"$schema": "http://adaptivecards.io/schemas/adaptive-card.json",
					"type":    "AdaptiveCard",
					"version": "1.4",
					"body":    []any{map[string]any{"type": "TextBlock", "text": text, "wrap": true}},
				},
			}},
		}
	}
	// Slack incoming webhooks; Mattermost and Rocket.Chat take the same.
	return map[string]string{"text": text}
}
