#!/usr/bin/env python3
"""Converts the IT-Grundschutz-Profil "Basis-Absicherung Kommunalverwaltung"
(AG koBA, CC BY-SA 3.0 DE) into a Grisma template.

Usage:
  curl -o koba.pdf 'https://www.bsi.bund.de/SharedDocs/Downloads/DE/BSI/Grundschutz/Hilfsmittel/Profile/Basis_Absicherung_Kommunalverwaltung.pdf?__blob=publicationFile'
  pdftotext -layout koba.pdf koba.txt
  python3 profil_koba_konvertieren.py koba.txt > profil-kommunalverwaltung-basis.grisma.json

Only the structure is taken over: target objects of the reference
architecture (chapter 8.1) and which Bausteine apply to them (chapter 9).
The texts ("Besonderheiten", notes) stay in the profile; the requirement
selection per Baustein is listed in the object description as a pointer.
"""
import json
import re
import sys

TYP = {"G": "gebaeude", "R": "raum", "F": "geraet", "IT": "it_system", "N": "netz", "A": "anwendung"}
# Network components (firewall, router, PBX, VoIP) are systems, not networks.
KOMPONENTEN = {"N08", "N09", "N10", "N11"}


def main(pfad):
    zeilen = open(pfad, encoding="utf-8").read().splitlines()
    objekte, reihenfolge = {}, []
    in_ref = False
    for z in zeilen:
        s = z.strip()
        if s.startswith("8.1 Untersuchungsgegenstand"):
            in_ref = True
        elif s.startswith("8.2 Netzplan"):
            in_ref = False
        if not in_ref:
            continue
        m = re.match(r"^•\s+([A-Z]+)(\d{2})\s+(.+)$", s)
        if m:
            kurz = m.group(1) + m.group(2)
            typ = "it_system" if kurz in KOMPONENTEN else TYP[m.group(1)]
            objekte[kurz] = {"id": kurz, "typ": typ, "kuerzel": kurz, "name": m.group(3).strip(), "beschreibung": "",
                             "anzahl": 1, "verantwortlich": "", "attribute": {"kategorien": []}}
            reihenfolge.append(kurz)

    aktuelle = []      # target objects of the current section (empty = Verbund)
    verbund = []       # Bausteine for the whole Verbund
    anforderungen = {}  # (objects, Baustein) → requirement selection
    in_anf = False
    baustein = None
    for z in zeilen:
        s = z.strip()
        if s.startswith("9 ANFORDERUNGEN"):
            in_anf = True
        if not in_anf or s.startswith("10 "):
            if s.startswith("10 ") and in_anf:
                break
            continue
        m = re.match(r"^9\.2\.\d+(\.\d+)?\s+.*\((?:Objekte?\s+)?([A-Z]+\d{2}(?:(?:, | und )[A-Z]+\d{2})*)\)\s*$", s)
        if m:
            aktuelle = re.findall(r"[A-Z]+\d{2}", m.group(2))
            continue
        if re.match(r"^9\.2\.1 Allgemein", s) or re.match(r"^9\.1 ", s):
            aktuelle = []
        m = re.match(r"^9\.[12](\.\d+)+\s+([A-Z]{3,4}(\.\d+)+)\s+-\s+(.+)$", s)
        if m:
            baustein = m.group(2) + " " + m.group(4).strip()
            if aktuelle:
                for o in aktuelle:
                    if o in objekte and baustein not in objekte[o]["attribute"]["kategorien"]:
                        objekte[o]["attribute"]["kategorien"].append(baustein)
            elif baustein not in verbund:
                verbund.append(baustein)
            continue
        m = re.match(r"^Anforderungen\s+(.+)$", s)
        if m and baustein:
            anforderungen[(tuple(aktuelle), baustein)] = re.sub(r"\s+", " ", m.group(1))

    for (objs, b), auswahl in anforderungen.items():
        for o in objs:
            if o in objekte:
                objekte[o]["beschreibung"] += f"{b.split(' ')[0]}: {auswahl}\n"
    archiv = {
        "format": "basalt-archiv", "version": 1, "erstellt": "2023-11-13T00:00:00Z",
        "erstelltVon": "profil_koba_konvertieren.py", "anwendung": "Grisma",
        "vorlage": {
            "titel": "IT-Grundschutz-Profil Basis-Absicherung Kommunalverwaltung",
            "herausgeber": "Arbeitsgruppe kommunale Basis-Absicherung (AG koBA) der kommunalen Spitzenverbände",
            "version": "4.0 (2023)",
            "quelle": "https://www.bsi.bund.de/SharedDocs/Downloads/DE/BSI/Grundschutz/Hilfsmittel/Profile/Basis_Absicherung_Kommunalverwaltung.html",
            "hinweis": ("Basis-Absicherung nach IT-Grundschutz-Kompendium Edition 2023. Übernommen sind die Referenzarchitektur "
                        "und die Zuordnung der System-Bausteine; die Prozess-Bausteine gelten für den ganzen Verbund. "
                        "Die Anforderungsauswahl je Baustein steht in der Beschreibung des Zielobjekts, Besonderheiten "
                        "und Hinweise im Profil selbst. Lizenz: CC BY-SA 3.0 DE, © AG koBA; bearbeitet (nur Struktur) für Grisma."),
        },
        "verbund": {"name": "Kommunalverwaltung (Profil Basis-Absicherung)",
                    "beschreibung": "Prozess-Bausteine für den ganzen Verbund: " + ", ".join(b.split(" ")[0] for b in verbund),
                    "vorgehensweise": "basis"},
        "kataloge": [{"kuerzel": "ITGS2023", "version": "", "titel": "IT-Grundschutz-Kompendium Edition 2023", "typ": "kompendium", "system": True}],
        "objekte": [objekte[k] | {"beschreibung": objekte[k]["beschreibung"].strip()} for k in reihenfolge],
        "beziehungen": [], "schutzbedarf": [], "ausnahmen": [], "umsetzung": [], "risiken": [], "risikoObjekte": [],
    }
    json.dump(archiv, sys.stdout, ensure_ascii=False, indent=2)
    sys.stdout.write("\n")


if __name__ == "__main__":
    main(sys.argv[1])
