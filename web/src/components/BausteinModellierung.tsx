import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Badge,
  Button,
  Group,
  Modal,
  Stack,
  Table,
  Text,
  Textarea,
  Tooltip,
} from "@mantine/core";
import { IconArrowBackUp, IconBan } from "@tabler/icons-react";
import { useMutation } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import type { CheckZiel, Modellierung } from "../api";
import { useApi } from "../lib/context";
import { locale, tServer } from "../i18n";

/** Baustein of a Kompendium requirement id: "OPS.3.2.A1" → "OPS.3.2". */
export function bausteinVon(kennung: string): string {
  return /^(.+)\.A\d+$/.exec(kennung)?.[1] ?? "";
}

/** Apply to every Informationsverbund (BSI 200-2); never "not relevant". */
const PFLICHT = ["ISMS.1", "ORP.1", "ORP.2", "ORP.3", "ORP.4", "ORP.5"];

interface Zeile {
  baustein: string;
  titel: string;
  anzahl: number;
  umgesetzt: number;
  begruendung?: string;
}

/** Modelling on Baustein level (BSI 200-2 Kap. 8.3): which Bausteine apply
 * to the target object (or the Verbund) and which were excluded as not
 * relevant – with one justification for the whole Baustein. */
export function BausteinModellierung({
  vid,
  ziel,
  m,
  writable,
  onChanged,
}: {
  vid: string;
  ziel: CheckZiel;
  m: Modellierung;
  writable: boolean;
  onChanged: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const [ausschliessen, setAusschliessen] = useState<Zeile | null>(null);
  const [begruendung, setBegruendung] = useState("");

  const titelVon = (b: string) =>
    (m.bausteinTitel?.[b] ?? "").replace(
      new RegExp(`^${b.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}\\s+`),
      "",
    );
  const angewendet = new Map<string, Zeile>();
  for (const e of ziel.eintraege) {
    if (e.grund === "manuell") continue;
    const b = bausteinVon(m.anforderungen[e.anforderungId]?.kennung ?? "");
    if (!b) continue;
    const z = angewendet.get(b) ?? {
      baustein: b,
      titel: titelVon(b),
      anzahl: 0,
      umgesetzt: 0,
    };
    z.anzahl++;
    if (e.status === "ja" || e.status === "entbehrlich") z.umgesetzt++;
    angewendet.set(b, z);
  }
  // Decisions are stored per Baustein and shown even when no requirement of
  // the Baustein is currently in scope.
  const ausgeschlossen = new Map<string, Zeile>();
  for (const d of ziel.bausteinAusschluesse ?? []) {
    ausgeschlossen.set(d.baustein, {
      baustein: d.baustein,
      titel: titelVon(d.baustein),
      anzahl: ziel.ausgeschlossen.filter((a) => a.baustein === d.baustein)
        .length,
      umgesetzt: 0,
      begruendung: `${d.begruendung} (${d.von}, ${new Date(d.am).toLocaleDateString(locale())})`,
    });
  }
  const sortiert = (x: Map<string, Zeile>) =>
    [...x.values()].sort((a, b) =>
      a.baustein.localeCompare(b.baustein, "de", { numeric: true }),
    );

  const aendern = useMutation({
    mutationFn: (a: {
      baustein: string;
      aufheben?: boolean;
      begruendung?: string;
    }) =>
      api.bausteinAusschluss(vid, { zielobjektId: ziel.zielobjektId, ...a }),
    onSuccess: (r, a) => {
      notifications.show({
        color: "green",
        message: a.aufheben
          ? t("Baustein {{b}} wieder aufgenommen", { b: a.baustein })
          : t(
              "Baustein {{b}} als nicht relevant ausgeschlossen ({{n}} Anforderungen)",
              { b: a.baustein, n: r.anforderungen },
            ),
      });
      setAusschliessen(null);
      setBegruendung("");
      onChanged();
    },
    onError: (e) =>
      notifications.show({
        color: "red",
        message: tServer((e as Error).message),
      }),
  });

  if (angewendet.size === 0 && ausgeschlossen.size === 0) return null;
  return (
    <details className="hinweis-klappe">
      <summary>
        <Text span size="sm" fw={600}>
          {t("Modellierung: {{n}} Bausteine angewendet", {
            n: angewendet.size,
          })}
          {ausgeschlossen.size > 0 &&
            ` · ${t("{{n}} nicht relevant", { n: ausgeschlossen.size })}`}
        </Text>
      </summary>
      <Text size="xs" c="dimmed" mt={6} mb={6}>
        {t(
          "Nach BSI 200-2 wird jeder Baustein auf Relevanz geprüft. Trifft einer nicht zu, schließe ihn mit Begründung aus – die Begründung erscheint im Check und in den Reports.",
        )}
      </Text>
      <Table fz="sm" verticalSpacing={4}>
        <Table.Tbody>
          {sortiert(angewendet).map((z) => (
            <Table.Tr key={z.baustein}>
              <Table.Td w={110}>
                <Badge variant="light" tt="none">
                  {z.baustein}
                </Badge>
              </Table.Td>
              <Table.Td>{z.titel}</Table.Td>
              <Table.Td w={140} c="dimmed">
                {t("{{u}} von {{n}} erledigt", { u: z.umgesetzt, n: z.anzahl })}
              </Table.Td>
              <Table.Td w={150} ta="right">
                {writable && !PFLICHT.includes(z.baustein) && (
                  <Button
                    size="compact-xs"
                    variant="subtle"
                    color="gray"
                    leftSection={<IconBan size={14} />}
                    onClick={() => setAusschliessen(z)}
                  >
                    {t("nicht relevant")}
                  </Button>
                )}
              </Table.Td>
            </Table.Tr>
          ))}
          {sortiert(ausgeschlossen).map((z) => (
            <Table.Tr key={z.baustein} opacity={0.75}>
              <Table.Td>
                <Badge
                  variant="outline"
                  color="gray"
                  tt="none"
                  td="line-through"
                >
                  {z.baustein}
                </Badge>
              </Table.Td>
              <Table.Td>
                <Text size="sm">{z.titel}</Text>
                <Text size="xs" c="dimmed">
                  {z.begruendung}
                </Text>
              </Table.Td>
              <Table.Td c="dimmed">{t("nicht relevant")}</Table.Td>
              <Table.Td ta="right">
                {writable && (
                  <Tooltip label={t("Baustein wieder anwenden")}>
                    <Button
                      size="compact-xs"
                      variant="subtle"
                      leftSection={<IconArrowBackUp size={14} />}
                      loading={aendern.isPending}
                      onClick={() =>
                        aendern.mutate({ baustein: z.baustein, aufheben: true })
                      }
                    >
                      {t("aufnehmen")}
                    </Button>
                  </Tooltip>
                )}
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
      <Modal
        opened={!!ausschliessen}
        onClose={() => setAusschliessen(null)}
        title={t("Baustein {{b}} nicht relevant", {
          b: ausschliessen?.baustein ?? "",
        })}
      >
        <Stack>
          <Text size="sm">
            {t(
              "Alle {{n}} Anforderungen dieses Bausteins werden für dieses Ziel ausgeschlossen – auch solche, die später hinzukommen (etwa bei höherem Schutzbedarf oder nach einem Katalog-Update). Warum trifft der Baustein nicht zu?",
              { n: ausschliessen?.anzahl ?? 0 },
            )}
          </Text>
          <Textarea
            label={t("Begründung")}
            required
            autosize
            minRows={3}
            maxLength={4000}
            value={begruendung}
            onChange={(e) => setBegruendung(e.currentTarget.value)}
            data-autofocus
          />
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setAusschliessen(null)}>
              {t("Abbrechen")}
            </Button>
            <Button
              disabled={!begruendung.trim()}
              loading={aendern.isPending}
              onClick={() =>
                ausschliessen &&
                aendern.mutate({
                  baustein: ausschliessen.baustein,
                  begruendung: begruendung.trim(),
                })
              }
            >
              {t("Ausschließen")}
            </Button>
          </Group>
        </Stack>
      </Modal>
    </details>
  );
}
