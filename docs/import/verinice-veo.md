# Import aus verinice.veo – Formatnotizen

Stand der Recherche aus den öffentlichen Quellen (SerNet/verinice-veo, -web, -reporting, -web-documentation). Grundlage für den geplanten Importer.

## Export

- `GET /units/{id}/export` – Unit-Dump; `Accept: application/json` liefert **v1**, `Accept: application/vnd.sernet.verinice.unit-dump.v2+json` liefert **v2**.
- Aufbau: `{ unit, domains[], elements[] (type = asset|control|document|incident|person|process|scenario|scope), risks[] }`.
- v1: `links` und `customAspects` direkt am Element, Domänen mit vollständiger Definition (`elementTypeDefinitions`, `riskDefinitions`). v2: `links`/`customAspects` je Domäne unter `domains[<domainId>]`, Domänen nur mit Metadaten. **Für den Import ist v1 vorzuziehen**, weil Untertypen, Linktypen und Risikodefinitionen enthalten sind.
- Referenzen: `{"targetUri": "/veo/<typ>/<uuid>"}` – UUID ist das letzte Pfadsegment.

## Elemente

- Gemeinsam: `id`, `type`, `name`, `designator`, `abbreviation`, `description`, `owner`, `domains{<domainId>: {subType, status, riskValues, decisionResults}}`, Kompositionen über `parts` bzw. bei Scopes `members`.
- Asset, Process, Scope: `controlImplementations[]` (modellierter Baustein: `control` → `CTL_Module`) und `requirementImplementations[]` (`control` → `CTL_Requirement`, `status` ∈ `UNKNOWN|YES|NO|PARTIAL|N_A`, `implementationStatement`, `implementationUntil`, `responsible`).
- Schutzbedarf (Grundschutz): `domains[D].riskValues.GSRA.potentialImpacts` (gesetzt), `…Calculated` (vererbt), `…Effective` (wirksam), Werte als Ordinalzahl je Kategorie; Begründungen in `potentialImpactExplanations`, Methode in `potentialImpactReasons` (`impact_reason_manual|cumulative|distributive`).
- Risiken: `risks[]` mit `scenario` (Gefährdung), `mitigation`, `riskOwner`, Bezugsobjekt (`asset|process|scope`) und je Risikodefinition `probability`, `impactValues`, `riskValues` (`inherentRisk`, `residualRisk`, `riskTreatments` ∈ `RISK_TREATMENT_REDUCTION|AVOIDANCE|ACCEPTANCE|TRANSFER|NONE`).

## Umsetzung (Stand 2026-12-11)

An einem echten v2-Export einer IT-Grundschutz-Unit (Domänen-Templateversion 3.0.0) erprobt: Untertypen `SCP_InformationDomain`, `PRO_BusinessProcess`, `AST_Application`, `AST_IT-System`, `AST_ICS-System`, `AST_Device`, `AST_Network`, `AST_Room`, `PER_Person`, `CTL_Family`, `CTL_Layer`, `CTL_Module`, `CTL_Requirement`, `SCN_AppliedThreat` bestätigt. Kennungen der Bausteine/Anforderungen tragen ein Schichtpräfix („10 INF.12“), das beim Import entfernt wird; die Kategorie B/S/H steht in `control_bpInformation_protectionApproach`, der Anforderungstext (HTML) in `control_bpCompendium_content`. Je Informationsverbund (Scope) entsteht ein Verbund; Risiken werden mit Gefährdung (Abkürzung des Szenarios, z. B. „G 0.34“), Häufigkeit, Auswirkung und Behandlung übernommen.

## Offen

- Die Schlüssel der Untertypen (z. B. `PRO_BusinessProcess`, `AST_Application`, `AST_IT-System`, `AST_Room`) und die Linknamen der IT-Grundschutz-Domäne sind **nicht öffentlich dokumentiert**. Bestätigt sind u. a. `SCP_InformationDomain`, `CTL_Module`, `CTL_Requirement`, `SCN_AppliedThreat`.
- Der Importer liest Untertypen und Linktypen deshalb dynamisch aus der Domänendefinition im v1-Export und nutzt `riskDefinitions.GSRA.impactInheritingLinks` für die vererbungsrelevanten Abhängigkeiten. **Zur Absicherung wird ein echter Export (v1) einer IT-Grundschutz-Unit benötigt.**
