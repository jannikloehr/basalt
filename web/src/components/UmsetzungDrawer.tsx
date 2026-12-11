import { Kommentare } from "./Kommentare";
import { tServer } from "../i18n";
import { useTranslation } from "react-i18next";
import { Nachweise } from "./Nachweise";
import { ZuweisungsAuswahl } from "./Zuweisung";
import { useState } from "react";
import {
  Alert,
  Button,
  Card,
  Divider,
  Drawer,
  Group,
  Loader,
  SegmentedControl,
  SimpleGrid,
  Stack,
  Text,
  TextInput,
  Textarea,
} from "@mantine/core";
import { useMutation, useQuery } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import type {
  CheckEintrag,
  CheckZiel,
  Modellierung,
  UmsetzungsStatus,
} from "../api";
import { useApi } from "../lib/context";
import { AnforderungBadges, MODALVERB_COLOR } from "../lib/katalog";
import { GRUND_LABEL, STATUS } from "../lib/check";

interface Props {
  vid: string;
  ziel: CheckZiel | undefined;
  eintrag: CheckEintrag | null;
  modellierung: Modellierung;
  writable: boolean;
  onClose: () => void;
  onChanged: () => void;
}

export function UmsetzungDrawer(p: Props) {
  const a = p.eintrag
    ? p.modellierung.anforderungen[p.eintrag.anforderungId]
    : undefined;
  return (
    <Drawer
      opened={!!p.eintrag}
      onClose={p.onClose}
      position="right"
      size="xl"
      title={
        a && (
          <div>
            <Text ff="monospace" size="sm" c="dimmed">
              {a.kennung}
            </Text>
            <Text fw={700}>{a.titel}</Text>
          </div>
        )
      }
    >
      {p.eintrag && p.ziel && (
        <Body
          key={p.eintrag.anforderungId}
          {...p}
          eintrag={p.eintrag}
          ziel={p.ziel}
        />
      )}
    </Drawer>
  );
}

function Body({
  vid,
  ziel,
  eintrag,
  modellierung,
  writable,
  onClose,
  onChanged,
}: Props & { eintrag: CheckEintrag; ziel: CheckZiel }) {
  const { t } = useTranslation();
  const api = useApi();
  const key = `${ziel.zielobjektId ?? "verbund"}:${eintrag.anforderungId}`;
  const u = modellierung.umsetzung[key];
  const detail = useQuery({
    queryKey: ["anforderungen", eintrag.anforderungId],
    queryFn: () => api.anforderung(eintrag.anforderungId),
    staleTime: 300_000,
  });
  const [status, setStatus] = useState<UmsetzungsStatus>(u?.status ?? "offen");
  const [beschreibung, setBeschreibung] = useState(u?.beschreibung ?? "");
  const [verantwortlich, setVerantwortlich] = useState(u?.verantwortlich ?? "");
  const [termin, setTermin] = useState(u?.termin ?? "");
  const [geprueft, setGeprueft] = useState(u?.geprueftAm ?? "");
  const [begruendung, setBegruendung] = useState(u?.begruendung ?? "");
  const [ausschluss, setAusschluss] = useState("");

  const zuweisen = useMutation({
    mutationFn: (benutzer: string) =>
      api.zuweisen(vid, benutzer, [
        {
          zielobjektId: ziel.zielobjektId,
          anforderungId: eintrag.anforderungId,
        },
      ]),
    onSuccess: () => onChanged(),
  });

  const save = useMutation({
    mutationFn: () =>
      api.putUmsetzung(vid, {
        zielobjektId: ziel.zielobjektId,
        anforderungId: eintrag.anforderungId,
        status,
        beschreibung,
        verantwortlich,
        termin: termin || null,
        geprueftAm: geprueft || null,
        begruendung,
        version: u?.version ?? 0,
      }),
    onSuccess: () => {
      onChanged();
      notifications.show({
        color: "green",
        message: t("Umsetzung gespeichert"),
      });
      onClose();
    },
  });
  const exclude = useMutation({
    mutationFn: () =>
      eintrag.grund === "manuell" && eintrag.ausnahmeId
        ? api.deleteAusnahme(eintrag.ausnahmeId)
        : api
            .createAusnahme(vid, {
              zielobjektId: ziel.zielobjektId,
              anforderungId: eintrag.anforderungId,
              art: "ausgeschlossen",
              begruendung: ausschluss,
            })
            .then(() => undefined),
    onSuccess: () => {
      onChanged();
      onClose();
    },
  });

  const a = detail.data;
  return (
    <Stack>
      {detail.isLoading && <Loader size="sm" />}
      {a && (
        <>
          <AnforderungBadges a={a} />
          <Card
            withBorder
            p="md"
            radius="md"
            style={{
              borderLeft: `4px solid var(--mantine-color-${MODALVERB_COLOR[a.modalverb] ?? "gray"}-6)`,
            }}
          >
            <Text style={{ whiteSpace: "pre-wrap" }}>{a.text}</Text>
          </Card>
          {a.erlaeuterung && (
            <Text
              size="sm"
              c="dimmed"
              lineClamp={6}
              style={{ whiteSpace: "pre-wrap" }}
            >
              {a.erlaeuterung}
            </Text>
          )}
        </>
      )}
      <Text size="xs" c="dimmed">
        Zuordnung: {t(GRUND_LABEL[eintrag.grund])}
        {eintrag.kategorie && ` (${eintrag.kategorie})`}
      </Text>

      <Divider label={t("Umsetzung")} labelPosition="left" />
      {u?.updateHinweis && (
        <Alert color="orange" title={t("Bitte prüfen")}>
          {tServer(u.updateHinweis)}{" "}
          {t("Der Hinweis verschwindet, sobald du die Umsetzung speicherst.")}
        </Alert>
      )}
      <ZuweisungsAuswahl
        label={t("Zuständig – dokumentiert die Umsetzung")}
        value={u?.zugewiesenAn ?? ""}
        disabled={!writable || zuweisen.isPending}
        onChange={(b) => zuweisen.mutate(b)}
      />
      <SegmentedControl
        fullWidth
        value={status}
        onChange={(v) => setStatus(v as UmsetzungsStatus)}
        data={STATUS.map((s) => ({ value: s.value, label: s.label }))}
        disabled={!writable}
      />
      <Textarea
        label={t("Umsetzungsbeschreibung")}
        description={t(
          "Wie ist die Anforderung umgesetzt bzw. was fehlt noch?",
        )}
        autosize
        minRows={3}
        maxLength={10000}
        value={beschreibung}
        onChange={(e) => setBeschreibung(e.currentTarget.value)}
        readOnly={!writable}
      />
      <SimpleGrid cols={{ base: 1, sm: 3 }}>
        <TextInput
          label={t("Verantwortlich")}
          value={verantwortlich}
          maxLength={200}
          onChange={(e) => setVerantwortlich(e.currentTarget.value)}
          readOnly={!writable}
        />
        <TextInput
          label={t("Umsetzung bis")}
          type="date"
          value={termin}
          onChange={(e) => setTermin(e.currentTarget.value)}
          readOnly={!writable}
        />
        <TextInput
          label={t("Geprüft am")}
          type="date"
          value={geprueft}
          onChange={(e) => setGeprueft(e.currentTarget.value)}
          readOnly={!writable}
        />
      </SimpleGrid>
      <Textarea
        label={t("Begründung")}
        description={
          status === "entbehrlich"
            ? "Pflicht: warum ist die Anforderung entbehrlich?"
            : "optional"
        }
        required={status === "entbehrlich"}
        autosize
        minRows={2}
        maxLength={4000}
        value={begruendung}
        onChange={(e) => setBegruendung(e.currentTarget.value)}
        readOnly={!writable}
      />
      {save.error && <Alert color="red">{save.error.message}</Alert>}
      {writable && (
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>
            {t("Abbrechen")}
          </Button>
          <Button
            loading={save.isPending}
            disabled={status === "entbehrlich" && !begruendung.trim()}
            onClick={() => save.mutate()}
          >
            {t("Speichern")}
          </Button>
        </Group>
      )}

      {writable && (
        <>
          <Divider label={t("Modellierung")} labelPosition="left" mt="md" />
          {eintrag.grund === "manuell" ? (
            <Button
              variant="subtle"
              color="red"
              loading={exclude.isPending}
              onClick={() => exclude.mutate()}
            >
              {t("Manuelle Zuordnung entfernen")}
            </Button>
          ) : (
            <Stack gap="xs">
              <Text size="sm" c="dimmed">
                {t(
                  "Trifft die Anforderung auf dieses Zielobjekt grundsätzlich nicht zu, kann sie mit Begründung aus der Modellierung genommen werden (anders als „entbehrlich“, das eine Bewertung im Check ist).",
                )}
              </Text>
              <Group align="flex-end">
                <TextInput
                  style={{ flex: 1 }}
                  placeholder={t("Begründung für den Ausschluss")}
                  value={ausschluss}
                  onChange={(e) => setAusschluss(e.currentTarget.value)}
                />
                <Button
                  variant="light"
                  color="red"
                  disabled={!ausschluss.trim()}
                  loading={exclude.isPending}
                  onClick={() => exclude.mutate()}
                >
                  {t("Nicht anwendbar")}
                </Button>
              </Group>
            </Stack>
          )}
          {exclude.error && <Alert color="red">{exclude.error.message}</Alert>}
        </>
      )}
      <Divider />
      <Nachweise
        vid={vid}
        anforderungId={eintrag.anforderungId}
        zielobjektId={ziel.zielobjektId ?? null}
        writable={writable}
      />
      <Divider />
      <Kommentare
        vid={vid}
        ziel={{
          objekt: "umsetzung",
          zielobjektId: ziel.zielobjektId ?? null,
          anforderungId: eintrag.anforderungId,
        }}
      />
    </Stack>
  );
}
