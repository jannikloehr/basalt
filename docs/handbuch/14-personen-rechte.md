# 14 Personen, Rechte und Access Reviews

*Verwaltung → Personen & Rechte.* Sichtbar für ISB, Administration und Auditoren.

## Wer darf was

Die Seite zeigt je Person:

- **Rollen** – vergeben in Keycloak, als Gruppe `/tenants/<Mandant>/<Rolle>` oder als Realm-Rolle
- **Gruppen** – in Basalt gepflegt oder aus dem Identity Provider übernommen
- **Verbund-Zugriffe** – direkt oder über eine Gruppe, mit „lesen“/„bearbeiten“ und Regelwerken

Die Markierung *in Keycloak* bzw. *in Basalt* sagt, wo das Recht geändert wird; mit der Maus darüber siehst du die genaue Herkunft. Hinweise markieren Auffälligkeiten: nie angemeldet, seit über 90 Tagen nicht angemeldet, Konto in Keycloak deaktiviert, Realm-Rolle im Dienstleister-Betrieb.

Oben steht, woher die Daten kommen: **live aus Keycloak** (mit Service-Account) oder **Stand letzte Anmeldung**. Im zweiten Fall fehlen Konten, die sich nie angemeldet haben.

Verbünde ohne Zugriffsbeschränkung sehen alle Personen des Mandanten nach ihrer Rolle; sie stehen gesammelt über der Tabelle.

## Access Review durchführen

1. **Neues Access Review** – Titel, Fälligkeit und Intervall bis zum nächsten Review (z. B. 6 Monate). Basalt friert die aktuellen Rechte ein.
2. Jeden Eintrag **bestätigen** oder **entziehen** (mit Begründung). Eigene Rechte prüft eine andere Person (Vier-Augen-Prinzip).
   - *in Basalt*: Der Entzug wirkt sofort; die Person sieht den Verbund bzw. die Gruppe danach nicht mehr.
   - *in Keycloak*: Basalt vermerkt „Entzug angefordert“ und zeigt den `kcadm.sh`-Befehl für die Keycloak-Administration.
   - Ein Zugriff, der über eine Gruppe kommt, wird über die Gruppenmitgliedschaft entzogen.
3. **Abschließen**, sobald alles entschieden ist. Die nächste Fälligkeit ergibt sich aus Abschlussdatum und Intervall.
4. **Export (CSV)** als Nachweis, z. B. für ISO/IEC 27001 (Zugangsrechte) oder den IT-Grundschutz-Baustein ORP.4 (Identitäts- und Berechtigungsmanagement).

Jede Entscheidung steht mit Person, Zeitpunkt und Begründung im Änderungsprotokoll. Ist ein Review überfällig oder wurde noch keines durchgeführt, zeigt das Cockpit einen Hinweis; in der Mandanten-Übersicht und im iCal-Export erscheint die Fälligkeit je Mandant.
