import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Alert, Button, Group, List, Text } from "@mantine/core";
import { IconRefresh } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import { canWrite } from "../api";
import { useApi, useMe } from "../lib/context";
import { tServer } from "../i18n";

/** A newer version of the template this Verbund was built from: what it
 * adds (preview) and taking it over. Nothing is deleted or overwritten. */
export function VorlageAktualisierung({ vid }: { vid: string }) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const { data: me } = useMe();
  const q = useQuery({
    queryKey: ["verbuende", vid, "vorlage-aktualisierung"],
    queryFn: () => api.vorlageAktualisierung(vid),
    enabled: canWrite(me),
    staleTime: 5 * 60_000,
  });
  // The preview is a dry run of the import: only on request.
  const [zeigen, setZeigen] = useState(false);
  const p = useQuery({
    queryKey: ["verbuende", vid, "vorlage-aktualisierung", "vorschau"],
    queryFn: () => api.vorlageAktualisierung(vid, true),
    enabled: zeigen && canWrite(me) && !!q.data?.verfuegbar,
    staleTime: 60_000,
  });
  const uebernehmen = useMutation({
    mutationFn: (version: string) =>
      api.vorlageAktualisierungUebernehmen(vid, version),
    onSuccess: (r) => {
      void qc.invalidateQueries({ queryKey: ["verbuende", vid] });
      notifications.show({
        color: "green",
        message: t(
          "Vorlage {{v}} übernommen: {{n}} neue Zielobjekte, {{b}} Beziehungen, {{e}} Modellierungsentscheidungen",
          {
            v: r.versionNeu,
            n: r.vorschau?.neu ?? 0,
            b: r.vorschau?.beziehungen ?? 0,
            e: r.entscheidungen ?? 0,
          },
        ),
      });
    },
    onError: (e) => {
      // e.g. the template changed meanwhile: show the current preview.
      void qc.invalidateQueries({
        queryKey: ["verbuende", vid, "vorlage-aktualisierung"],
      });
      notifications.show({ color: "red", message: tServer(e.message) });
    },
  });
  const a = p.data?.verfuegbar ? p.data : q.data;
  if (!a?.verfuegbar) return null;
  const v = a.vorschau;
  const nichtsNeu =
    !!v && v.neu === 0 && v.beziehungen === 0 && !a.entscheidungen;
  return (
    <Alert
      color="blue"
      icon={<IconRefresh size={18} />}
      title={t("Neuere Version der Vorlage „{{t}}“", { t: a.titel })}
    >
      <Text size="sm">
        {t(
          "Dieser Verbund wurde aus Version {{alt}} angelegt; Version {{neu}} ist verfügbar.",
          { alt: a.versionHier || "–", neu: a.versionNeu },
        )}{" "}
        {v &&
          (nichtsNeu
            ? t("An der Struktur ändert sich nichts.")
            : t(
                "Übernehmen ergänzt {{n}} Zielobjekte, {{b}} Beziehungen und {{e}} Modellierungsentscheidungen; nichts wird gelöscht oder überschrieben.",
                { n: v.neu, b: v.beziehungen, e: a.entscheidungen ?? 0 },
              ))}
      </Text>
      {v && v.warnungen.length > 0 && (
        <List size="xs" mt={4}>
          {v.warnungen.slice(0, 5).map((w, i) => (
            <List.Item key={i}>{w}</List.Item>
          ))}
        </List>
      )}
      {!v && (
        <Group mt="xs">
          <Button
            size="xs"
            variant="light"
            loading={p.isFetching}
            onClick={() => setZeigen(true)}
          >
            {t("Vorschau anzeigen")}
          </Button>
        </Group>
      )}
      {v && (
        <Group mt="xs">
          <Button
            size="xs"
            loading={uebernehmen.isPending}
            onClick={() => uebernehmen.mutate(a.versionNeu ?? "")}
          >
            {nichtsNeu
              ? t("Als aktuell markieren")
              : t("Neue Inhalte übernehmen")}
          </Button>
        </Group>
      )}
    </Alert>
  );
}
