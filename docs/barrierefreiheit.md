# Barrierefreiheit

Ziel ist die Konformität mit **WCAG 2.2, Stufe AA** (Grundlage von EN 301 549 und BITV 2.0).

## Umgesetzt

- **Wahrnehmbar:** Text und Bedienelemente mit mindestens 4,5:1 Kontrast (große Schrift 3:1) in hellem und dunklem Modus, auch Status-Badges, Platzhalter und die Statusfarben der Reports. Status wird nie nur über Farbe vermittelt (immer mit Text). Schriftart mit eindeutigen Zeichenformen (Atkinson Hyperlegible).
- **Persönliche Anpassung** (Benutzermenü → Darstellung & Barrierefreiheit): Schriftgröße 100–175 %, alternative Schriften (Lexend, OpenDyslexic, Systemschrift), erhöhter Kontrast, Zeilen- und Zeichenabstand nach WCAG 1.4.12, Links unterstreichen, Bewegungen reduzieren (auch automatisch nach Systemeinstellung).
- **Bedienbar:** Sprunglink „Zum Inhalt springen“, vollständige Tastaturbedienung inkl. Tabellenzeilen (Enter/Leertaste), sichtbarer Fokusrahmen, logische Fokusreihenfolge; Dialoge scrollen intern statt am Fensterrand abzuschneiden und öffnen auf kleinen Bildschirmen im Vollbild.
- **Verständlich:** Oberfläche auf Deutsch und Englisch, `lang`-Attribut folgt der Sprache; Fehlermeldungen nennen Ursache und Abhilfe.
- **Robust:** Landmarken (Kopfzeile, benannte Hauptnavigation, Inhalt), je Seite genau eine Hauptüberschrift und keine Sprünge in der Überschriftenhierarchie, zugängliche Namen für alle Bedienelemente.

## Prüfverfahren

Stand 11.12.2026: automatisierte Prüfung aller Hauptseiten in hellem und dunklem Modus (Kontrast nach WCAG-Formel, zugängliche Namen, Überschriftenhierarchie, doppelte IDs, Alternativtexte) sowie manueller Tastaturtest. Die Vollständigkeit der englischen Übersetzung prüft die CI (`web/scripts/i18n_pruefen.py`).

## Bekannte Einschränkungen

- Die grafischen Ansichten **Abhängigkeiten** und **Netzplan** sind per Maus optimiert. Dieselben Informationen stehen barrierefrei in der Strukturanalyse (Tabellen und Seitenleiste) und im Report „Bereinigter Netzplan“.
- Inhalte aus Katalogen (z. B. BSI-Anforderungstexte, Titel der elementaren Gefährdungen) erscheinen in ihrer Originalsprache.
- Ein Test mit Screenreadern (NVDA, VoiceOver) durch Betroffene steht noch aus.

## Feedback

Barrieren bitte über die Kontaktadresse im Impressum des Betreibers melden.

## Prüfung neuer Seiten (Audits, Kommentare, Zugriff, Cockpit, Netzplan)

Geprüft im Browser: Kontrast, zugängliche Namen, Überschriftenfolge, abgeschnittener Text.
- Behoben:
  - Kopfzeilen der Netze im Netzplan (vorher 2,8:1)
  - Vorher/Nachher-Werte der Historie (vorher 4,4:1)
  - Überschriftensprung im Netzplan
  - Eingabefelder der Risikomatrix ohne Namen
  - Schließen-Knopf von Dialogen und Seitenleisten ohne Namen
- Bewusst nicht beanstandet: deaktivierte Schaltflächen (nach WCAG ausgenommen) und der Bibliothekshinweis „React Flow“.

