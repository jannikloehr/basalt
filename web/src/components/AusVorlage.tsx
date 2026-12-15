import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Alert,
  Badge,
  Button,
  Checkbox,
  FileButton,
  Group,
  List,
  Select,
  Stack,
  Text,
  TextInput,
} from "@mantine/core";
import {
  IconAlertTriangle,
  IconInfoCircle,
  IconUpload,
} from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import {
  canVerwalten,
  type ArchivImportErgebnis,
  type VorlageInput,
} from "../api";
import { useApi, useMe } from "../lib/context";
import { Fehler } from "./Fehler";

/**
 * New Verbund from a Verbund of any tenant the person works in
 * (Musterverbund). Only the methodical frame is copied by default.
 */
export function AusVorlage({
  onAngelegt,
}: {
  onAngelegt: (id: string, name: string) => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const { data: me } = useMe();
  const qc = useQueryClient();
  const {
    data: quellen,
    error,
    isLoading,
  } = useQuery({
    queryKey: ["vorlagen", me?.tenantId],
    queryFn: api.vorlagenQuellen,
  });
  const [quelle, setQuelle] = useState<string | null>(null);
  const [name, setName] = useState("");
  const [schutzbedarf, setSchutzbedarf] = useState(false);
  const [details, setDetails] = useState(false);
  const [vorschau, setVorschau] = useState<ArchivImportErgebnis | null>(null);
  const [importiert, setImportiert] = useState<string | null>(null);

  // Industries of the offered templates; a choice narrows the list.
  const branchen = useMemo(() => {
    const b = new Set<string>();
    for (const m of quellen?.mitgeliefert ?? [])
      if (m.vorlage.branche) b.add(m.vorlage.branche);
    for (const q of quellen?.mandanten ?? [])
      for (const v of q.verbuende)
        if (v.vorlage?.branche) b.add(v.vorlage.branche);
    return [...b].sort((x, y) => x.localeCompare(y, "de"));
  }, [quellen]);
  const [branche, setBranche] = useState<string | null>(null);
  const optionen = useMemo(() => {
    const passt = (m?: { branche?: string }) =>
      !branche || m?.branche === branche;
    const gruppen = [];
    if (quellen?.mitgeliefert.some((m) => passt(m.vorlage)))
      gruppen.push({
        group: t("Mitgeliefert"),
        items: quellen.mitgeliefert.filter((m) => passt(m.vorlage)).map((m) => ({
          value: `mit|${m.schluessel}`,
          label:
            (m.vorlage.version
              ? `${m.vorlage.titel} (${m.vorlage.version})`
              : m.vorlage.titel) +
            (m.vorlage.branche ? ` · ${m.vorlage.branche}` : ""),
        })),
      });
    for (const q of quellen?.mandanten ?? []) {
      const items = q.verbuende
        .filter((v) => passt(v.vorlage ?? undefined) && (!branche || v.vorlage))
        .map((v) => ({
          value: `${q.mandant}|${v.id}`,
          label: v.vorlage
            ? `★ ${v.vorlage.titel} – ${v.name}` +
              (v.vorlage.branche ? ` · ${v.vorlage.branche}` : "")
            : v.name,
        }));
      if (items.length) gruppen.push({ group: q.mandantName, items });
    }
    return gruppen;
  }, [quellen, t, branche]);
  const [mandant, verbundId] = (quelle ?? "|").split("|");
  const mitgeliefert = mandant === "mit";
  const fremd = !!quelle && !mitgeliefert && mandant !== me?.tenantId;
  const meta = mitgeliefert
    ? quellen?.mitgeliefert.find((m) => m.schluessel === verbundId)?.vorlage
    : quellen?.mandanten
        .find((q) => q.mandant === mandant)
        ?.verbuende.find((v) => v.id === verbundId)?.vorlage;
  const eingabe = (probelauf: boolean): VorlageInput => ({
    mitgeliefert: mitgeliefert ? verbundId : undefined,
    quelleMandant: mitgeliefert ? undefined : mandant,
    quelleVerbundId: mitgeliefert ? undefined : verbundId,
    name: name.trim(),
    schutzbedarf,
    details,
    probelauf,
  });
  const importieren = useMutation({
    mutationFn: (f: File) => api.importArchiv(f, false),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["vorlagen"] });
      qc.invalidateQueries({ queryKey: ["verbuende"] });
      setImportiert(r.vorlage ? r.name : "");
    },
  });
  const pruefen = useMutation({
    mutationFn: () => api.ausVorlage(eingabe(true)),
    onSuccess: setVorschau,
  });
  const anlegen = useMutation({
    mutationFn: () => api.ausVorlage(eingabe(false)),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["verbuende"] });
      qc.invalidateQueries({ queryKey: ["kataloge"] });
      if (r.verbundId) onAngelegt(r.verbundId, r.name);
    },
  });
  const zuruecksetzen = () => setVorschau(null);
  const navigate = useNavigate();
  // A template of the current tenant can be corrected right here: details
  // are edited in the Stammdaten, a marking set by mistake is removed (the
  // Verbund itself stays).
  const eigeneVorlage =
    !!meta && !mitgeliefert && mandant === me?.tenantId && canVerwalten(me);
  const kennzeichnungEntfernen = useMutation({
    mutationFn: () => api.deleteVorlage(verbundId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["vorlagen"] });
      qc.invalidateQueries({ queryKey: ["verbuende"] });
      setQuelle(null);
      zuruecksetzen();
    },
  });

  if (error) return <Fehler error={error} />;

  return (
    <Stack>
      <Text size="sm" c="dimmed">
        {t(
          "Übernimmt den methodischen Rahmen eines bestehenden Verbunds – auch aus einem anderen Mandanten, in dem du arbeitest: Zielobjekte, Beziehungen, Kataloge, Modellierung und Baustein-Entscheidungen.",
        )}
      </Text>
      <Select
        label={t("Branche")}
        placeholder={t("alle Branchen")}
        clearable
        data={branchen}
        value={branche}
        onChange={setBranche}
        hidden={branchen.length === 0}
      />
      <Select
        label={t("Vorlage")}
        placeholder={t("Informationsverbund wählen")}
        data={optionen}
        value={quelle}
        onChange={(v) => (setQuelle(v), zuruecksetzen())}
        searchable
        required
      />
      {meta && (
        <Alert variant="light" color="teal" title={meta.titel}>
          <Text size="sm">
            {[
              meta.herausgeber,
              meta.version && `${t("Version")} ${meta.version}`,
            ]
              .filter(Boolean)
              .join(" · ")}
          </Text>
          {meta.quelle && (
            <Text size="sm" c="dimmed">
              {meta.quelle}
            </Text>
          )}
          {meta.hinweis && <Text size="sm">{meta.hinweis}</Text>}
          {eigeneVorlage && (
            <Group gap="xs" mt="xs">
              <Button
                size="xs"
                variant="light"
                onClick={() =>
                  navigate({
                    to: "/verbuende/$id/stammdaten",
                    params: { id: verbundId },
                  })
                }
              >
                {t("Angaben bearbeiten")}
              </Button>
              <Button
                size="xs"
                variant="subtle"
                color="red"
                loading={kennzeichnungEntfernen.isPending}
                onClick={() =>
                  window.confirm(
                    t(
                      "Kennzeichnung als Vorlage entfernen? Der Informationsverbund selbst bleibt unverändert erhalten.",
                    ),
                  ) && kennzeichnungEntfernen.mutate()
                }
              >
                {t("Kennzeichnung entfernen")}
              </Button>
            </Group>
          )}
          {kennzeichnungEntfernen.error && (
            <Text size="xs" c="red">
              {kennzeichnungEntfernen.error.message}
            </Text>
          )}
        </Alert>
      )}
      {!isLoading && optionen.length === 0 && (
        <Text c="dimmed" size="sm">
          {t(
            "Es gibt keinen Informationsverbund, den du vollständig lesen darfst und als Vorlage nutzen könntest.",
          )}
        </Text>
      )}
      {canVerwalten(me) && (
        <Group gap="xs">
          <FileButton
            accept=".json,application/json"
            onChange={(f) => f && importieren.mutate(f)}
          >
            {(props) => (
              <Button
                {...props}
                size="xs"
                variant="subtle"
                leftSection={<IconUpload size={14} />}
                loading={importieren.isPending}
              >
                {t("Vorlage importieren (JSON)")}
              </Button>
            )}
          </FileButton>
          {importieren.error && (
            <Text size="xs" c="red">
              {importieren.error.message}
            </Text>
          )}
          {importiert !== null && (
            <Text size="xs" c={importiert ? "teal" : "orange"}>
              {importiert
                ? t("„{{name}}“ als Vorlage importiert.", { name: importiert })
                : t(
                    "Importiert, aber die Datei enthält keinen Vorlagen-Block – als normaler Verbund angelegt.",
                  )}
            </Text>
          )}
        </Group>
      )}
      <TextInput
        label={t("Name des neuen Verbunds")}
        value={name}
        onChange={(e) => (setName(e.currentTarget.value), zuruecksetzen())}
        maxLength={200}
        required
      />
      <Alert
        variant="light"
        icon={<IconInfoCircle />}
        title={t("Nicht übernommen")}
      >
        <Text size="sm">
          {t(
            "Umsetzungsstand, Risikoanalyse, Verantwortliche und Kennungen aus Fremdsystemen bleiben in der Vorlage. Der neue Verbund ist zunächst nur für dich sichtbar – gib ihn unter „Zugriff“ frei.",
          )}
        </Text>
      </Alert>
      {!mitgeliefert && (
        <>
          <Checkbox
            label={t("Schutzbedarf mit Begründungen übernehmen")}
            checked={schutzbedarf}
            onChange={(e) => (
              setSchutzbedarf(e.currentTarget.checked),
              zuruecksetzen()
            )}
          />
          <Checkbox
            label={t(
              "Beschreibungen, Detailangaben und Begründungen übernehmen",
            )}
            description={t(
              "Können Angaben über den Kunden der Vorlage enthalten, etwa Standorte oder Dienstleister. Ohne diese Option tragen Modellierungsentscheidungen den Hinweis, die Begründung zu prüfen.",
            )}
            checked={details}
            onChange={(e) => (
              setDetails(e.currentTarget.checked),
              zuruecksetzen()
            )}
          />
        </>
      )}
      {fremd && (schutzbedarf || details) && (
        <Alert color="yellow" icon={<IconAlertTriangle />}>
          {t(
            "Die Vorlage stammt aus einem anderen Mandanten. Übernimm nur Angaben, die du dort weitergeben darfst.",
          )}
        </Alert>
      )}
      {pruefen.error && <Alert color="red">{pruefen.error.message}</Alert>}
      {anlegen.error && <Alert color="red">{anlegen.error.message}</Alert>}
      {vorschau && (
        <Stack gap="xs">
          <Text size="sm">
            {t(
              "{{objekte}} Zielobjekte, {{beziehungen}} Beziehungen, {{schutzbedarf}} Schutzbedarfe, {{bausteine}} Baustein-Entscheidungen, {{ausnahmen}} Modellierungsausnahmen",
              {
                objekte: vorschau.zaehler.objekte ?? 0,
                beziehungen: vorschau.zaehler.beziehungen ?? 0,
                schutzbedarf: vorschau.zaehler.schutzbedarf ?? 0,
                bausteine: vorschau.zaehler.bausteinAusschluesse ?? 0,
                ausnahmen: vorschau.zaehler.ausnahmen ?? 0,
              },
            )}
          </Text>
          <Group gap={4}>
            {vorschau.kataloge.map((k) => (
              <Badge key={k} variant="light">
                {k}
              </Badge>
            ))}
          </Group>
          {vorschau.warnungen.length > 0 && (
            <Alert
              color="yellow"
              icon={<IconAlertTriangle />}
              title={t("Hinweise")}
            >
              <List size="sm">
                {vorschau.warnungen.map((w) => (
                  <List.Item key={w}>{w}</List.Item>
                ))}
              </List>
            </Alert>
          )}
        </Stack>
      )}
      <Group justify="flex-end">
        {!vorschau ? (
          <Button
            disabled={!quelle || !name.trim()}
            loading={pruefen.isPending}
            onClick={() => pruefen.mutate()}
          >
            {t("Vorschau")}
          </Button>
        ) : (
          <Button loading={anlegen.isPending} onClick={() => anlegen.mutate()}>
            {t("Anlegen")}
          </Button>
        )}
      </Group>
    </Stack>
  );
}
