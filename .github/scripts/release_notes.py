# Prints the CHANGELOG section of one version (e.g. 1.5.1) as release notes.
import re, sys
version, pfad = sys.argv[1], sys.argv[2]
text = open(pfad, encoding="utf-8").read()
m = re.search(r"^## \[" + re.escape(version) + r"\][^\n]*\n(.*?)(?=^## \[|\Z)", text, re.S | re.M)
if not m:
    sys.exit(f"CHANGELOG: kein Abschnitt für {version}")
print(m.group(1).strip())
