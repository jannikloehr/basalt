# Basalt – user guide (short version)

Basalt is an open-source information security management system (ISMS) based on the BSI IT-Grundschutz methodology (BSI Standards 200-2, 200-3, 200-4), with Grundschutz++, NIS2, DORA, ISO/IEC 27001 and TISAX. The detailed handbook is in German ([docs/handbuch](../handbuch/)); this page summarises the workflow.

Switch the interface language in the user menu → **Sprache / Language**. Personal display settings (text size, font, contrast, spacing, motion) are under **Display & accessibility**.

## Workflow

1. **Create an information domain** (the scope) and choose its **frameworks**: IT-Grundschutz (Grundschutz++ or the Kompendium) with an approach (Basic, Standard or Core Protection), and/or NIS2, DORA, ISO/IEC 27001, TISAX or custom catalogues. A domain without an IT-Grundschutz catalogue follows those frameworks only.
2. **Structure analysis:** record business processes, information, applications, IT/ICS/IoT systems, networks, rooms, people and service providers; link them with dependencies. The **network plan** is generated from it.
3. **Protection requirements:** determine confidentiality, integrity and availability (normal, high, very high) for processes and information; other objects inherit them by the maximum principle, deviations (cumulative or distribution effect) need a justification.
4. **Modelling & IT-Grundschutz Check:** requirements are assigned automatically by object category and protection requirements; record the implementation status (implemented, partially, not implemented, dispensable) with owner and due date.
5. **Risk analysis (200-3):** for objects that need one, classify threats by frequency and impact, decide on treatment (mitigation, avoidance, transfer, acceptance) and assess the residual risk.
6. **BCM (200-4):** business impact analysis per process (MTD, RTO, RPO) and comparison with the recovery times of supporting resources.
7. **Methodology check:** checks the whole approach for gaps before an audit.
8. **Reports:** management summary, reference documents A.1–A.6, Statement of Applicability, ISA result, BIA, network plan, cross-reference tables – as PDF, DOCX, XLSX or CSV in your corporate design. Export as Basalt archive or OSCAL SSP / POA&M.

## Glossary

| German | English |
|---|---|
| Informationsverbund | information domain |
| Zielobjekt | target object |
| Schutzbedarf | protection requirements |
| Baustein | module |
| Anforderung | requirement |
| Modellierung | modelling |
| IT-Grundschutz-Check | IT-Grundschutz Check |
| Gefährdung (elementare) | (elementary) threat |
| Realisierungsplan | implementation plan |
| Änderungsprotokoll | audit trail |
| Mandant | tenant |
| ISB (Informationssicherheitsbeauftragte/r) | information security officer (ISO) |

## Integrations

- **Imports:** verinice (VNA), verinice.veo, OSCAL SSP, custom catalogues (Excel/CSV/OSCAL), Basalt archive.
- **MCP:** a read-only Model Context Protocol endpoint lets AI assistants query the tenant's ISMS data ([docs/mcp.md](../mcp.md), German).
