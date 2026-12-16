// Thin typed client for the grc-tool REST API (see api/openapi.yaml).

import i18next from "i18next";

const MANDANT_KEY = "basalt.mandant";

/** Active tenant of people in several tenants (consultants), per browser. */
export function aktiverMandant(): string | null {
  return localStorage.getItem(MANDANT_KEY);
}

/** Switches the tenant and reloads, so no data of the previous one stays
 * in caches or open pages. */
/** Switches the tenant and reloads, optionally at a page of the app
 * (relative path only). */
export function wechsleMandant(id: string, ziel = "/") {
  localStorage.setItem(MANDANT_KEY, id);
  window.location.assign(
    ziel.startsWith("/") && !ziel.startsWith("//") ? ziel : "/",
  );
}

export function authHeaders(token: string | undefined): Record<string, string> {
  const h: Record<string, string> = { Authorization: `Bearer ${token ?? ""}` };
  const m = aktiverMandant();
  if (m) h["X-Mandant"] = m;
  // Reports and other downloads follow the UI language, not the browser's.
  if (i18next.language) h["Accept-Language"] = i18next.language;
  return h;
}

export const REGELWERKE = [
  "grundschutz",
  "iso27001",
  "tisax",
  "nis2",
  "dora",
  "bcm",
  "sonstige",
] as const;
export type Regelwerk = (typeof REGELWERKE)[number];

export type Vorgehensweise = "basis" | "standard" | "kern" | "keine";

export interface Verbund {
  id: string;
  name: string;
  beschreibung: string;
  vorgehensweise: Vorgehensweise;
  version: number;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
  brandingId?: string | null;
  zugriffBeschraenkt?: boolean;
  /** Access of the signed-in person (single Verbund only). */
  meinZugriff?: "alle" | "bearbeiten" | "lesen" | "offen";
  /** Frameworks the person may see (single Verbund only); absent = all. */
  meineRegelwerke?: Regelwerk[];
  /** Marked as template (single Verbund only). */
  vorlage?: VorlageMeta;
  /** Template it was built from (single Verbund only). */
  herkunft?: Herkunft;
}

export interface VorlageMeta {
  titel: string;
  herausgeber?: string;
  version?: string;
  quelle?: string;
  hinweis?: string;
  /** Industry, e.g. Handwerk, Logistik. */
  branche?: string;
}

export interface Herkunft {
  art: "mitgeliefert" | "mandant" | "anderer_mandant";
  titel: string;
  herausgeber?: string;
  version?: string;
  quelle?: string;
}

export interface VerbundZugriff {
  beschraenkt: boolean;
  personen: {
    username: string;
    name: string;
    zugriff: "lesen" | "bearbeiten";
    regelwerke: Regelwerk[];
    gueltigBis: string | null;
    abgelaufen: boolean;
  }[];
  gruppen: {
    gruppeId: string;
    name: string;
    zugriff: "lesen" | "bearbeiten";
    regelwerke: Regelwerk[];
    gueltigBis: string | null;
    abgelaufen: boolean;
  }[];
  meinZugriff: string;
  meineRegelwerke: Regelwerk[] | null;
}

export interface Gruppe {
  id: string;
  name: string;
  beschreibung: string;
  idpGruppe: string;
  mitglieder: number;
  version: number;
}

export interface GruppenMitglied {
  username: string;
  name: string;
  quelle: "manuell" | "idp";
}

export interface MandantInfo {
  id: string;
  organisation: string;
  rollen: string[];
  verbuende: number;
  aufgaben: number;
  ueberfaellig: number;
  aktiv: boolean;
}

export interface PortfolioTermin {
  mandant: string;
  mandantName: string;
  typ: "audit" | "massnahme" | "access_review" | "meldung" | "tisax";
  id: string;
  verbundId: string;
  verbund: string;
  titel: string;
  detail: string;
  datum: string;
  ende: string;
  status: string;
  ueberfaellig: boolean;
}

export interface PortfolioMandant {
  id: string;
  name: string;
  rollen: string[];
  aktiv: boolean;
  lesbar: boolean;
  fehler: boolean;
  verbuende: number;
  umsetzung: CheckStatistik;
  risikenOffen: number;
  ueberfaellig: number;
  freigaben: number;
  aufgaben: number;
  naechstesAudit: PortfolioTermin | null;
  /** Next access review (roles that see reviews). */
  accessReview?: PortfolioTermin;
}

export interface Portfolio {
  mandanten: PortfolioMandant[];
  termine: PortfolioTermin[];
  /** More measure deadlines than listed (audits are complete). */
  abgeschnitten: boolean;
}

export interface VerbundInput {
  name: string;
  beschreibung: string;
  vorgehensweise: Vorgehensweise | "";
  version?: number;
  katalogIds?: string[]; // create only: frameworks assigned right away
  zugriffBeschraenkt?: boolean; // create only: only the creator gets access
}

export type Kategorie =
  | "prozesse"
  | "anwendungen"
  | "systeme"
  | "netze"
  | "infrastruktur"
  | "organisation";

export interface Objekttyp {
  key: string;
  label: string;
  plural: string;
  kategorie: Kategorie;
  prefix: string;
  icon: string;
  schutzbedarf: boolean;
}

export interface Beziehungstyp {
  key: string;
  label: string;
  invers: string;
  quelle: string[];
  ziel: string[];
  vererbung: boolean;
  kommunikation: boolean;
}

export interface Registry {
  objekttypen: Objekttyp[];
  beziehungstypen: Beziehungstyp[];
}

export interface Zielobjekt {
  id: string;
  verbundId: string;
  typ: string;
  kuerzel: string;
  name: string;
  beschreibung: string;
  anzahl: number;
  verantwortlich: string;
  attribute: Record<string, unknown>;
  externalId: string | null;
  version: number;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
}

export interface ZielobjektInput {
  typ?: string;
  kuerzel: string;
  name: string;
  beschreibung: string;
  anzahl: number;
  verantwortlich: string;
  attribute?: Record<string, unknown>;
  version?: number;
}

export interface Beziehung {
  id: string;
  verbundId: string;
  quelleId: string;
  zielId: string;
  typ: string;
  beschreibung: string;
  attribute: Record<string, unknown>;
  version: number;
  createdBy: string;
  createdAt: string;
}

export type Grundwert = "vertraulichkeit" | "integritaet" | "verfuegbarkeit";
export type SbMethode = "maximum" | "manuell" | "kumulation" | "verteilung";

export interface SchutzbedarfWert {
  methode: SbMethode;
  wert: number | null;
  begruendung: string;
  version: number;
  effektiv: number | null;
  vererbt: number | null;
  quellen: string[];
  abhaengige: number;
  hinweise: string[];
}

export interface SchutzbedarfObjekt {
  zielobjektId: string;
  werte: Record<Grundwert, SchutzbedarfWert>;
  gesamt: number | null;
}

export interface SchutzbedarfInput {
  grundwert: Grundwert;
  methode: SbMethode;
  wert: number | null;
  begruendung: string;
  version: number;
}

export interface Katalog {
  id: string;
  kuerzel: string;
  titel: string;
  version: string;
  typ: string;
  quelle: string;
  lizenz: string;
  aktuell: boolean;
  system: boolean;
  anzahlAnforderungen: number;
  importiertAm: string;
  zuKatalogId?: string;
}

export interface KatalogGruppe {
  id: string;
  parentId: string | null;
  kennung: string;
  titel: string;
  anzahl: number;
}

export interface KatalogDetail extends Katalog {
  gruppen: KatalogGruppe[];
  zielobjektKategorien: string[];
}

export interface AnforderungKurz {
  id: string;
  gruppeId: string | null;
  parentId: string | null;
  kennung: string;
  titel: string;
  modalverb: string;
  sicherheitsniveau: string;
  aufwand: number | null;
  relevanz: Partial<
    Record<
      "vertraulichkeit" | "integritaet" | "verfuegbarkeit" | "authentizitaet",
      number
    >
  >;
  zielobjektKategorien: string[];
  tags: string[];
}

export interface KatalogMapping {
  quelleKatalog: string;
  quelleKennung: string;
  zielKatalog: string;
  zielKennung: string;
  beziehung: string;
}

export interface Anforderung extends AnforderungKurz {
  katalogId: string;
  katalogKuerzel: string;
  text: string;
  erlaeuterung: string;
  gefaehrdungen: string[];
  dokumentation: string;
  props: Record<string, string>;
  mappings: KatalogMapping[];
}

export interface AnforderungFilter {
  gruppe?: string;
  q?: string;
  modalverb?: string;
  niveau?: string;
  zielobjekt?: string;
}

export type UmsetzungsStatus =
  "offen" | "ja" | "teilweise" | "nein" | "entbehrlich";

export interface CheckEintrag {
  anforderungId: string;
  grund: "kategorie" | "verbund" | "fallback" | "manuell";
  kategorie?: string;
  ausnahmeId?: string;
  status: UmsetzungsStatus;
}

export interface CheckStatistik {
  gesamt: number;
  offen: number;
  ja: number;
  teilweise: number;
  nein: number;
  entbehrlich: number;
}

export interface CheckZiel {
  zielobjektId: string | null;
  kategorien: string[];
  eintraege: CheckEintrag[];
  ausgeschlossen: {
    ausnahmeId: string;
    anforderungId: string;
    begruendung: string;
    /** Excluded by the decision on this Baustein (taken back there). */
    baustein?: string;
  }[];
  /** Bausteine decided as not relevant for this target (BSI 200-2 8.3). */
  bausteinAusschluesse: {
    baustein: string;
    begruendung: string;
    von: string;
    am: string;
  }[];
  statistik: CheckStatistik;
}

export interface CheckAnforderung {
  katalogId: string;
  kennung: string;
  titel: string;
  modalverb: string;
  sicherheitsniveau: string;
  bereich: string;
  bereichTitel: string;
}

export interface Umsetzung {
  status: UmsetzungsStatus;
  beschreibung: string;
  verantwortlich: string;
  termin: string | null;
  begruendung: string;
  geprueftAm: string | null;
  version: number;
  updatedAt?: string;
  zugewiesenAn?: string;
  /** Set by a catalogue update: the requirement text changed. */
  updateHinweis?: string;
}

export interface Benutzer {
  username: string;
  name: string;
  bearbeiten: boolean;
  zuletztAktiv: string;
  alleVerbuende: boolean;
}

export interface Aufgabe {
  verbundId: string;
  verbund: string;
  zielobjektId: string | null;
  zielobjekt: string;
  anforderungId: string;
  kennung: string;
  titel: string;
  modalverb: string;
  /** For "feststellung": the follow-up state (VerfolgungsStatus). */
  status: UmsetzungsStatus | VerfolgungsStatus;
  termin: string | null;
  ueberfaellig: boolean;
  /** "umsetzung": assigned requirement; "feststellung": audit finding. */
  typ: "umsetzung" | "feststellung";
  auditId?: string;
  auditTitel?: string;
  pruefpunktId?: string;
  ergebnis?: AuditErgebnis;
}

export interface Modellierung {
  kataloge: Katalog[];
  ziele: CheckZiel[];
  anforderungen: Record<string, CheckAnforderung>;
  umsetzung: Record<string, Umsetzung>;
  ohneObjekt: string[];
  nichtModelliert: string[];
  statistik: CheckStatistik;
  zusatzKategorien: Record<string, string[]>;
  defaultKategorien: Record<string, string[]>;
  /** Kompendium Bausteine by id ("CON.1" → "Kryptokonzept"). */
  bausteinTitel?: Record<string, string>;
}

export interface UmsetzungInput extends Omit<Umsetzung, "updatedAt"> {
  zielobjektId: string | null;
  anforderungId: string;
}

export interface ReportTyp {
  key: string;
  kennung: string;
  titel: string;
  beschreibung: string;
  formate: string[];
}

export interface Branding {
  id?: string;
  name?: string;
  standard?: boolean;
  version?: number;
  organisation: string;
  primaerfarbe: string;
  fusszeile: string;
  einstufung: string;
  logo: string | null;
}

export interface ImportVerbund {
  id?: string;
  name: string;
  objekte: Record<string, number>;
  beziehungen: number;
  beziehungenVerworfen: number;
  schutzbedarfe: number;
  bausteine: number;
  anforderungen: number;
  anforderungenZugeordnet: number;
  eigenerKatalog?: string;
  eigeneBausteine: number;
  eigeneAnforderungen: number;
  hinzugefuegt: number;
  genutzteKataloge: string[];
  risiken: number;
  gefaehrdungen: number;
  status: Record<string, number>;
}

export interface ImportErgebnis {
  probelauf: boolean;
  katalog: Katalog | null;
  verbuende: ImportVerbund[];
  warnungen: string[];
}

export interface KatalogImportErgebnis {
  probelauf: boolean;
  katalog: Katalog;
  format: string;
  modellierung: "baustein" | "zielobjekte";
  bausteine: number;
  anforderungen: number;
  mitGefaehrdung: number;
  eigeneGefaehrdungen: number;
  gefaehrdungen: string[];
  warnungen: string[];
}

export interface RisikoMatrix {
  haeufigkeiten: string[];
  auswirkungen: string[];
  kategorien: string[];
  zellen: number[][];
  akzeptanzBis: number;
  version: number;
  standard: boolean;
}

export type Behandlung =
  "offen" | "vermeidung" | "reduktion" | "transfer" | "akzeptanz";

export interface Risiko {
  id: string;
  zielobjektId: string | null;
  gefaehrdung: string;
  titel: string;
  beschreibung: string;
  grundwerte: string[];
  haeufigkeit: number | null;
  auswirkung: number | null;
  kategorie: number;
  behandlung: Behandlung;
  massnahmen: string;
  anforderungIds: string[];
  haeufigkeitRest: number | null;
  auswirkungRest: number | null;
  kategorieRest: number;
  begruendung: string;
  verantwortlich: string;
  termin: string | null;
  version: number;
  updatedAt: string;
  updatedBy: string;
  freigabe: "" | "erteilt" | "abgelehnt";
  freigabeVon: string;
  freigabeAm: string | null;
  freigabeKommentar: string;
}

export type RisikoInput = Omit<
  Risiko,
  | "id"
  | "kategorie"
  | "kategorieRest"
  | "updatedAt"
  | "updatedBy"
  | "freigabe"
  | "freigabeVon"
  | "freigabeAm"
  | "freigabeKommentar"
>;

export interface RisikoGefaehrdung {
  kennung: string;
  titel: string;
  massnahmen: {
    anforderungId: string;
    status: UmsetzungsStatus;
    abgeleitet: boolean;
  }[];
  risiko: Risiko | null;
}

export interface RisikoObjekt {
  zielobjektId: string | null;
  erforderlich: boolean;
  gruende: string[];
  manuell: boolean | null;
  manuellGrund: string;
  gefaehrdungen: RisikoGefaehrdung[];
  anzahlGefaehrdungen: number;
  bewertet: number;
  offeneRisiken: number;
  hoechsteKategorie: number;
}

export interface Risikoanalyse {
  matrix: RisikoMatrix;
  objekte: RisikoObjekt[];
  anforderungen: Record<string, CheckAnforderung>;
  gefaehrdungen: Record<string, string>;
  statistik: Record<string, number>;
  /** Object whose threats are included when trimmed. */
  ziel?: string;
}

export type Ampel = "gruen" | "gelb" | "rot" | "info";

export interface Pruefung {
  key: string;
  titel: string;
  beschreibung: string;
  ampel: Ampel;
  anzahl: number;
  fundstellen: {
    zielobjektId?: string;
    anforderungId?: string;
    text: string;
  }[];
}

export interface Methodik {
  ampel: Ampel;
  geprueft: string;
  schritte: {
    key: string;
    titel: string;
    standard: string;
    ampel: Ampel;
    pruefungen: Pruefung[];
  }[];
}

export interface ArchivImportErgebnis {
  probelauf: boolean;
  verbundId?: string;
  name: string;
  zaehler: Record<string, number>;
  kataloge: string[];
  warnungen: string[];
  uebersprungen: number;
  vorlage?: boolean;
}

export interface VorlagenQuelle {
  mandant: string;
  mandantName: string;
  verbuende: {
    id: string;
    name: string;
    vorgehensweise: string;
    vorlage?: VorlageMeta;
  }[];
}

export interface VorlagenAntwort {
  mitgeliefert: {
    schluessel: string;
    vorlage: VorlageMeta;
    vorgehensweise: string;
    objekte: number;
  }[];
  mandanten: VorlagenQuelle[];
}

export interface VorlageInput {
  mitgeliefert?: string;
  quelleMandant?: string;
  quelleVerbundId?: string;
  name: string;
  schutzbedarf: boolean;
  details: boolean;
  probelauf: boolean;
}

export interface StandQuelle {
  kuerzel: string;
  bewertet: number;
  vorschlaege: number;
}

export interface StandUebernahme {
  quelle: string;
  probelauf: boolean;
  je: Record<string, number>;
  ohneGrundlage: number;
  beispiele: string[];
}

export interface PersonRecht {
  art: "rolle" | "gruppe" | "verbund";
  gegenstand: string;
  detail: string;
  herkunft: string;
  verwaltung: "keycloak" | "basalt";
  schluessel: string;
}

export interface Person {
  username: string;
  name: string;
  zuletztAktiv?: string;
  nieAngemeldet: boolean;
  kontoAktiv?: boolean;
  rechte: PersonRecht[];
  hinweise: string[];
}

// --- Benutzerverwaltung (Keycloak) and identity providers ---

export interface VerwaltetePerson {
  username: string;
  name: string;
  email?: string;
  rollen: string[];
  aktiv: boolean;
  foederiert: string[];
  zweiterFaktor: boolean;
  wartetAuf: string[];
  nurHier: boolean;
  betreiber: boolean;
  ich: boolean;
  /** Created here (account-wide actions allowed when only in this tenant). */
  eigen: boolean;
  privilegiert: boolean;
  dienstkonto: boolean;
}

export interface BenutzerverwaltungStatus {
  verfuegbar: boolean;
  /** I operate the instance (realm role grc-admin). */
  ichBetreiber: boolean;
  mail: boolean;
  betrieb: string;
  rollen: string[];
  personen: VerwaltetePerson[];
  hinweis?: string;
}

export interface NeuePersonInput {
  username: string;
  email: string;
  vorname: string;
  nachname: string;
  rolle: string;
  einladen: boolean;
}

export interface NeuePersonErgebnis {
  person: VerwaltetePerson;
  neu: boolean;
  startkennwort?: string;
  eingeladen: boolean;
}

export interface IdPZuordnung {
  id: string;
  name: string;
  merkmal?: string;
  wert?: string;
  gruppe?: string;
  rolle?: string;
}

export interface IdentityProvider {
  alias: string;
  anzeige: string;
  typ: "oidc" | "saml" | string;
  aktiv: boolean;
  aussteller?: string;
  mfaFlow: boolean;
  zuordnungen: IdPZuordnung[];
}

export interface IdPStatus {
  verfuegbar: boolean;
  hinweis?: string;
  betrieb: string;
  liste: IdentityProvider[];
  prefix: string;
}

export interface NeuerIdPInput {
  typ: "entra" | "oidc" | "saml";
  alias: string;
  anzeige: string;
  entraTenant?: string;
  discovery?: string;
  metadaten?: string;
  clientId?: string;
  clientSecret?: string;
}

export interface PersonenAntwort {
  quelle: "keycloak" | "anmeldung";
  stand: string;
  betrieb: string;
  personen: Person[];
  offeneVerbuende: string[];
  hinweise: string[];
}

export interface AccessReview {
  id: string;
  titel: string;
  quelle: string;
  status: "offen" | "abgeschlossen";
  faelligAm?: string;
  intervallMonate: number;
  erstelltVon: string;
  erstelltAm: string;
  abgeschlossenVon?: string;
  abgeschlossenAm?: string;
  anzahl: number;
  entschieden: number;
  entzogen: number;
}

export interface AccessReviewEintrag {
  id: string;
  username: string;
  name: string;
  art: string;
  gegenstand: string;
  detail: string;
  herkunft: string;
  verwaltung: "keycloak" | "basalt";
  entscheidung?: "bestaetigt" | "entziehen";
  kommentar: string;
  entzug?: "erledigt" | "angefordert";
  entschiedenVon?: string;
  entschiedenAm?: string;
  befehl?: string;
}

export interface AccessReviewDetail extends AccessReview {
  eintraege: AccessReviewEintrag[];
}

export interface MailEinstellungen {
  zuweisung: boolean;
  erwaehnung: boolean;
  erinnerung: "aus" | "taeglich" | "woechentlich";
}

export interface MailStatus {
  aktiv: boolean;
  adresse: string;
  einstellungen: MailEinstellungen;
}

export interface NetzKnoten {
  id: string;
  typ: string;
  kuerzel: string;
  name: string;
  anzahl: number;
  netze: string[];
  raum?: string;
  schutzbedarf: number | null;
}

export interface NetzSegment {
  id: string;
  kuerzel: string;
  name: string;
  zone: string;
  anzahl: number;
  schutzbedarf: number | null;
}

export interface NetzVerbindung {
  id: string;
  quelle: string;
  ziel: string;
  typ: "kommuniziert_mit" | "angebunden_an";
  protokoll: string;
  verschluesselt: boolean | null;
  extern: boolean;
  beschreibung: string;
  version: number;
}

export interface NetzPosition {
  x: number;
  y: number;
  w?: number;
  h?: number;
}

export interface Netzplan {
  /** Set when the plan shows only what one object depends on. */
  ausschnitt?: { id: string; name: string; typ: string };
  netze: NetzSegment[];
  knoten: NetzKnoten[];
  verbindungen: NetzVerbindung[];
  positionen: Record<string, NetzPosition>;
  gespeichert: boolean;
  layoutVersion: number;
  pruefung: Record<string, string[]>;
}

export interface SoaEintrag {
  control: string;
  thema: string;
  titel: string;
  anwendbar: boolean;
  gruende: string[];
  begruendung: string;
  status: string | null;
  statusAbgeleitet: string;
  statusEffektiv: string;
  bemerkung: string;
  zuordnungen: number;
  anforderungen: {
    kennung: string;
    titel: string;
    ziel: string;
    status: UmsetzungsStatus;
  }[];
  version: number;
}

export interface Soa {
  eintraege: SoaEintrag[];
  statistik: Record<string, number>;
  titel: boolean;
}

export interface Gefaehrdung {
  kennung: string;
  titel: string;
  text?: string;
  elementar: boolean;
  /** elementar, ki (AI threats, listed next to the elementary ones), eigen */
  art: "elementar" | "ki" | "eigen";
  anforderungen: number;
  risiken: number;
  quelle?: string;
}

export interface Bia {
  zielobjektId: string;
  schaden: Record<string, number[]>;
  mtaManuell: number | null;
  mtaAbgeleitet: number | null;
  mta: number | null;
  rto: number | null;
  rpo: number | null;
  notbetrieb: string;
  begruendung: string;
  zeitkritisch: boolean;
  version: number;
}

export interface BcmRessource {
  zielobjektId: string;
  rtoBenoetigt: number | null;
  quellen: string[];
  waz: number | null;
  rpoIst: number | null;
  rpoBenoetigt: number | null;
  bemerkung: string;
  luecke: boolean;
  version: number;
}

export interface Bcm {
  zeitfenster: { stunden: number; label: string }[];
  kategorien: { key: string; label: string }[];
  stufen: string[];
  prozesse: Bia[];
  ressourcen: BcmRessource[];
  statistik: Record<string, number>;
}

export interface Nis2Angaben {
  sektor: string;
  beschaeftigte: number;
  umsatzMio: number;
  bilanzMio: number;
  sonderfaelle: string[];
}

export interface Nis2 {
  angaben: Nis2Angaben;
  ergebnis: {
    kategorie: "besonders_wichtig" | "wichtig" | "nicht_betroffen";
    groesse: string;
    anhang: number;
    gruende: string[];
  } | null;
  notiz: string;
  version: number;
  aktualisiert: string | null;
  von: string;
  sektoren: { key: string; label: string; anhang: number }[];
  sonderfaelle: string[];
}

export interface TisaxKontrolle {
  anforderungId: string;
  kennung: string;
  titel: string;
  kapitel: string;
  reifegrad: number | null;
  bemerkung: string;
  iso: string[];
  vorschlag: number | null;
  vorschlagBasis: string;
  grundlage: number;
  version: number;
}

export interface VorlageAktualisierung {
  verfuegbar: boolean;
  titel?: string;
  versionHier?: string;
  versionNeu?: string;
  entscheidungen?: number;
  vorschau?: StrukturImportErgebnis;
}

export interface StrukturImportErgebnis {
  probelauf: boolean;
  neu: number;
  aktualisiert: number;
  unveraendert: number;
  beziehungen: number;
  uebersprungen: number;
  nichtInDatei: string[];
  warnungen: string[];
}

export interface TisaxLabel {
  scopeId: string;
  assessmentLevel: "AL2" | "AL3";
  ziele: string[];
  assessmentAm: string | null;
  gueltigBis: string | null;
  bemerkung: string;
  version: number;
  status: "gueltig" | "laeuft_ab" | "abgelaufen" | "ohne_datum";
}

export interface Tisax {
  katalog: Katalog | null;
  ziel: number;
  reifegrade: string[];
  kontrollen: TisaxKontrolle[];
  statistik: Record<string, number>;
  label: TisaxLabel | null;
  /** Assessment objectives by key. */
  zielNamen: Record<string, string>;
}

export interface Uebersicht {
  typen: { typ: string; objekte: number; gesamt: number }[];
  beziehungen: number;
}

export interface Me {
  username: string;
  name: string;
  email: string;
  tenantId: string;
  roles: string[];
  mandanten: { id: string; roles: string[] }[];
  /** Deployment model; "" while the initial setup is pending. */
  betrieb: "" | Betriebsmodus;
  /** Operator of the instance (realm role grc-admin). */
  betreiber: boolean;
}

export type Betriebsmodus = "eigenbetrieb" | "dienstleister";

export interface Einrichtung {
  betrieb: "" | Betriebsmodus;
  organisation: string;
  mandant?: string;
  version?: number;
  betreiber: boolean;
  codeErforderlich: boolean;
  /** Groups of new tenants are created in Keycloak automatically. */
  keycloakAutomatisch: boolean;
}

export interface KeycloakErgebnis {
  angelegt: string[];
  vorhanden: string[];
  fehler?: string;
}

export interface EinrichtungInput {
  code: string;
  betrieb: Betriebsmodus;
  organisation: string;
  mandant: { id: string; name: string } | null;
}

/** Tenant in the register of the instance (operator). */
export interface RegisterMandant {
  id: string;
  name: string;
  aktiv: boolean;
  version: number;
  angelegtVon: string;
  angelegtAm: string;
  /** Group of the identity provider for its members. */
  gruppe: string;
  /** Result of the automatic group creation (on create only). */
  keycloak?: KeycloakErgebnis;
}

export type ChangeAction = "create" | "update" | "delete" | "restore";

export interface FieldChange {
  field: string;
  before: unknown;
  after: unknown;
}

export interface ChangeEvent {
  id: number;
  entityType: string;
  entityId: string;
  entityVersion: number | null;
  action: ChangeAction;
  actor: { sub: string; name: string };
  at: string;
  reason: string;
  changes: FieldChange[];
  snapshot?: Record<string, unknown>;
  restorable: boolean;
  bezeichnung?: string;
}

export interface CockpitAnteil {
  key: string;
  titel: string;
  check: CheckStatistik;
}

export interface Cockpit {
  freigaben: {
    risikoId: string;
    verbundId: string;
    verbund: string;
    gefaehrdung: string;
    titel: string;
    beantragtVon: string;
    seit: string;
    darfFreigeben: boolean;
  }[];
  verbuende: {
    id: string;
    name: string;
    vorgehensweise: Vorgehensweise;
    zielobjekte: number;
    check: CheckStatistik;
    risikenOffen: number;
    ueberfaellig: number;
  }[];
  kataloge: CockpitAnteil[];
  bereiche: CockpitAnteil[];
  faellig: {
    verbundId: string;
    verbund: string;
    zielobjekt: string;
    kennung: string;
    titel: string;
    status: string;
    termin: string;
    verantwortlich: string;
    ueberfaellig: boolean;
  }[];
  gesamt: CheckStatistik;
  risikenOffen: number;
  ueberfaellig: number;
  abgeschnitten: boolean;
}

export interface Nachweis {
  id: string;
  zielobjektId: string | null;
  anforderungId: string;
  dateiname: string;
  mime: string;
  groesse: number;
  sha256: string;
  beschreibung: string;
  createdBy: string;
  createdAt: string;
}

export interface AuditFilter {
  action?: string;
  actor?: string;
  entityType?: string;
  beforeId?: number;
  limit?: number;
}

export type ZeitstempelStatus =
  "bestaetigt" | "abweichung" | "fehlt" | "archiviert" | "token_ungueltig";

/** RFC 3161 time stamp of an audit chain head. */
export interface AuditZeitstempel {
  id: number;
  letzteId: number;
  hash: string;
  anzahl: number;
  zeit: string;
  tsa: string;
  status: ZeitstempelStatus;
  /** "geprueft": TSA certificate checked against the configured roots. */
  kette?: "geprueft" | "ungeprueft";
}

export interface AuditZeitstempelListe {
  aktiv: boolean;
  tsa?: string;
  eintraege: AuditZeitstempel[];
}

/** Key figures stored with a Stand (snapshot). */
export interface StandKennzahlen {
  zielobjekte: number;
  beziehungen: number;
  check: {
    gesamt: number;
    offen: number;
    ja: number;
    teilweise: number;
    nein: number;
    entbehrlich: number;
  };
  umsetzungsgrad: number;
  mussNichtUmgesetzt: number;
  sehrHoherSchutzbedarf: number;
  risiken: number;
  risikenJeBehandlung: Record<string, number>;
  offeneFeststellungen: number;
}

/** A frozen state of a Verbund (e.g. before a certification audit). */
export interface Stand {
  id: string;
  titel: string;
  anlass: string;
  auditId: string | null;
  inhaltSha256: string;
  inhaltGroesse: number;
  ketteLetzteId: number | null;
  kennzahlen: StandKennzahlen;
  erstelltVon: string;
  erstelltAm: string;
}

export interface StandAenderung {
  objekt: string;
  was: string;
  vorher: string;
  nachher: string;
}

export interface StandVergleich {
  von: {
    id: string | null;
    titel: string;
    zeitpunkt: string;
    kennzahlen: StandKennzahlen;
  };
  bis: {
    id: string | null;
    titel: string;
    zeitpunkt: string;
    kennzahlen: StandKennzahlen;
  };
  objekteNeu: string[];
  objekteEntfernt: string[];
  objekteGeaendert: StandAenderung[];
  schutzbedarf: StandAenderung[];
  umsetzung: StandAenderung[];
  risikenNeu: string[];
  risikenEntfernt: string[];
  risikenGeaendert: StandAenderung[];
  anzahl: Record<string, number>;
}

export type VorfallStatus = "offen" | "in_bearbeitung" | "abgeschlossen";
export type MeldungArt =
  | "fruehe_erstmeldung"
  | "meldung"
  | "zwischenmeldung"
  | "fortschrittsmeldung"
  | "abschlussmeldung"
  | "dsgvo";

/** A reporting period of an incident (§ 32 BSIG, Art. 33 GDPR). */
export interface VorfallFrist {
  art: MeldungArt;
  faellig: string | null;
  erfuellt: string | null;
  status: "offen" | "ueberfaellig" | "erledigt" | "spaeter";
  hinweis?: string;
}

export interface VorfallMeldung {
  id: string;
  art: MeldungArt;
  uebermitteltAm: string;
  uebermitteltVon: string;
  empfaenger: string;
  aktenzeichen: string;
  inhalt: string;
}

export interface VorfallBezug {
  id: string;
  verbundId: string;
  verbund: string;
  zielobjektId: string | null;
  zielobjekt: string;
}

export interface Vorfall {
  id: string;
  titel: string;
  beschreibung: string;
  kategorie: string;
  grundwerte: string[];
  entdecktAm: string;
  erheblich: boolean | null;
  erheblichBegruendung: string;
  erheblichVon: string;
  kenntnisAm: string | null;
  rechtswidrigVerdacht: boolean;
  grenzueberschreitend: boolean;
  personenbezogen: boolean;
  schweregrad: "" | "gering" | "mittel" | "hoch" | "kritisch";
  auswirkungen: string;
  indikatoren: string;
  ursache: string;
  massnahmen: string;
  lessonsLearned: string;
  status: VorfallStatus;
  abgeschlossenAm: string | null;
  zustaendig: string;
  version: number;
  createdBy: string;
  createdAt: string;
  nis2: boolean;
  fristen: VorfallFrist[];
  meldungen?: VorfallMeldung[];
  bezuege?: VorfallBezug[];
}

export type VorfallInput = Pick<
  Vorfall,
  | "titel"
  | "beschreibung"
  | "kategorie"
  | "grundwerte"
  | "entdecktAm"
  | "rechtswidrigVerdacht"
  | "grenzueberschreitend"
  | "personenbezogen"
  | "schweregrad"
  | "auswirkungen"
  | "indikatoren"
  | "ursache"
  | "massnahmen"
  | "lessonsLearned"
  | "status"
  | "zustaendig"
  | "version"
>;

export interface OffeneFrist {
  vorfallId: string;
  titel: string;
  art: MeldungArt;
  faellig: string;
  status: "offen" | "ueberfaellig";
}

export interface ChainVerification {
  events: number;
  valid: boolean;
  firstBrokenId?: number;
}

export type AuditArt =
  | "intern"
  | "zertifizierung"
  | "ueberwachung"
  | "rezertifizierung"
  | "extern"
  | "lieferant"
  | "tisax";
export type AuditStatus =
  "planung" | "vorbereitung" | "durchfuehrung" | "abgeschlossen";
export type AuditErgebnis =
  | "offen"
  | "konform"
  | "hinweis"
  | "nebenabweichung"
  | "hauptabweichung"
  | "nicht_anwendbar";

export interface AuditVorhaben {
  id: string;
  verbundId: string;
  titel: string;
  art: AuditArt;
  katalogId: string | null;
  beginn: string | null;
  ende: string | null;
  auditor: string;
  umfang: string;
  status: AuditStatus;
  version: number;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
  pruefpunkte: number;
  abweichungen: number;
  /** Findings not closed yet (follow-up). */
  offeneFeststellungen: number;
}

export interface AuditAuswahl {
  modus: "alle" | "stichprobe" | "keine";
  anzahl?: number;
  nurUmgesetzt?: boolean;
  zielobjekte?: string[];
}

export type AuditVorhabenInput = Omit<
  AuditVorhaben,
  | "id"
  | "verbundId"
  | "createdBy"
  | "createdAt"
  | "updatedAt"
  | "pruefpunkte"
  | "abweichungen"
  | "offeneFeststellungen"
> & { auswahl?: AuditAuswahl };

export interface Pruefpunkt {
  id: string;
  zielobjektId: string | null;
  anforderungId: string;
  stichprobe: boolean;
  ergebnis: AuditErgebnis;
  feststellung: string;
  massnahme: string;
  verantwortlich: string;
  termin: string | null;
  version: number;
  updatedBy: string;
  updatedAt: string;
  umsetzung: UmsetzungsStatus;
  nachweise: number;
  vorbereitung: "bereit" | "nachweis_fehlt" | "luecke";
  verfolgung: Verfolgung;
}

export type VerfolgungsStatus =
  "offen" | "in_umsetzung" | "umgesetzt" | "geschlossen";

/** Follow-up of a finding (ISO/IEC 27001 10.2). */
export interface Verfolgung {
  zugewiesenAn: string;
  verfolgung: VerfolgungsStatus;
  ursache: string;
  umsetzungVermerk: string;
  umgesetztVon: string;
  umgesetztAm: string | null;
  wirksamkeit: string;
  geprueftVon: string;
  geprueftAm: string | null;
}

/** A finding in the list across the audits of a Verbund. */
export interface Feststellung extends Pruefpunkt {
  auditId: string;
  auditTitel: string;
  auditArt: AuditArt;
  auditBeginn: string | null;
  kennung: string;
  anforderungTitel: string;
  zielobjekt: string;
  ueberfaellig: boolean;
}

/** Deviations, and notes with a corrective action, are followed up. */
export const istFeststellung = (
  p: Pick<Pruefpunkt, "ergebnis" | "massnahme">,
) =>
  p.ergebnis === "nebenabweichung" ||
  p.ergebnis === "hauptabweichung" ||
  (p.ergebnis === "hinweis" && p.massnahme.trim() !== "");

export interface AuditDetail {
  audit: AuditVorhaben;
  pruefpunkte: Pruefpunkt[];
  anforderungen: Record<string, CheckAnforderung>;
  objekte: Record<string, { kuerzel: string; name: string }>;
  bereitschaft: {
    gesamt: number;
    bereit: number;
    nachweisFehlt: number;
    luecke: number;
    ergebnisse: Partial<Record<AuditErgebnis, number>>;
  };
}

/** Downloads a file with the bearer token and saves it via a blob link. */
async function ladeDatei(
  token: string | undefined,
  pfad: string,
  ersatzName: string,
): Promise<string> {
  const res = await fetch(pfad, {
    headers: { ...authHeaders(token) },
  });
  if (!res.ok) {
    const problem = await res.json().catch(() => null);
    throw new ApiError(
      res.status,
      problem?.detail ?? res.statusText,
      problem?.type,
    );
  }
  const cd = res.headers.get("Content-Disposition") ?? "";
  const m = /filename\*=UTF-8''([^;]+)/.exec(cd);
  const name = m ? decodeURIComponent(m[1]) : ersatzName;
  const url = URL.createObjectURL(await res.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
  return name;
}

export interface KalenderAbo {
  aktiv: boolean;
  seit?: string;
  zuletzt?: string;
  url?: string; // only right after creating
}

export interface ApiToken {
  id: string;
  name: string;
  anzeige: string;
  rolle: "reader" | "editor";
  gueltigBis: string;
  createdBy: string;
  createdByName: string;
  createdAt: string;
  widerrufenAm: string | null;
  widerrufenVon: string;
  zuletzt: string | null;
  token?: string; // only right after creating
}

export type WebhookFormat = "basalt" | "slack" | "teams";

export interface Webhook {
  id: string;
  name: string;
  url: string;
  ereignisse: string[];
  /** basalt: signed JSON; slack/teams: chat message. */
  format: WebhookFormat;
  aktiv: boolean;
  version: number;
  createdBy: string;
  createdAt: string;
  fehler: number;
  letzterFehler: string;
  letzterVersuch: string | null;
  letzteZustellung: string | null;
  geheimnis?: string; // only right after creating
}

export interface WebhookEingabe {
  name: string;
  url: string;
  ereignisse: string[];
  format?: WebhookFormat;
  aktiv?: boolean;
  version?: number;
}

export interface KatalogUpdateEintrag {
  kennung: string;
  titel: string;
  anzahl: number;
  arten: string[];
}

export interface KatalogUpdate {
  alt: Katalog;
  neu: Katalog;
  unveraendert: number;
  geaendert: number;
  hinzu: number;
  entfallen: number;
  uebernommen: number;
  zuPruefen: KatalogUpdateEintrag[];
  ohneNachfolger: KatalogUpdateEintrag[];
}

export interface KommentarZiel {
  objekt: "umsetzung" | "zielobjekt" | "risiko" | "pruefpunkt" | "verbund";
  zielobjektId?: string | null;
  anforderungId?: string | null;
  risikoId?: string | null;
  pruefpunktId?: string | null;
}

export interface Kommentar {
  id: string;
  antwortAuf: string | null;
  text: string;
  erwaehnt: string[];
  erledigt: boolean;
  erledigtVon: string;
  erledigtAm: string | null;
  autor: string;
  autorName: string;
  createdAt: string;
}

export interface OffeneKommentare extends KommentarZiel {
  anzahl: number;
}

export interface Rueckfrage extends KommentarZiel {
  id: string;
  verbundId: string;
  verbund: string;
  auditId: string | null;
  text: string;
  autorName: string;
  createdAt: string;
  kennung: string;
  titel: string;
  zielobjekt: string;
}

/** Problem type of a refusal for want of a second factor (the session
 * may predate setting up TOTP): the app offers to sign in again. */
export const PROBLEM_MFA = "urn:basalt:problem:mfa-erforderlich";
export const EREIGNIS_MFA = "basalt:mfa-erforderlich";

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
    public type?: string,
  ) {
    super(message);
    if (type === PROBLEM_MFA && typeof window !== "undefined") {
      window.dispatchEvent(new Event(EREIGNIS_MFA));
    }
  }
}

const reasonHeader = (reason: string): Record<string, string> | undefined =>
  reason ? { "X-Change-Reason": encodeURIComponent(reason) } : undefined;

export function createApi(getToken: () => string | undefined) {
  async function request<T>(
    method: string,
    path: string,
    body?: unknown,
    extra?: Record<string, string>,
  ): Promise<T> {
    const res = await fetch(`/api/v1${path}`, {
      method,
      headers: {
        ...authHeaders(getToken()),
        ...(body !== undefined && { "Content-Type": "application/json" }),
        ...extra,
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
    if (!res.ok) {
      const problem = await res.json().catch(() => null);
      throw new ApiError(
        res.status,
        problem?.detail ?? res.statusText,
        problem?.type,
      );
    }
    return res.status === 204 ? (undefined as T) : res.json();
  }

  return {
    me: async () => {
      try {
        return await request<Me>("GET", "/me");
      } catch (e) {
        // A stored tenant the person no longer belongs to: drop it.
        if (e instanceof ApiError && e.status === 403 && aktiverMandant()) {
          localStorage.removeItem(MANDANT_KEY);
          return request<Me>("GET", "/me");
        }
        throw e;
      }
    },
    listVerbuende: () => request<Verbund[]>("GET", "/verbuende"),
    vorfaelle: () => request<Vorfall[]>("GET", "/vorfaelle"),
    vorfall: (id: string) => request<Vorfall>("GET", `/vorfaelle/${id}`),
    createVorfall: (v: Partial<VorfallInput> & { titel: string }) =>
      request<Vorfall>("POST", "/vorfaelle", v),
    updateVorfall: (id: string, v: VorfallInput) =>
      request<Vorfall>("PUT", `/vorfaelle/${id}`, v),
    erheblichkeit: (
      id: string,
      e: {
        erheblich: boolean | null;
        begruendung: string;
        kenntnisAm: string | null;
        version: number;
      },
    ) => request<Vorfall>("PUT", `/vorfaelle/${id}/erheblichkeit`, e),
    vorfallMeldung: (
      id: string,
      m: {
        art: MeldungArt;
        uebermitteltAm?: string;
        empfaenger: string;
        aktenzeichen: string;
        inhalt: string;
      },
    ) => request<Vorfall>("POST", `/vorfaelle/${id}/meldungen`, m),
    meldetext: (id: string, art: MeldungArt) =>
      request<{ text: string }>("GET", `/vorfaelle/${id}/meldetext?art=${art}`),
    vorfallFristen: () => request<OffeneFrist[]>("GET", "/vorfaelle/fristen"),
    vorfallBezug: (
      id: string,
      verbundId: string,
      zielobjektId: string | null,
    ) =>
      request<Vorfall>("POST", `/vorfaelle/${id}/bezuege`, {
        verbundId,
        zielobjektId,
      }),
    vorfallBezugEntfernen: (id: string, bid: string) =>
      request<Vorfall>("DELETE", `/vorfaelle/${id}/bezuege/${bid}`),
    downloadVorfallBericht: (id: string, format: string) =>
      ladeDatei(
        getToken(),
        `/api/v1/vorfaelle/${id}/bericht?format=${format}`,
        `vorfall.${format}`,
      ),
    getVerbund: (id: string) => request<Verbund>("GET", `/verbuende/${id}`),
    verbundZugriff: (id: string) =>
      request<VerbundZugriff>("GET", `/verbuende/${id}/zugriff`),
    setVerbundZugriff: (
      id: string,
      z: {
        beschraenkt: boolean;
        personen: {
          username: string;
          zugriff: string;
          regelwerke: Regelwerk[];
          gueltigBis: string | null;
        }[];
        gruppen: {
          gruppeId: string;
          zugriff: string;
          regelwerke: Regelwerk[];
          gueltigBis: string | null;
        }[];
      },
    ) => request<VerbundZugriff>("PUT", `/verbuende/${id}/zugriff`, z),
    createVerbund: (v: VerbundInput) =>
      request<Verbund>("POST", "/verbuende", v),
    standQuellen: (id: string) =>
      request<StandQuelle[]>("GET", `/verbuende/${id}/stand-uebernehmen`),
    standUebernehmen: (id: string, quelle: string, probelauf: boolean) =>
      request<StandUebernahme>("POST", `/verbuende/${id}/stand-uebernehmen`, {
        quelle,
        probelauf,
      }),
    personen: () => request<PersonenAntwort>("GET", "/personen"),
    benutzerverwaltung: () =>
      request<BenutzerverwaltungStatus>("GET", "/benutzerverwaltung"),
    personAnlegen: (p: NeuePersonInput) =>
      request<NeuePersonErgebnis>("POST", "/benutzerverwaltung/personen", p),
    personRolle: (username: string, rolle: string) =>
      request<VerwaltetePerson>(
        "PUT",
        `/benutzerverwaltung/personen/${encodeURIComponent(username)}/rolle`,
        { rolle },
      ),
    personEntfernen: (username: string) =>
      request<void>(
        "DELETE",
        `/benutzerverwaltung/personen/${encodeURIComponent(username)}`,
      ),
    personKennwort: (username: string) =>
      request<{ startkennwort: string }>(
        "POST",
        `/benutzerverwaltung/personen/${encodeURIComponent(username)}/kennwort`,
      ),
    personZweiterFaktor: (username: string) =>
      request<VerwaltetePerson>(
        "POST",
        `/benutzerverwaltung/personen/${encodeURIComponent(username)}/zweiter-faktor`,
      ),
    personAktiv: (username: string, aktiv: boolean) =>
      request<VerwaltetePerson>(
        "PUT",
        `/benutzerverwaltung/personen/${encodeURIComponent(username)}/aktiv`,
        { aktiv },
      ),
    accessReviews: () =>
      request<{
        reviews: AccessReview[];
        naechsteFaelligkeit: string | null;
        ueberfaellig: boolean;
      }>("GET", "/access-reviews"),
    accessReview: (id: string) =>
      request<AccessReviewDetail>("GET", `/access-reviews/${id}`),
    createAccessReview: (v: {
      titel: string;
      faelligAm?: string;
      intervallMonate: number;
    }) => request<AccessReviewDetail>("POST", "/access-reviews", v),
    entscheideAccessReview: (
      id: string,
      eid: string,
      entscheidung: "bestaetigt" | "entziehen",
      kommentar: string,
    ) =>
      request<AccessReviewEintrag>(
        "PUT",
        `/access-reviews/${id}/eintraege/${eid}`,
        { entscheidung, kommentar },
      ),
    exportAccessReview: (id: string) =>
      ladeDatei(
        getToken(),
        `/api/v1/access-reviews/${id}/export.csv`,
        "access-review.csv",
      ),
    abschliessenAccessReview: (id: string) =>
      request<AccessReviewDetail>("POST", `/access-reviews/${id}/abschliessen`),
    vorlagenQuellen: () =>
      request<VorlagenAntwort>("GET", "/verbuende/vorlagen"),
    setVorlage: (id: string, v: VorlageMeta) =>
      request<VorlageMeta>("PUT", `/verbuende/${id}/vorlage`, v),
    deleteVorlage: (id: string) =>
      request<void>("DELETE", `/verbuende/${id}/vorlage`),
    vorlageAktualisierung: (vid: string, vorschau = false) =>
      request<VorlageAktualisierung>(
        "GET",
        `/verbuende/${vid}/vorlage-aktualisierung${vorschau ? "?vorschau=1" : ""}`,
      ),
    /** Takes over the version shown in the preview (409 if it changed). */
    vorlageAktualisierungUebernehmen: (vid: string, versionNeu: string) =>
      request<VorlageAktualisierung>(
        "POST",
        `/verbuende/${vid}/vorlage-aktualisierung`,
        { versionNeu },
      ),
    ausVorlage: (v: VorlageInput) =>
      request<ArchivImportErgebnis>("POST", "/verbuende/aus-vorlage", v),
    updateVerbund: (id: string, v: VerbundInput) =>
      request<Verbund>("PUT", `/verbuende/${id}`, v),
    // The reason travels in a header, not the URL (keeps it out of access logs).
    deleteVerbund: (id: string, reason = "") =>
      request<void>(
        "DELETE",
        `/verbuende/${id}`,
        undefined,
        reasonHeader(reason),
      ),
    verbundHistory: (id: string) =>
      request<ChangeEvent[]>("GET", `/verbuende/${id}/history`),
    restoreVerbund: (id: string, eventId: number, reason: string) =>
      request<Verbund>("POST", `/verbuende/${id}/restore`, { eventId, reason }),
    audit: (f: AuditFilter = {}) => {
      const qs = new URLSearchParams(
        Object.entries(f)
          .filter(([, v]) => v !== undefined && v !== "")
          .map(([k, v]) => [k, String(v)]),
      );
      return request<ChangeEvent[]>("GET", `/audit${qs.size ? `?${qs}` : ""}`);
    },
    cockpit: () => request<Cockpit>("GET", "/cockpit"),
    benutzer: () => request<Benutzer[]>("GET", "/benutzer"),
    aufgaben: () => request<Aufgabe[]>("GET", "/aufgaben"),
    zuweisen: (
      vid: string,
      benutzer: string,
      eintraege: { zielobjektId: string | null; anforderungId: string }[],
    ) =>
      request<{ geaendert: number }>(
        "POST",
        `/verbuende/${vid}/umsetzung/zuweisen`,
        { benutzer, eintraege },
      ),
    freigabeRisiko: (
      id: string,
      entscheidung: "erteilt" | "abgelehnt",
      kommentar: string,
      version: number,
    ) =>
      request<Risiko>("POST", `/risiken/${id}/freigabe`, {
        entscheidung,
        kommentar,
        version,
      }),
    verifyAudit: () => request<ChainVerification>("GET", "/audit/verify"),
    auditZeitstempel: () =>
      request<AuditZeitstempelListe>("GET", "/audit/zeitstempel"),
    auditZeitstempelLaden: (
      z: AuditZeitstempel,
      teil: "stempel.tsr" | "daten.txt",
    ) =>
      ladeDatei(
        getToken(),
        `/api/v1/audit/zeitstempel/${z.id}/${teil}`,
        `basalt-zeitstempel-${z.letzteId}.${teil === "stempel.tsr" ? "tsr" : "txt"}`,
      ),
    registry: () => request<Registry>("GET", "/objekttypen"),
    kataloge: () =>
      request<{
        kataloge: Katalog[];
        mappings: {
          quelleKatalog: string;
          zielKatalog: string;
          beziehung: string;
          anzahl: number;
        }[];
      }>("GET", "/kataloge"),
    katalog: (id: string) => request<KatalogDetail>("GET", `/kataloge/${id}`),
    katalogVerwendung: (id: string) =>
      request<{
        loeschbar: boolean;
        system: boolean;
        verbuende: string[];
        umsetzungen: number;
      }>("GET", `/kataloge/${id}/verwendung`),
    deleteKatalog: (id: string, reason: string) =>
      request<void>(
        "DELETE",
        `/kataloge/${id}`,
        undefined,
        reasonHeader(reason),
      ),
    anforderungen: (id: string, f: AnforderungFilter) => {
      const qs = new URLSearchParams(
        Object.entries(f).filter(([, v]) => v) as [string, string][],
      );
      return request<AnforderungKurz[]>(
        "GET",
        `/kataloge/${id}/anforderungen${qs.size ? `?${qs}` : ""}`,
      );
    },
    anforderung: (id: string) =>
      request<Anforderung>("GET", `/anforderungen/${id}`),
    /** ziel: entries of this target only ("verbund", an id or "keins" for
     * just the statistics); without it the whole Verbund. */
    modellierung: (vid: string, ziel?: string) =>
      request<Modellierung>(
        "GET",
        `/verbuende/${vid}/modellierung${ziel ? `?ziel=${encodeURIComponent(ziel)}` : ""}`,
      ),
    putUmsetzung: (vid: string, u: UmsetzungInput) =>
      request<Umsetzung>("PUT", `/verbuende/${vid}/umsetzung`, u),
    bulkUmsetzung: (
      vid: string,
      status: UmsetzungsStatus,
      eintraege: { zielobjektId: string | null; anforderungId: string }[],
      begruendung = "",
    ) =>
      request<{ aktualisiert: number }>(
        "POST",
        `/verbuende/${vid}/umsetzung/bulk`,
        { status, begruendung, eintraege },
      ),
    createAusnahme: (
      vid: string,
      a: {
        zielobjektId: string | null;
        anforderungId: string;
        art: "ausgeschlossen" | "hinzugefuegt";
        begruendung: string;
      },
    ) => request<{ id: string }>("POST", `/verbuende/${vid}/ausnahmen`, a),
    deleteAusnahme: (id: string) => request<void>("DELETE", `/ausnahmen/${id}`),
    bausteinAusschluss: (
      vid: string,
      a: {
        zielobjektId: string | null;
        baustein: string;
        begruendung?: string;
        aufheben?: boolean;
      },
    ) =>
      request<{ anforderungen: number }>(
        "POST",
        `/verbuende/${vid}/bausteine/ausschluss`,
        a,
      ),
    reports: () => request<ReportTyp[]>("GET", "/reports"),
    reportsFuer: (vid: string) =>
      request<ReportTyp[]>("GET", `/verbuende/${vid}/reports`),
    module: (vid: string) =>
      request<{
        grundschutz: boolean;
        iso27001: boolean;
        tisax: boolean;
        nis2: boolean;
        dora: boolean;
        bcm: boolean;
        typen: string[];
        eingeschraenkt: boolean;
        regelwerke?: Regelwerk[];
      }>("GET", `/verbuende/${vid}/module`),
    mandanten: () => request<MandantInfo[]>("GET", "/mandanten"),
    portfolio: () => request<Portfolio>("GET", "/portfolio"),
    portfolioKalender: () =>
      ladeDatei(
        getToken(),
        "/api/v1/portfolio/kalender.ics",
        "basalt-termine.ics",
      ),
    portfolioReport: (format: "pdf" | "docx" | "xlsx") =>
      ladeDatei(
        getToken(),
        `/api/v1/portfolio/report?format=${format}`,
        `Mandanten-Portfolio.${format}`,
      ),
    einrichtung: () => request<Einrichtung>("GET", "/einrichtung"),
    einrichten: (e: EinrichtungInput) =>
      request<Einrichtung>("POST", "/einrichtung", e),
    putBetrieb: (b: {
      betrieb: Betriebsmodus;
      organisation: string;
      version: number;
    }) => request<Einrichtung>("PUT", "/plattform/betrieb", b),
    mandantRegister: () =>
      request<RegisterMandant[]>("GET", "/plattform/mandanten"),
    createRegisterMandant: (m: { id: string; name: string }) =>
      request<RegisterMandant>("POST", "/plattform/mandanten", m),
    updateRegisterMandant: (
      id: string,
      m: { name: string; aktiv: boolean; version: number },
    ) => request<RegisterMandant>("PUT", `/plattform/mandanten/${id}`, m),
    gruppen: () => request<Gruppe[]>("GET", "/gruppen"),
    createGruppe: (g: Omit<Gruppe, "id" | "mitglieder" | "version">) =>
      request<Gruppe>("POST", "/gruppen", g),
    updateGruppe: (id: string, g: Omit<Gruppe, "id" | "mitglieder">) =>
      request<Gruppe>("PUT", `/gruppen/${id}`, g),
    deleteGruppe: (id: string) => request<void>("DELETE", `/gruppen/${id}`),
    gruppenMitglieder: (id: string) =>
      request<GruppenMitglied[]>("GET", `/gruppen/${id}/mitglieder`),
    setGruppenMitglieder: (id: string, usernames: string[]) =>
      request<GruppenMitglied[]>("PUT", `/gruppen/${id}/mitglieder`, {
        usernames,
      }),
    branding: () => request<Branding>("GET", "/branding"),
    putBranding: (b: Branding) => request<Branding>("PUT", "/branding", b),
    brandings: () => request<Branding[]>("GET", "/brandings"),
    createBranding: (b: Branding) => request<Branding>("POST", "/brandings", b),
    updateBranding: (b: Branding) =>
      request<Branding>("PUT", `/brandings/${b.id}`, b),
    deleteBranding: (id: string) => request<void>("DELETE", `/brandings/${id}`),
    standardBranding: (id: string) =>
      request<void>("POST", `/brandings/${id}/standard`),
    putVerbundBranding: (vid: string, brandingId: string | null) =>
      request<void>("PUT", `/verbuende/${vid}/branding`, { brandingId }),
    kommentare: (vid: string, z: KommentarZiel) => {
      const qs = new URLSearchParams({ objekt: z.objekt });
      if (z.zielobjektId) qs.set("zielobjekt", z.zielobjektId);
      if (z.anforderungId) qs.set("anforderung", z.anforderungId);
      if (z.risikoId) qs.set("risiko", z.risikoId);
      if (z.pruefpunktId) qs.set("pruefpunkt", z.pruefpunktId);
      return request<Kommentar[]>("GET", `/verbuende/${vid}/kommentare?${qs}`);
    },
    offeneKommentare: (vid: string) =>
      request<OffeneKommentare[]>("GET", `/verbuende/${vid}/kommentare/offen`),
    kommentieren: (
      vid: string,
      k: KommentarZiel & { text: string; antwortAuf?: string },
    ) => request<Kommentar>("POST", `/verbuende/${vid}/kommentare`, k),
    kommentarErledigt: (id: string, erledigt: boolean) =>
      request<Kommentar>("POST", `/kommentare/${id}/erledigt`, { erledigt }),
    kommentarLoeschen: (id: string) =>
      request<void>("DELETE", `/kommentare/${id}`),
    rueckfragen: () => request<Rueckfrage[]>("GET", "/rueckfragen"),
    einstellungen: () =>
      request<Record<string, unknown>>("GET", "/me/einstellungen"),
    mailStatus: () => request<MailStatus>("GET", "/me/mail"),
    testmail: () => request<{ an: string }>("POST", "/me/testmail"),
    kalenderAbo: () => request<KalenderAbo>("GET", "/me/kalender-abo"),
    kalenderAboAnlegen: () => request<KalenderAbo>("POST", "/me/kalender-abo"),
    kalenderAboWiderrufen: () => request<void>("DELETE", "/me/kalender-abo"),
    apiTokens: () => request<ApiToken[]>("GET", "/api-token"),
    apiTokenAnlegen: (t: {
      name: string;
      rolle: ApiToken["rolle"];
      gueltigTage: number;
    }) => request<ApiToken>("POST", "/api-token", t),
    apiTokenWiderrufen: (id: string) =>
      request<void>("DELETE", `/api-token/${id}`),
    webhooks: () => request<Webhook[]>("GET", "/webhooks"),
    webhookTypen: () => request<string[]>("GET", "/webhooks/typen"),
    webhookAnlegen: (w: WebhookEingabe) =>
      request<Webhook>("POST", "/webhooks", w),
    webhookAendern: (id: string, w: WebhookEingabe) =>
      request<Webhook>("PUT", `/webhooks/${id}`, w),
    webhookLoeschen: (id: string) => request<void>("DELETE", `/webhooks/${id}`),
    webhookTesten: (id: string) =>
      request<{ ok: boolean; status?: number; fehler?: string }>(
        "POST",
        `/webhooks/${id}/test`,
      ),
    setEinstellungen: (e: Record<string, unknown>) =>
      request<Record<string, unknown>>("PUT", "/me/einstellungen", e),
    katalogUpdates: (vid: string) =>
      request<KatalogUpdate[]>("GET", `/verbuende/${vid}/katalog-updates`),
    katalogUpdateAnwenden: (vid: string, altKatalogId: string) =>
      request<{ neu: Katalog }>("POST", `/verbuende/${vid}/katalog-updates`, {
        altKatalogId,
      }),
    auditVorhaben: (vid: string) =>
      request<AuditVorhaben[]>("GET", `/verbuende/${vid}/audit-vorhaben`),
    feststellungen: (vid: string) =>
      request<Feststellung[]>("GET", `/verbuende/${vid}/feststellungen`),
    updateVerfolgung: (
      id: string,
      v: Pick<
        Verfolgung,
        | "zugewiesenAn"
        | "verfolgung"
        | "ursache"
        | "umsetzungVermerk"
        | "wirksamkeit"
      > & { version: number },
    ) =>
      request<Pruefpunkt>("PUT", `/audit-pruefpunkte/${id}/verfolgung`, {
        zugewiesenAn: v.zugewiesenAn,
        verfolgung: v.verfolgung,
        ursache: v.ursache,
        umsetzungVermerk: v.umsetzungVermerk,
        wirksamkeit: v.wirksamkeit,
        version: v.version,
      }),
    createAuditVorhaben: (vid: string, a: AuditVorhabenInput) =>
      request<AuditVorhaben>("POST", `/verbuende/${vid}/audit-vorhaben`, a),
    auditVorhabenDetail: (id: string) =>
      request<AuditDetail>("GET", `/audit-vorhaben/${id}`),
    updateAuditVorhaben: (id: string, a: AuditVorhabenInput) =>
      request<AuditVorhaben>("PUT", `/audit-vorhaben/${id}`, a),
    deleteAuditVorhaben: (id: string) =>
      request<void>("DELETE", `/audit-vorhaben/${id}`),
    addPruefpunkte: (id: string, auswahl: AuditAuswahl) =>
      request<AuditDetail>("POST", `/audit-vorhaben/${id}/pruefpunkte`, {
        auswahl,
      }),
    updatePruefpunkt: (
      p: Pick<
        Pruefpunkt,
        | "id"
        | "ergebnis"
        | "feststellung"
        | "massnahme"
        | "verantwortlich"
        | "termin"
        | "version"
      >,
    ) =>
      // Only the editable fields: the server rejects unknown fields.
      request<Pruefpunkt>("PUT", `/audit-pruefpunkte/${p.id}`, {
        ergebnis: p.ergebnis,
        feststellung: p.feststellung,
        massnahme: p.massnahme,
        verantwortlich: p.verantwortlich,
        termin: p.termin,
        version: p.version,
      }),
    deletePruefpunkt: (id: string) =>
      request<void>("DELETE", `/audit-pruefpunkte/${id}`),
    keycloakSkript: (id: string) =>
      ladeDatei(
        getToken(),
        `/api/v1/plattform/mandanten/${id}/keycloak.sh`,
        `keycloak-${id}.sh`,
      ),
    identityProvider: () =>
      request<IdPStatus>("GET", "/plattform/identity-provider"),
    idpAnlegen: (i: NeuerIdPInput) =>
      request<IdPStatus>("POST", "/plattform/identity-provider", i),
    idpAktiv: (alias: string, aktiv: boolean) =>
      request<IdPStatus>(
        "PUT",
        `/plattform/identity-provider/${encodeURIComponent(alias)}/aktiv`,
        { aktiv },
      ),
    idpEntfernen: (alias: string) =>
      request<void>(
        "DELETE",
        `/plattform/identity-provider/${encodeURIComponent(alias)}`,
      ),
    idpZuordnung: (
      alias: string,
      z: { merkmal: string; wert: string; mandant: string; rolle: string },
    ) =>
      request<IdPStatus>(
        "POST",
        `/plattform/identity-provider/${encodeURIComponent(alias)}/zuordnungen`,
        z,
      ),
    idpZuordnungEntfernen: (alias: string, id: string) =>
      request<void>(
        "DELETE",
        `/plattform/identity-provider/${encodeURIComponent(alias)}/zuordnungen/${encodeURIComponent(id)}`,
      ),
    keycloakGruppen: (id: string) =>
      request<KeycloakErgebnis>("POST", `/plattform/mandanten/${id}/keycloak`),
    staende: (vid: string) =>
      request<Stand[]>("GET", `/verbuende/${vid}/staende`),
    createStand: (
      vid: string,
      s: { titel: string; anlass: string; auditId?: string | null },
    ) => request<Stand>("POST", `/verbuende/${vid}/staende`, s),
    /** bis: a Stand id or "aktuell" (today). */
    standVergleich: (vid: string, von: string, bis: string) =>
      request<StandVergleich>(
        "GET",
        `/verbuende/${vid}/staende/vergleich?von=${encodeURIComponent(von)}&bis=${encodeURIComponent(bis)}`,
      ),
    downloadStandVergleich: (
      vid: string,
      von: string,
      bis: string,
      format: string,
    ) =>
      ladeDatei(
        getToken(),
        `/api/v1/verbuende/${vid}/staende/vergleich/report?format=${format}&von=${encodeURIComponent(von)}&bis=${encodeURIComponent(bis)}`,
        `vergleich.${format}`,
      ),
    downloadStandArchiv: (vid: string, sid: string) =>
      ladeDatei(
        getToken(),
        `/api/v1/verbuende/${vid}/staende/${sid}/archiv`,
        "stand.json",
      ),
    downloadCheckliste: (id: string, format: string) =>
      ladeDatei(
        getToken(),
        `/api/v1/audit-vorhaben/${id}/checkliste?format=${format}`,
        `checkliste.${format}`,
      ),
    /** Downloads a report with the bearer token and saves it via a blob link. */
    downloadReport: async (
      vid: string,
      typ: string,
      format: string,
      einstufung: string,
    ) => {
      const qs = new URLSearchParams({
        format,
        ...(einstufung && { einstufung }),
      });
      const res = await fetch(`/api/v1/verbuende/${vid}/reports/${typ}?${qs}`, {
        headers: { ...authHeaders(getToken()) },
      });
      if (!res.ok) {
        const problem = await res.json().catch(() => null);
        throw new ApiError(
          res.status,
          problem?.detail ?? res.statusText,
          problem?.type,
        );
      }
      const cd = res.headers.get("Content-Disposition") ?? "";
      const m = /filename\*=UTF-8''([^;]+)/.exec(cd);
      const name = m ? decodeURIComponent(m[1]) : `${typ}.${format}`;
      const url = URL.createObjectURL(await res.blob());
      const a = document.createElement("a");
      a.href = url;
      a.download = name;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 10_000);
      return name;
    },
    downloadAbhaengigkeiten: async (vid: string) => {
      const res = await fetch(`/api/v1/verbuende/${vid}/abhaengigkeiten.svg`, {
        headers: { ...authHeaders(getToken()) },
      });
      if (!res.ok) throw new ApiError(res.status, res.statusText);
      const cd = res.headers.get("Content-Disposition") ?? "";
      const m = /filename="([^"]+)"/.exec(cd);
      const url = URL.createObjectURL(await res.blob());
      const a = document.createElement("a");
      a.href = url;
      a.download = m ? m[1] : "Abhaengigkeiten.svg";
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 10_000);
    },
    downloadExport: async (
      vid: string,
      format: "basalt" | "vna" | "oscal-ssp" | "oscal-poam",
    ) => {
      const res = await fetch(
        `/api/v1/verbuende/${vid}/export?format=${format}`,
        { headers: { ...authHeaders(getToken()) } },
      );
      if (!res.ok) {
        const problem = await res.json().catch(() => null);
        throw new ApiError(
          res.status,
          problem?.detail ?? res.statusText,
          problem?.type,
        );
      }
      const m = /filename\*=UTF-8''([^;]+)/.exec(
        res.headers.get("Content-Disposition") ?? "",
      );
      const url = URL.createObjectURL(await res.blob());
      const a = document.createElement("a");
      a.href = url;
      a.download = m ? decodeURIComponent(m[1]) : `${format}.json`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 10_000);
    },
    importStruktur: async (
      vid: string,
      datei: File,
      probelauf: boolean,
    ): Promise<StrukturImportErgebnis> => {
      const form = new FormData();
      form.append("datei", datei);
      const res = await fetch(
        `/api/v1/verbuende/${vid}/import/struktur?probelauf=${probelauf}`,
        { method: "POST", headers: { ...authHeaders(getToken()) }, body: form },
      );
      if (!res.ok) {
        const problem = await res.json().catch(() => null);
        throw new ApiError(
          res.status,
          problem?.detail ?? res.statusText,
          problem?.type,
        );
      }
      return res.json();
    },
    importArchiv: async (
      datei: File,
      probelauf: boolean,
    ): Promise<ArchivImportErgebnis> => {
      const form = new FormData();
      form.append("datei", datei);
      const res = await fetch(`/api/v1/import/basalt?probelauf=${probelauf}`, {
        method: "POST",
        headers: { ...authHeaders(getToken()) },
        body: form,
      });
      if (!res.ok) {
        const problem = await res.json().catch(() => null);
        throw new ApiError(
          res.status,
          problem?.detail ?? res.statusText,
          problem?.type,
        );
      }
      return res.json();
    },
    nachweise: (vid: string, anforderungId: string) =>
      request<Nachweis[]>(
        "GET",
        `/verbuende/${vid}/nachweise?anforderung=${encodeURIComponent(anforderungId)}`,
      ),
    uploadNachweis: async (
      vid: string,
      datei: File,
      felder: {
        anforderungId: string;
        zielobjektId: string | null;
        beschreibung: string;
      },
    ) => {
      const form = new FormData();
      form.append("datei", datei);
      form.append("anforderungId", felder.anforderungId);
      if (felder.zielobjektId) form.append("zielobjektId", felder.zielobjektId);
      if (felder.beschreibung.trim())
        form.append("beschreibung", felder.beschreibung.trim());
      const res = await fetch(`/api/v1/verbuende/${vid}/nachweise`, {
        method: "POST",
        headers: { ...authHeaders(getToken()) },
        body: form,
      });
      if (!res.ok) {
        const problem = await res.json().catch(() => null);
        throw new ApiError(
          res.status,
          problem?.detail ?? res.statusText,
          problem?.type,
        );
      }
      return (await res.json()) as Nachweis;
    },
    downloadNachweis: async (n: Nachweis) => {
      const res = await fetch(`/api/v1/nachweise/${n.id}/datei`, {
        headers: { ...authHeaders(getToken()) },
      });
      if (!res.ok) throw new ApiError(res.status, res.statusText);
      const url = URL.createObjectURL(await res.blob());
      const a = document.createElement("a");
      a.href = url;
      a.download = n.dateiname;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 10_000);
    },
    deleteNachweis: (id: string, reason = "") =>
      request<void>(
        "DELETE",
        `/nachweise/${id}`,
        undefined,
        reasonHeader(reason),
      ),
    downloadVorlage: async () => {
      const res = await fetch("/api/v1/kataloge/vorlage", {
        headers: { ...authHeaders(getToken()) },
      });
      if (!res.ok) throw new ApiError(res.status, res.statusText);
      const url = URL.createObjectURL(await res.blob());
      const a = document.createElement("a");
      a.href = url;
      a.download = "basalt-vorlage-eigene-bausteine.xlsx";
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 10_000);
    },
    katalogBibliothek: () =>
      request<
        {
          mandant: string;
          mandantName: string;
          kataloge: {
            id: string;
            kuerzel: string;
            titel: string;
            version: string;
            typ: string;
            anforderungen: number;
            gefaehrdungen: number;
            vorhanden: boolean;
            /** Other versions of the catalog in this tenant. */
            hierVersionen: string[];
            /** Newer than every version here: an update. */
            neuer: boolean;
          }[];
          brandings: {
            id: string;
            name: string;
            primaerfarbe: string;
            logo: boolean;
            vorhanden: boolean;
          }[];
        }[]
      >("GET", "/kataloge/bibliothek"),
    brandingAusMandant: (quelleMandant: string, brandingId: string) =>
      request<Branding>("POST", "/brandings/aus-mandant", {
        quelleMandant,
        brandingId,
      }),
    katalogExport: (id: string, kuerzel: string) =>
      ladeDatei(getToken(), `/api/v1/kataloge/${id}/export`, `${kuerzel}.xlsx`),
    katalogExportOscal: (id: string, kuerzel: string) =>
      ladeDatei(
        getToken(),
        `/api/v1/kataloge/${id}/export?format=oscal`,
        `${kuerzel}.oscal.json`,
      ),
    katalogAusMandant: (quelleMandant: string, katalogId: string) =>
      request<Katalog & { zuordnungen: number; zuordnungenOhneZiel: number }>(
        "POST",
        "/kataloge/aus-mandant",
        {
          quelleMandant,
          katalogId,
        },
      ),
    importKatalog: async (
      datei: File,
      felder: Record<string, string>,
      probelauf: boolean,
    ): Promise<KatalogImportErgebnis> => {
      const form = new FormData();
      form.append("datei", datei);
      for (const [k, v] of Object.entries(felder))
        if (v.trim()) form.append(k, v.trim());
      const res = await fetch(
        `/api/v1/kataloge/import?probelauf=${probelauf}`,
        {
          method: "POST",
          headers: { ...authHeaders(getToken()) },
          body: form,
        },
      );
      if (!res.ok) {
        const problem = await res.json().catch(() => null);
        throw new ApiError(
          res.status,
          problem?.detail ?? res.statusText,
          problem?.type,
        );
      }
      return res.json();
    },
    importVNA: async (
      datei: File,
      probelauf: boolean,
      quelle: "vna" | "veo" | "oscal-ssp" = "vna",
    ): Promise<ImportErgebnis> => {
      const form = new FormData();
      form.append("datei", datei);
      const res = await fetch(
        `/api/v1/import/${quelle}?probelauf=${probelauf}`,
        {
          method: "POST",
          headers: { ...authHeaders(getToken()) },
          body: form,
        },
      );
      if (!res.ok) {
        const problem = await res.json().catch(() => null);
        throw new ApiError(
          res.status,
          problem?.detail ?? res.statusText,
          problem?.type,
        );
      }
      return res.json();
    },
    putVerbundKataloge: (vid: string, katalogIds: string[]) =>
      request<void>("PUT", `/verbuende/${vid}/kataloge`, { katalogIds }),
    uebersicht: (vid: string) =>
      request<Uebersicht>("GET", `/verbuende/${vid}/uebersicht`),
    nis2: () => request<Nis2>("GET", "/nis2"),
    putNis2: (angaben: Nis2Angaben, notiz: string, version: number) =>
      request<Nis2>("PUT", "/nis2", { angaben, notiz, version }),
    gefaehrdungen: () => request<Gefaehrdung[]>("GET", "/gefaehrdungen"),
    bcm: (vid: string) => request<Bcm>("GET", `/verbuende/${vid}/bcm`),
    putBia: (
      vid: string,
      zid: string,
      b: Omit<Bia, "zielobjektId" | "mtaAbgeleitet" | "mta" | "zeitkritisch">,
    ) => request<{ version: number }>("PUT", `/verbuende/${vid}/bia/${zid}`, b),
    putBcmRessource: (
      vid: string,
      zid: string,
      r: {
        waz: number | null;
        rpoIst: number | null;
        bemerkung: string;
        version: number;
      },
    ) =>
      request<{ version: number }>(
        "PUT",
        `/verbuende/${vid}/bcm-ressourcen/${zid}`,
        r,
      ),
    tisax: (vid: string) => request<Tisax>("GET", `/verbuende/${vid}/tisax`),
    putTisax: (
      vid: string,
      aid: string,
      reifegrad: number | null,
      bemerkung: string,
      version: number,
    ) =>
      request<{ version: number }>("PUT", `/verbuende/${vid}/tisax/${aid}`, {
        reifegrad,
        bemerkung,
        version,
      }),
    putTisaxLabel: (
      vid: string,
      l: Omit<TisaxLabel, "status" | "version"> & { version: number },
    ) => request<TisaxLabel>("PUT", `/verbuende/${vid}/tisax/label`, l),
    deleteTisaxLabel: (vid: string) =>
      request<void>("DELETE", `/verbuende/${vid}/tisax/label`),
    soa: (vid: string) => request<Soa>("GET", `/verbuende/${vid}/soa`),
    putSoa: (
      vid: string,
      control: string,
      e: {
        anwendbar: boolean;
        gruende: string[];
        begruendung: string;
        status: string | null;
        bemerkung: string;
        version: number;
      },
    ) =>
      request<{ version: number }>(
        "PUT",
        `/verbuende/${vid}/soa/${control}`,
        e,
      ),
    /** prozess: only what this object depends on (section). */
    netzplan: (vid: string, prozess?: string | null) =>
      request<Netzplan>(
        "GET",
        `/verbuende/${vid}/netzplan${prozess ? `?prozess=${encodeURIComponent(prozess)}` : ""}`,
      ),
    putNetzplanLayout: (
      vid: string,
      positionen: Record<string, NetzPosition>,
      version: number,
    ) =>
      request<{ version: number }>("PUT", `/verbuende/${vid}/netzplan/layout`, {
        positionen,
        version,
      }),
    deleteNetzplanLayout: (vid: string) =>
      request<void>("DELETE", `/verbuende/${vid}/netzplan/layout`),
    putBeziehung: (
      id: string,
      beschreibung: string,
      attribute: Record<string, unknown>,
      version: number,
    ) =>
      request<Beziehung>("PUT", `/beziehungen/${id}`, {
        beschreibung,
        attribute,
        version,
      }),
    downloadNetzplan: async (
      vid: string,
      format: "drawio" | "svg",
      prozess?: string | null,
    ) => {
      const qs = prozess ? `?prozess=${encodeURIComponent(prozess)}` : "";
      const res = await fetch(
        `/api/v1/verbuende/${vid}/netzplan.${format}${qs}`,
        {
          headers: { ...authHeaders(getToken()) },
        },
      );
      if (!res.ok) throw new ApiError(res.status, res.statusText);
      const m = /filename\*=UTF-8''([^;]+)/.exec(
        res.headers.get("Content-Disposition") ?? "",
      );
      const url = URL.createObjectURL(await res.blob());
      const a = document.createElement("a");
      a.href = url;
      a.download = m ? decodeURIComponent(m[1]) : `Netzplan.${format}`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 10_000);
    },
    methodik: (vid: string) =>
      request<Methodik>("GET", `/verbuende/${vid}/methodik`),
    verbundInhalt: (vid: string) =>
      request<{
        zielobjekte: number;
        beziehungen: number;
        umsetzungen: number;
        risiken: number;
        staende: number;
      }>("GET", `/verbuende/${vid}/inhalt`),
    /** Threats of one object only (ziel) or of the object a risk belongs
     * to (risiko); the list gets counts for all objects. */
    risikoanalyse: (
      vid: string,
      f: { ziel?: string; risiko?: string } = {},
    ) => {
      const qs = new URLSearchParams(
        Object.entries(f).filter(([, v]) => v) as [string, string][],
      );
      // toString, not qs.size: older browsers lack the latter and would
      // load the whole Verbund.
      const q = qs.toString();
      return request<Risikoanalyse>(
        "GET",
        `/verbuende/${vid}/risikoanalyse${q ? `?${q}` : ""}`,
      );
    },
    putRisiko: (vid: string, r: RisikoInput) =>
      request<Risiko>("PUT", `/verbuende/${vid}/risiken`, r),
    deleteRisiko: (id: string, reason: string) =>
      request<void>(
        "DELETE",
        `/risiken/${id}`,
        undefined,
        reasonHeader(reason),
      ),
    putRisikoObjekt: (
      vid: string,
      zid: string,
      erforderlich: boolean,
      begruendung: string,
    ) =>
      request<void>("PUT", `/verbuende/${vid}/risikoobjekte/${zid}`, {
        erforderlich,
        begruendung,
      }),
    deleteRisikoObjekt: (vid: string, zid: string) =>
      request<void>("DELETE", `/verbuende/${vid}/risikoobjekte/${zid}`),
    risikomatrix: () => request<RisikoMatrix>("GET", "/risikomatrix"),
    putRisikomatrix: (m: RisikoMatrix) =>
      request<RisikoMatrix>("PUT", "/risikomatrix", m),
    listZielobjekte: (vid: string) =>
      request<Zielobjekt[]>("GET", `/verbuende/${vid}/zielobjekte`),
    createZielobjekt: (vid: string, z: ZielobjektInput) =>
      request<Zielobjekt>("POST", `/verbuende/${vid}/zielobjekte`, z),
    updateZielobjekt: (id: string, z: ZielobjektInput) =>
      request<Zielobjekt>("PUT", `/zielobjekte/${id}`, z),
    deleteZielobjekt: (id: string, reason = "") =>
      request<void>(
        "DELETE",
        `/zielobjekte/${id}`,
        undefined,
        reasonHeader(reason),
      ),
    zielobjektHistory: (id: string) =>
      request<ChangeEvent[]>("GET", `/zielobjekte/${id}/history`),
    restoreZielobjekt: (id: string, eventId: number, reason: string) =>
      request<Zielobjekt>("POST", `/zielobjekte/${id}/restore`, {
        eventId,
        reason,
      }),
    listBeziehungen: (vid: string) =>
      request<Beziehung[]>("GET", `/verbuende/${vid}/beziehungen`),
    createBeziehung: (
      vid: string,
      b: {
        quelleId: string;
        zielId: string;
        typ: string;
        beschreibung?: string;
      },
    ) => request<Beziehung>("POST", `/verbuende/${vid}/beziehungen`, b),
    deleteBeziehung: (id: string) =>
      request<void>("DELETE", `/beziehungen/${id}`),
    schutzbedarf: (vid: string) =>
      request<SchutzbedarfObjekt[]>("GET", `/verbuende/${vid}/schutzbedarf`),
    putSchutzbedarf: (id: string, v: SchutzbedarfInput) =>
      request<unknown>("PUT", `/zielobjekte/${id}/schutzbedarf`, v),
    restoreBeziehung: (id: string, reason = "") =>
      request<Beziehung>("POST", `/beziehungen/${id}/restore`, { reason }),
  };
}

export type Api = ReturnType<typeof createApi>;

export const VORGEHENSWEISEN: { value: Vorgehensweise; label: string }[] = [
  { value: "basis", label: "Basis-Absicherung" },
  { value: "standard", label: "Standard-Absicherung" },
  { value: "kern", label: "Kern-Absicherung" },
  { value: "keine", label: "Ohne IT-Grundschutz" },
];

/** Catalog types that need an IT-Grundschutz approach (BSI 200-2). */
export const BSI_KATALOGTYPEN = ["grundschutz++", "kompendium", "verinice"];

// Role concept (docs/rollen.md); the server enforces the same groups.
const hatRolle = (me: Me | undefined, rollen: string[]) =>
  !!me?.roles?.some((r) => rollen.includes(r));
/** Document: structure, implementation, evidence, risks. */
export const canWrite = (me?: Me) =>
  hatRolle(me, ["grc-admin", "isb", "editor", "berater"]);
/** Read the change log. */
export const canAudit = (me?: Me) =>
  hatRolle(me, ["grc-admin", "isb", "auditor"]);
/** Delete; tenant-wide rules (risk matrix, NIS2). */
export const canDelete = (me?: Me) => hatRolle(me, ["grc-admin", "isb"]);
/** Set up: imports, catalogue import, brandings. */
export const canVerwalten = (me?: Me) =>
  hatRolle(me, ["grc-admin", "isb", "berater"]);
/** Decide on the significance of incidents, record sent reports. */
export const canVorfallVerwalten = (me?: Me) =>
  hatRolle(me, ["grc-admin", "isb"]);
/** Approve accepted risks. */
export const canFreigeben = (me?: Me) => hatRolle(me, ["grc-admin", "isb"]);
/** Plan audits and choose checkpoints. */
export const canAuditPlanen = (me?: Me) =>
  hatRolle(me, ["grc-admin", "isb", "auditor", "berater"]);
/** Write comments and questions. */
export const canKommentieren = (me?: Me) =>
  hatRolle(me, ["grc-admin", "isb", "editor", "berater", "auditor"]);
/** Record audit results and findings. */
export const canAuditErgebnis = (me?: Me) =>
  hatRolle(me, ["grc-admin", "isb", "auditor"]);

export const ACTION_LABELS: Record<
  ChangeAction,
  { label: string; color: string }
> = {
  create: { label: "Angelegt", color: "green" },
  update: { label: "Geändert", color: "blue" },
  delete: { label: "Gelöscht", color: "red" },
  restore: { label: "Wiederhergestellt", color: "violet" },
};

export const FIELD_LABELS: Record<string, string> = {
  name: "Name",
  beschreibung: "Beschreibung",
  vorgehensweise: "Vorgehensweise",
  created_by: "Angelegt von",
  created_at: "Angelegt am",
  id: "ID",
  kuerzel: "Kürzel",
  anzahl: "Anzahl",
  verantwortlich: "Verantwortlich",
  attribute: "Attribute",
  typ: "Typ",
  quelle_id: "Quelle",
  ziel_id: "Ziel",
  verbund_id: "Informationsverbund",
  external_id: "Externe ID",
};

export const ENTITY_LABELS: Record<string, string> = {
  informationsverbund: "Informationsverbund",
  zielobjekt: "Zielobjekt",
  beziehung: "Beziehung",
  schutzbedarf: "Schutzbedarf",
  umsetzung: "Umsetzungsstand",
  modellierung_ausnahme: "Modellierungsausnahme",
  verbund_katalog: "Katalogzuordnung",
  risiko: "Risiko",
  risiko_objekt: "Risikoanalyse-Entscheidung",
  risiko_einstellung: "Risikomatrix",
  bia: "Business-Impact-Analyse",
  bcm_ressource: "BCM-Ressource",
  soa_eintrag: "SoA-Eintrag",
  tisax_bewertung: "TISAX-Bewertung",
  tisax_label: "TISAX-Label",
  netzplan_layout: "Netzplan-Layout",
  mandant_branding: "Branding",
  audit_vorhaben: "Audit",
  audit_pruefpunkt: "Audit-Prüfpunkt",
  verbund_berechtigung: "Zugriff auf Informationsverbund",
  kommentar: "Kommentar",
  branding: "Branding",
  nis2_betroffenheit: "NIS2-Betroffenheit",
  katalog: "Katalog",
  anforderung: "Anforderung",
  nachweis: "Nachweis",
  baustein_ausschluss: "Baustein-Entscheidung",
  verbund_weitergabe: "Weitergabe (Export, Vorlage)",
  verbund_stand: "Stand",
  vorfall: "Sicherheitsvorfall",
  vorfall_bezug: "Vorfall-Bezug",
  vorfall_meldung: "Vorfall-Meldung",
  api_token: "API-Token",
  webhook: "Webhook",
};
