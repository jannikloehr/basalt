import { useTranslation } from "react-i18next";
import { useMemo, useState } from "react";
import {
  ActionIcon,
  Anchor,
  Badge,
  Button,
  Group,
  Paper,
  Stack,
  Text,
  Textarea,
  Title,
} from "@mantine/core";
import { IconCheck, IconMessageCircle, IconTrash } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  canDelete,
  canKommentieren,
  type Kommentar,
  type KommentarZiel,
} from "../api";
import { useApi, useMe } from "../lib/context";
import { locale } from "../i18n";
import { Fehler } from "./Fehler";

const schluessel = (z: KommentarZiel) =>
  [
    z.objekt,
    z.zielobjektId ?? "",
    z.anforderungId ?? "",
    z.risikoId ?? "",
    z.pruefpunktId ?? "",
  ].join("|");

/** Open comments per object of a Verbund, e.g. for counts in lists. */
export function useOffeneKommentare(vid: string) {
  const api = useApi();
  const q = useQuery({
    queryKey: ["verbuende", vid, "kommentare", "offen"],
    queryFn: () => api.offeneKommentare(vid),
    staleTime: 30_000,
  });
  return useMemo(() => {
    const m = new Map<string, number>();
    for (const o of q.data ?? []) m.set(schluessel(o), o.anzahl);
    return (z: KommentarZiel) => m.get(schluessel(z)) ?? 0;
  }, [q.data]);
}

/** Small badge with the number of open comments. */
export function KommentarBadge({ anzahl }: { anzahl: number }) {
  const { t } = useTranslation();
  if (!anzahl) return null;
  return (
    <Badge
      size="xs"
      variant="light"
      color="grape"
      leftSection={<IconMessageCircle size={10} />}
      title={t("{{n}} offene Kommentare", { n: anzahl })}
    >
      {anzahl}
    </Badge>
  );
}

/** Comments and questions on one object, with replies and resolving. */
export function Kommentare({
  vid,
  ziel,
}: {
  vid: string;
  ziel: KommentarZiel;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const { data: me } = useMe();
  const key = ["verbuende", vid, "kommentare", schluessel(ziel)];
  const q = useQuery({
    queryKey: key,
    queryFn: () => api.kommentare(vid, ziel),
  });
  const [text, setText] = useState("");
  const [antwort, setAntwort] = useState<Record<string, string>>({});
  const [erledigteZeigen, setErledigteZeigen] = useState(false);
  const fertig = () => {
    qc.invalidateQueries({ queryKey: key });
    qc.invalidateQueries({
      queryKey: ["verbuende", vid, "kommentare", "offen"],
    });
    qc.invalidateQueries({ queryKey: ["rueckfragen"] });
  };
  const neu = useMutation({
    mutationFn: (v: { text: string; antwortAuf?: string }) =>
      api.kommentieren(vid, { ...ziel, ...v }),
    onSuccess: (_, v) => {
      if (v.antwortAuf) setAntwort((a) => ({ ...a, [v.antwortAuf!]: "" }));
      else setText("");
      fertig();
    },
  });
  const erledigt = useMutation({
    mutationFn: (v: { id: string; erledigt: boolean }) =>
      api.kommentarErledigt(v.id, v.erledigt),
    onSuccess: fertig,
  });
  const loeschen = useMutation({
    mutationFn: api.kommentarLoeschen,
    onSuccess: fertig,
  });

  const alle = q.data ?? [];
  const wurzeln = alle.filter((k) => !k.antwortAuf);
  const antworten = (id: string) => alle.filter((k) => k.antwortAuf === id);
  const offen = wurzeln.filter((k) => !k.erledigt);
  const erledigte = wurzeln.filter((k) => k.erledigt);
  const schreiben = canKommentieren(me);
  const darfLoeschen = (k: Kommentar) =>
    k.autor === me?.username || canDelete(me);

  const eintrag = (k: Kommentar) => (
    <div>
      <Group justify="space-between" gap="xs" wrap="nowrap">
        <Text size="xs" c="dimmed">
          <Text span fw={600} c="var(--mantine-color-text)">
            {k.autorName || k.autor}
          </Text>{" "}
          ·{" "}
          {new Date(k.createdAt).toLocaleString(locale(), {
            dateStyle: "short",
            timeStyle: "short",
          })}
        </Text>
        {darfLoeschen(k) && (
          <ActionIcon
            size="sm"
            variant="subtle"
            color="gray"
            aria-label={t("Kommentar löschen")}
            onClick={() => loeschen.mutate(k.id)}
          >
            <IconTrash size={14} />
          </ActionIcon>
        )}
      </Group>
      <Text
        size="sm"
        style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}
      >
        {k.text}
      </Text>
    </div>
  );

  const faden = (k: Kommentar) => (
    <Paper
      key={k.id}
      withBorder
      p="sm"
      radius="md"
      opacity={k.erledigt ? 0.75 : 1}
    >
      <Stack gap="xs">
        {eintrag(k)}
        {antworten(k.id).map((a) => (
          <div
            key={a.id}
            style={{
              borderLeft: "3px solid var(--mantine-color-default-border)",
              paddingLeft: 10,
            }}
          >
            {eintrag(a)}
          </div>
        ))}
        {k.erledigt ? (
          <Group gap="xs">
            <Badge
              size="sm"
              color="green"
              variant="light"
              leftSection={<IconCheck size={12} />}
            >
              {t("erledigt von {{wer}}", { wer: k.erledigtVon })}
            </Badge>
            {schreiben && (
              <Anchor
                size="xs"
                component="button"
                onClick={() => erledigt.mutate({ id: k.id, erledigt: false })}
              >
                {t("wieder öffnen")}
              </Anchor>
            )}
          </Group>
        ) : (
          schreiben && (
            <Group gap="xs" align="flex-end" wrap="nowrap">
              <Textarea
                aria-label={t("Antwort")}
                placeholder={t("Antworten …")}
                autosize
                minRows={1}
                maxLength={4000}
                style={{ flex: 1 }}
                value={antwort[k.id] ?? ""}
                onChange={(e) => {
                  const v = e.currentTarget.value;
                  setAntwort((a) => ({ ...a, [k.id]: v }));
                }}
              />
              <Button
                size="xs"
                variant="light"
                disabled={!antwort[k.id]?.trim()}
                loading={neu.isPending && neu.variables?.antwortAuf === k.id}
                onClick={() =>
                  neu.mutate({ text: antwort[k.id], antwortAuf: k.id })
                }
              >
                {t("Antworten")}
              </Button>
              <Button
                size="xs"
                variant="subtle"
                color="green"
                leftSection={<IconCheck size={14} />}
                onClick={() => erledigt.mutate({ id: k.id, erledigt: true })}
              >
                {t("Erledigt")}
              </Button>
            </Group>
          )
        )}
      </Stack>
    </Paper>
  );

  return (
    <Stack gap="sm">
      <Group gap="xs">
        <Title order={3} size="h5">
          {t("Kommentare und Rückfragen")}
        </Title>
        <KommentarBadge anzahl={offen.length} />
      </Group>
      {q.error && <Fehler kompakt error={q.error} />}
      {offen.map(faden)}
      {offen.length === 0 && !q.isLoading && (
        <Text size="sm" c="dimmed">
          {t("Keine offenen Kommentare.")}
        </Text>
      )}
      {erledigte.length > 0 && (
        <Anchor
          size="xs"
          component="button"
          onClick={() => setErledigteZeigen((x) => !x)}
        >
          {erledigteZeigen
            ? t("Erledigte ausblenden")
            : t("{{n}} erledigte anzeigen", { n: erledigte.length })}
        </Anchor>
      )}
      {erledigteZeigen && erledigte.map(faden)}
      {schreiben && (
        <Stack gap={6}>
          <Textarea
            label={t("Neuer Kommentar")}
            description={t(
              "Mit @benutzername fragst du jemanden direkt; die Rückfrage erscheint unter „Meine Aufgaben“.",
            )}
            autosize
            minRows={2}
            maxLength={4000}
            value={text}
            onChange={(e) => setText(e.currentTarget.value)}
          />
          {neu.error && <Fehler kompakt error={neu.error} />}
          <Group justify="flex-end">
            <Button
              size="xs"
              disabled={!text.trim()}
              loading={neu.isPending && !neu.variables?.antwortAuf}
              onClick={() => neu.mutate({ text })}
            >
              {t("Kommentieren")}
            </Button>
          </Group>
        </Stack>
      )}
    </Stack>
  );
}
