# 4 Schutzbedarf

Die Schutzbedarfsfeststellung (BSI 200-2, Kap. 8.2) bewertet je Grundwert – Vertraulichkeit, Integrität, Verfügbarkeit –, welcher Schaden bei einer Verletzung droht.

| Kategorie | Bedeutung |
|---|---|
| normal | Die Schadensauswirkungen sind begrenzt und überschaubar. |
| hoch | Die Schadensauswirkungen können beträchtlich sein. |
| sehr hoch | Die Schadensauswirkungen können ein existenziell bedrohliches, katastrophales Ausmaß erreichen. |

## Vorgehen

1. Lege den Schutzbedarf der **Geschäftsprozesse und Informationen** fest und begründe ihn.
2. Anwendungen, Systeme, Netze und Räume **erben** ihn über die Abhängigkeiten nach dem **Maximumprinzip**.
3. Weicht ein geerbter Wert ab, übersteuerst du ihn begründet:
   - **Kumulationseffekt:** Viele Objekte mit normalem Bedarf ergeben gemeinsam einen höheren.
   - **Verteilungseffekt:** Der Bedarf verteilt sich, das einzelne Objekt braucht weniger.

Jede Zelle zeigt, woher ein Wert stammt („bestimmt durch …“). Der Methodik-Check meldet Festlegungen ohne Begründung und Objekte ohne ermittelbaren Schutzbedarf.
