#!/usr/bin/env python3
"""Builds aisvs.catalog.json (OSCAL 1.1.3) from the OWASP AISVS sources.

Source: https://github.com/OWASP/AISVS (CC BY-SA 4.0), version 1.01, pinned
to a commit so the result is reproducible. Mapping to Basalt:

- chapters C1..C12 -> groups, sections C1.1 ... -> sub-groups
- each requirement "x.y.z" -> control "AISVS-Cx.y.z" with the full text
- Level 1 -> MUSS, normal; Level 2 -> SOLLTE, normal;
  Level 3 -> SOLLTE, erhöht (applies to high protection requirements)
- target object category "KI-System (AISVS)": the requirements apply to
  target objects carrying this category (assigned deliberately, like
  Bausteine)

Usage: python3 -I aisvs_konvertieren.py   (writes aisvs.catalog.json here)
"""
import json
import pathlib
import re
import urllib.request
import uuid

COMMIT = "e50844b0805be09b6c4b74b6387ace2a2fe93925"
VERSION = "1.01"
BASE = f"https://raw.githubusercontent.com/OWASP/AISVS/{COMMIT}/{VERSION}/en/"
KAPITEL = [
    "0x10-C01-Training-Data-Integrity-and-Traceability.md",
    "0x10-C02-Input-Validation.md",
    "0x10-C03-Model-Lifecycle-Management.md",
    "0x10-C04-Infrastructure.md",
    "0x10-C05-Access-Control-and-Identity.md",
    "0x10-C06-Supply-Chain.md",
    "0x10-C07-Model-Behavior.md",
    "0x10-C08-Memory-Embeddings-and-Vector-Database.md",
    "0x10-C09-Orchestration-and-Agentic-Action.md",
    "0x10-C10-MCP-Security.md",
    "0x10-C11-Adversarial-Robustness.md",
    "0x10-C12-Monitoring-and-Logging.md",
]
KATEGORIE = "KI-System (AISVS)"
NS = uuid.UUID("6b2f1a52-6d3c-4c5e-9a1e-41495356530a")  # stable ids

ZEILE = re.compile(r"^\|\s*\*\*(\d+\.\d+\.\d+)\*\*\s*\|\s*(.+?)\s*\|\s*([123])\s*\|")


def laden(name: str) -> str:
    with urllib.request.urlopen(BASE + name, timeout=30) as r:  # noqa: S310 (fixed https URL)
        return r.read().decode("utf-8")


def bereinigen(s: str) -> str:
    s = s.replace("**", "").replace("<br>", " ")
    return re.sub(r"\s+", " ", s).strip()


def kurztitel(text: str) -> str:
    t = re.sub(r"^Verify that\s+", "", text)
    t = t[0].upper() + t[1:] if t else t
    satz = re.split(r"(?<=[.;:])\s", t)[0].rstrip(".;:")
    if len(satz) <= 90:
        return satz
    return satz[:90].rsplit(" ", 1)[0] + " …"


def kapitel(md: str):
    titel = re.search(r"^# (C\d+) (.+)$", md, re.M)
    kid, ktitel = titel.group(1), titel.group(2).strip()
    ziel = ""
    m = re.search(r"## Control Objective\s+(.+?)\n\s*\n", md, re.S)
    if m:
        ziel = bereinigen(m.group(1))
    gruppen = []
    for abschnitt in re.split(r"^## (?=C\d+\.\d+ )", md, flags=re.M)[1:]:
        kopf, _, rest = abschnitt.partition("\n")
        sid, stitel = kopf.split(" ", 1)
        controls = []
        for zeile in rest.splitlines():
            z = ZEILE.match(zeile)
            if not z:
                continue
            nr, text, level = z.group(1), bereinigen(z.group(2)), int(z.group(3))
            modal = "MUSS" if level == 1 else "SOLLTE"
            niveau = "erhöht" if level == 3 else "normal-SdT"
            cid = f"AISVS-C{nr}"
            controls.append({
                "id": cid,
                "class": "requirement",
                "title": kurztitel(text),
                "props": [
                    {"name": "sec_level", "value": niveau},
                    {"name": "aisvs_level", "value": str(level)},
                    {"name": "target_object_categories", "value": KATEGORIE},
                    {"name": "tags", "value": f"AISVS; {kid}; L{level}"},
                ],
                "parts": [{"id": f"{cid}_statement", "name": "statement", "prose": text,
                           "props": [{"name": "modal_verb", "value": modal}]}],
            })
        if controls:
            gruppen.append({"id": f"AISVS-{sid}", "class": "section", "title": f"{sid} {stitel.strip()}", "controls": controls})
    return {"id": f"AISVS-{kid}", "class": "chapter", "title": f"{kid} {ktitel}",
            "parts": [{"id": f"AISVS-{kid}_ziel", "name": "overview", "prose": ziel}] if ziel else [],
            "groups": gruppen}


def main():
    gruppen = [kapitel(laden(n)) for n in KAPITEL]
    anzahl = sum(len(s["controls"]) for g in gruppen for s in g["groups"])
    katalog = {"catalog": {
        "uuid": str(uuid.uuid5(NS, f"aisvs-{VERSION}-{COMMIT}")),
        "metadata": {
            "title": "OWASP AI Security Verification Standard (AISVS)",
            "version": VERSION,
            "last-modified": "2026-11-08T23:28:41Z",
            "oscal-version": "1.1.3",
            "props": [{"name": "source-commit", "value": COMMIT}],
            "remarks": "OWASP AISVS (github.com/OWASP/AISVS), CC BY-SA 4.0. Converted for Basalt; level mapping see aisvs_konvertieren.py.",
        },
        "groups": gruppen,
    }}
    ziel = pathlib.Path(__file__).with_name("aisvs.catalog.json")
    ziel.write_text(json.dumps(katalog, ensure_ascii=False, indent=1) + "\n", encoding="utf-8")
    print(f"{len(gruppen)} Kapitel, {anzahl} Anforderungen -> {ziel.name}")


if __name__ == "__main__":
    main()
