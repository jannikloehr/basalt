import i18n from "i18next";
import { initReactI18next } from "react-i18next";

// German is the source language: the German text is the key, so a missing
// translation shows German instead of an empty label. English dictionaries
// live in src/locales/en/*.json (one per area, merged here).
const dateien = import.meta.glob<{ default: Record<string, string> }>("./locales/en/*.json", { eager: true });
const en: Record<string, string> = {};
for (const d of Object.values(dateien)) Object.assign(en, d.default);

export const SPRACHEN = [
  { code: "de", label: "Deutsch" },
  { code: "en", label: "English" },
] as const;
export type Sprache = (typeof SPRACHEN)[number]["code"];

const SPEICHER = "basalt-sprache";

function startSprache(): Sprache {
  const s = localStorage.getItem(SPEICHER);
  if (s === "de" || s === "en") return s;
  return navigator.language?.toLowerCase().startsWith("de") ? "de" : "en";
}

void i18n.use(initReactI18next).init({
  resources: { en: { translation: en } },
  lng: startSprache(),
  fallbackLng: false,
  nsSeparator: false,
  keySeparator: false,
  returnEmptyString: false,
  interpolation: { escapeValue: false }, // React escapes
});

document.documentElement.lang = i18n.language;
i18n.on("languageChanged", (l) => {
  document.documentElement.lang = l;
  localStorage.setItem(SPEICHER, l);
});

/** Locale for Intl date and number formatting. */
export function locale(): string {
  return i18n.language === "en" ? "en-GB" : "de-DE";
}

export const t = i18n.t.bind(i18n);
export default i18n;
