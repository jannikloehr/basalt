# OWASP AISVS

`aisvs.catalog.json` is the **OWASP AI Security Verification Standard (AISVS) 1.01**, converted to OSCAL 1.1.3 for Basalt.

- **Source:** https://github.com/OWASP/AISVS, folder `1.01/en`, commit `e50844b0805be09b6c4b74b6387ace2a2fe93925`
- **Licence:** Creative Commons Attribution-ShareAlike 4.0 (CC BY-SA 4.0), © OWASP Foundation. The converted catalogue is distributed under the same licence.
- **Changes:** Structure converted to OSCAL. Short titles are derived from the first sentence of each requirement. The requirement texts are unchanged (English). Requirements marked "removed" upstream are omitted.

## Mapping

| AISVS | Basalt |
|---|---|
| Chapter C1–C12 | group |
| Section, e.g. C2.1 | sub-group |
| Requirement 2.1.1 | `AISVS-C2.1.1` |
| Level 1 | MUSS, security level normal |
| Level 2 | SOLLTE, security level normal |
| Level 3 | SOLLTE, security level elevated (only for high protection requirements) |

All requirements carry the target object category **„KI-System (AISVS)“**. Assign it to the applications or IT systems that are AI systems; only these receive the AISVS requirements. There is no fallback onto the information domain.

## Update

```sh
SSL_CERT_FILE=/etc/ssl/cert.pem python3 -I aisvs_konvertieren.py
```

Change `COMMIT` and `VERSION` in the script for a new release.
