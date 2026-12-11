#!/usr/bin/env python3
"""Checks that every t("…") key in web/src has an English translation.

German is the source language (the key); English dictionaries are
src/locales/en/*.json. Exit code 1 lists the missing keys.
"""
import glob
import json
import pathlib
import re
import sys

root = pathlib.Path(__file__).resolve().parent.parent
keys = {}
for f in glob.glob(str(root / "src/**/*.ts*"), recursive=True):
    for m in re.finditer(r'\bt\(\s*("(?:[^"\\]|\\.)*")', pathlib.Path(f).read_text()):
        keys.setdefault(json.loads(m.group(1)), f)
    for m in re.finditer(r'i18nKey="((?:[^"\\]|\\.)*)"', pathlib.Path(f).read_text()):
        keys.setdefault(m.group(1), f)
en = {}
for f in glob.glob(str(root / "src/locales/en/*.json")):
    en.update(json.loads(pathlib.Path(f).read_text()))
fehlend = sorted(k for k in keys if k not in en and k + "_other" not in en)
for k in fehlend:
    print(f"fehlt: {k!r} ({pathlib.Path(keys[k]).relative_to(root)})")
print(f"{len(keys)} Schlüssel, {len(fehlend)} ohne englische Übersetzung")
sys.exit(1 if fehlend else 0)
