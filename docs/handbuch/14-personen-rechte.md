# 14 Personen, Rechte und Access Reviews

*Verwaltung → Personen & Rechte.* Sichtbar für ISB, Administration und Auditoren.

## Wer darf was

Die Seite zeigt je Person:

- **Rollen** – vergeben unter *Benutzer verwalten*, über die Gruppen eines Identity Providers oder direkt in Keycloak (Gruppe `/tenants/<Mandant>/<Rolle>` oder Realm-Rolle)
- **Gruppen** – in Grisma gepflegt oder aus dem Identity Provider übernommen
- **Verbund-Zugriffe** – direkt oder über eine Gruppe, mit „lesen“/„bearbeiten“ und Regelwerken

Die Markierung *in Keycloak* bzw. *in Grisma* sagt, wo das Recht geändert wird; mit der Maus darüber siehst du die genaue Herkunft. Hinweise markieren Auffälligkeiten: nie angemeldet, seit über 90 Tagen nicht angemeldet, Konto in Keycloak deaktiviert, Realm-Rolle im Dienstleister-Betrieb.

Oben steht, woher die Daten kommen: **live aus Keycloak** (mit Service-Account) oder **Stand letzte Anmeldung**. Im zweiten Fall fehlen Konten, die sich nie angemeldet haben.

Verbünde ohne Zugriffsbeschränkung sehen alle Personen des Mandanten nach ihrer Rolle; sie stehen gesammelt über der Tabelle.

## Benutzer verwalten

*Personen & Rechte → Benutzer verwalten.* Für Administration und ISB des Mandanten, mit zweitem Faktor. Voraussetzung: Grisma hat einen Zugang zur Keycloak-Verwaltung (Betrieb: `betrieb.keycloakProvisioning`); sonst steht hier, dass Personen in Keycloak angelegt werden.

**Person hinzufügen:** Vorname, Nachname, E-Mail, Benutzername (leer: die E-Mail) und die **Rolle in diesem Mandanten**. Grisma legt das Konto in Keycloak an und zeigt ein **Startkennwort** – einmalig, zum Kopieren. Gib es der Person auf einem anderen Weg als den Benutzernamen. Bei der ersten Anmeldung legt sie ein eigenes Kennwort fest; für Administration, ISB und Beratung richtet sie außerdem den zweiten Faktor (TOTP-App) ein. Kann Keycloak E-Mails verschicken (SMTP im Realm eingerichtet), bietet Grisma stattdessen eine **Einladung per E-Mail** an (Link sieben Tage gültig).

Gibt es schon ein Konto mit diesem Benutzernamen oder dieser E-Mail – etwa eine Beraterin, die mehrere Kunden betreut –, ordnet es **der Betrieb** dem Mandanten zu (er fügt es hier wie eine neue Person hinzu; ein neues Kennwort gibt es dabei nicht). Alle anderen erhalten nur den Hinweis, dass es das Konto schon gibt – ohne Angaben dazu.

**Je Person:**
- **Rolle ändern** – direkt in der Tabelle. Neue Rechte gelten ab der nächsten Anmeldung; Grisma beendet dafür die laufenden Sitzungen der Person.
- **Neues Startkennwort**, **Zweiten Faktor zurücksetzen** (etwa nach Verlust des Telefons), **Konto sperren / freigeben**.
- **Aus diesem Mandanten entfernen** – das Konto bleibt bestehen, ebenso Rechte in anderen Mandanten.

**Regeln:**
- Die Rolle **Administration** vergibt und ändert nur die Administration.
- Das **eigene Konto** änderst du hier nicht (keine Selbstaussperrung, keine Rechteausweitung).
- Kennwort, zweiter Faktor und Sperre betreffen das ganze Konto. Administration und ISB ändern sie nur bei Konten, die **in diesem Mandanten angelegt** wurden und **nur zu ihm gehören**; alles andere – etwa eine Beraterin, die auch für andere arbeitet – ändert der Betrieb.
- Konten des Betriebs und Konten mit Verwaltungsrechten in Keycloak (auch über Gruppen oder zusammengesetzte Rollen) ändert nur der Betrieb, Dienstkonten niemand über Grisma.
- Alle Änderungen verlangen eine Anmeldung mit zweitem Faktor – unabhängig von der Einstellung `GRC_MFA_PFLICHT`.
- Konten aus einem **Identity Provider** (Entra ID, SAML, LDAP) haben dort Kennwort und Faktoren; Grisma bietet für sie nur Rolle, Sperre und Entfernen an.
- Jede Aktion steht als Sicherheitsereignis im Log des Betriebs (`person_hinzugefuegt`, `person_rolle`, `person_entfernt`, `person_kennwort_zurueckgesetzt`, `person_zweiter_faktor_zurueckgesetzt`, `person_gesperrt`, `person_entsperrt`) und im Admin-Ereignisprotokoll von Keycloak.

Im **Eigenbetrieb** ist die Rolle eine Realm-Rolle (die Organisation hat genau einen Mandanten); die Rolle Administration ist dort zugleich der Betrieb der Instanz. Im **Dienstleister-Betrieb** ist sie die Gruppe `/tenants/<Mandant>/<Rolle>`.

## Anmeldung über Identity Provider

*Betrieb → Anmeldung über Identity Provider* (nur der Betrieb). Personen melden sich mit ihrem Firmenkonto an; Keycloak vermittelt und legt das Konto bei der ersten Anmeldung an.

1. **Identity Provider verbinden** und den Typ wählen:
   - **Microsoft Entra ID:** In Entra eine App-Registrierung anlegen (Konten nur in diesem Verzeichnis), die angezeigte **Umleitungs-URI** als Web-Plattform eintragen, die **Abmelde-URI** als weitere Umleitungs-URI (sonst endet die Abmeldung bei Entra mit einer Fehlerseite) und ein Client-Secret erzeugen. In Grisma Verzeichnis-ID (Tenant ID), Anwendungs-ID und Secret eintragen. Für Rollen über Gruppen in Entra unter *Tokenkonfiguration* den Gruppenanspruch hinzufügen (Sicherheitsgruppen, Gruppen-ID).
   - **OpenID Connect** (Okta, Google, ein anderes Keycloak …): Issuer bzw. Discovery-URL, Client-ID und Secret; beim Anbieter Umleitungs-URI und Abmelde-URI (Post-Logout Redirect URI) eintragen. Beim Abmelden aus Grisma endet auch die Sitzung beim Anbieter.
   - **SAML 2.0** (ADFS, Shibboleth …): Metadaten-URL des Anbieters; beim Anbieter Entity ID, Antwort-URL (ACS) bzw. die Metadaten von Keycloak eintragen, die Grisma anzeigt.
   Die Endpunkte liest Keycloak aus dem Discovery-Dokument bzw. den Metadaten (nur https, keine Adressen im Cluster oder auf dem Rechner selbst; Anbieter in privaten Netzen wie ein ADFS im Haus gehen). Ein Konto des Anbieters wird mit einem bestehenden Konto gleicher E-Mail erst verknüpft, wenn sich die Person dort anmeldet – die E-Mail allein reicht nicht. Auf der Anmeldeseite erscheint ein Knopf mit dem Anzeigenamen.
2. **Rollen zuordnen:** je Anbieter „alle Personen dieses Anbieters“ (nur für Rollen ohne zweiten Faktor: Bearbeitung, Auditor, Lesen) oder ein Claim-Wert (Entra: `groups` = Objekt-ID der Gruppe; SAML: das Gruppen-Attribut) → Rolle (im Dienstleister-Betrieb: in einem Mandanten). Die Zuordnung wird **bei jeder Anmeldung neu angewandt**: Wer beim Anbieter aus der Gruppe fällt, verliert die Rolle in Grisma mit der nächsten Anmeldung. Ohne Zuordnung können sich Personen anmelden, haben aber keine Rolle, bis du sie unter *Benutzer verwalten* vergibst.
3. **Zweiter Faktor:** Nach einer Anmeldung über einen Anbieter fragt Keycloak für Administration, ISB und Beratung zusätzlich einen TOTP-Code ab (Ablauf `post-broker-mfa`). Ohne diesen Ablauf weist Grisma Änderungen dieser Rollen ab; der Anbieter trägt dann die Markierung „ohne zweiten Faktor“. Bestehende Realms ergänzt `deploy/keycloak/post-broker-mfa.sh`.

Ein Anbieter lässt sich ausschalten (der Knopf verschwindet) oder trennen. Konten, die über ihn angelegt wurden, bleiben in Keycloak erhalten.

## Access Review durchführen

1. **Neues Access Review** – Titel, Fälligkeit und Intervall bis zum nächsten Review (z. B. 6 Monate). Grisma friert die aktuellen Rechte ein.
2. Jeden Eintrag **bestätigen** oder **entziehen** (mit Begründung). Eigene Rechte prüft eine andere Person (Vier-Augen-Prinzip).
   - *in Grisma*: Der Entzug wirkt sofort; die Person sieht den Verbund bzw. die Gruppe danach nicht mehr.
   - *in Keycloak*: Grisma vermerkt „Entzug angefordert“ und zeigt den `kcadm.sh`-Befehl für die Keycloak-Administration.
   - Ein Zugriff, der über eine Gruppe kommt, wird über die Gruppenmitgliedschaft entzogen.
3. **Abschließen**, sobald alles entschieden ist. Die nächste Fälligkeit ergibt sich aus Abschlussdatum und Intervall.
4. **Export (CSV)** als Nachweis, z. B. für ISO/IEC 27001 (Zugangsrechte) oder den IT-Grundschutz-Baustein ORP.4 (Identitäts- und Berechtigungsmanagement).

Jede Entscheidung steht mit Person, Zeitpunkt und Begründung im Änderungsprotokoll. Ist ein Review überfällig oder wurde noch keines durchgeführt, zeigt das Cockpit einen Hinweis; in der Mandanten-Übersicht und im iCal-Export erscheint die Fälligkeit je Mandant.
