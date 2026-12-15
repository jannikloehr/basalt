import type { MeldungArt } from "../api";
import { locale } from "../i18n";

export const KATEGORIEN: Record<string, string> = {
  schadsoftware: "Schadsoftware",
  angriff: "Angriff (z. B. Einbruch, DDoS, Phishing)",
  datenabfluss: "Datenabfluss",
  ausfall: "Ausfall oder Störung",
  fehlbedienung: "Fehlbedienung oder Fehlkonfiguration",
  physisch: "Physisches Ereignis",
  dienstleister: "Vorfall bei einem Dienstleister",
  sonstiges: "Sonstiges",
};

export const MELDUNG_ARTEN: Record<MeldungArt, string> = {
  fruehe_erstmeldung: "Frühe Erstmeldung (24 h)",
  meldung: "Meldung (72 h)",
  zwischenmeldung: "Zwischenmeldung auf Ersuchen",
  fortschrittsmeldung: "Fortschrittsmeldung",
  abschlussmeldung: "Abschlussmeldung",
  dsgvo: "Meldung nach Art. 33 DSGVO (72 h)",
};

export const zeit = (s: string | null) =>
  s
    ? new Date(s).toLocaleString(locale(), {
        dateStyle: "medium",
        timeStyle: "short",
      })
    : "–";
