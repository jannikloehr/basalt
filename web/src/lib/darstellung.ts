import { useSyncExternalStore } from "react";

// Personal display settings (accessibility), stored in the browser and
// applied as attributes on <html>, so CSS can react before React renders.
export type Darstellung = {
  groesse: number; // font scale in percent
  schrift: "plex" | "atkinson" | "lexend" | "opendyslexic" | "system";
  kontrast: boolean; // stronger contrast, underlined links, thicker focus
  abstand: boolean; // more line, letter and word spacing (WCAG 1.4.12)
  bewegung: boolean; // reduce motion
  links: boolean; // always underline links
};

export const STANDARD: Darstellung = {
  groesse: 100,
  schrift: "plex",
  kontrast: false,
  abstand: false,
  bewegung: false,
  links: false,
};
export const GROESSEN = [100, 112, 125, 150, 175];
export const SCHRIFTEN: {
  value: Darstellung["schrift"];
  label: string;
  hinweis: string;
}[] = [
  {
    value: "plex",
    label: "IBM Plex Sans",
    hinweis: "Standard",
  },
  {
    value: "atkinson",
    label: "Atkinson Hyperlegible",
    hinweis: "besonders gut unterscheidbare Zeichen",
  },
  { value: "lexend", label: "Lexend", hinweis: "breiter, für flüssiges Lesen" },
  {
    value: "opendyslexic",
    label: "OpenDyslexic",
    hinweis: "für Menschen mit Legasthenie",
  },
  {
    value: "system",
    label: "Systemschrift",
    hinweis: "Schrift des Betriebssystems",
  },
];

const SPEICHER = "basalt-darstellung";
let aktuell: Darstellung = laden();
const hoerer = new Set<() => void>();

// Stored values are checked against the allowed ones (localStorage can be
// edited by anything running in this origin).
function laden(): Darstellung {
  try {
    const x = JSON.parse(localStorage.getItem(SPEICHER) ?? "{}") as Record<
      string,
      unknown
    >;
    const bool = (v: unknown, d: boolean) => (typeof v === "boolean" ? v : d);
    return {
      groesse: GROESSEN.includes(x.groesse as number)
        ? (x.groesse as number)
        : STANDARD.groesse,
      schrift: SCHRIFTEN.some((s) => s.value === x.schrift)
        ? (x.schrift as Darstellung["schrift"])
        : STANDARD.schrift,
      kontrast: bool(x.kontrast, STANDARD.kontrast),
      abstand: bool(x.abstand, STANDARD.abstand),
      bewegung: bool(x.bewegung, STANDARD.bewegung),
      links: bool(x.links, STANDARD.links),
    };
  } catch {
    return STANDARD;
  }
}

/** Applies the settings to <html>; called at start-up and on every change. */
export function anwenden(d: Darstellung = aktuell) {
  const h = document.documentElement;
  h.style.fontSize = `${(16 * d.groesse) / 100}px`;
  h.dataset.schrift = d.schrift;
  h.dataset.kontrast = d.kontrast ? "hoch" : "normal";
  h.dataset.abstand = d.abstand ? "weit" : "normal";
  h.dataset.bewegung = d.bewegung ? "reduziert" : "normal";
  h.dataset.links = d.links || d.kontrast ? "unterstrichen" : "normal";
  // OpenDyslexic and Lexend are loaded only when chosen.
  if (d.schrift === "opendyslexic")
    void import("@fontsource/opendyslexic/400.css").then(
      () => import("@fontsource/opendyslexic/700.css"),
    );
  if (d.schrift === "lexend") void import("@fontsource-variable/lexend");
}

export function setzeDarstellung(teil: Partial<Darstellung>) {
  aktuell = { ...aktuell, ...teil };
  localStorage.setItem(SPEICHER, JSON.stringify(aktuell));
  anwenden(aktuell);
  hoerer.forEach((f) => f());
}

export function useDarstellung(): Darstellung {
  return useSyncExternalStore(
    (f) => {
      hoerer.add(f);
      return () => hoerer.delete(f);
    },
    () => aktuell,
  );
}
