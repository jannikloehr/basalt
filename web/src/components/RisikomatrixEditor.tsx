import { useTranslation } from "react-i18next";
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Group,
  Select,
  SimpleGrid,
  Stack,
  Table,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import type { RisikoMatrix } from "../api";
import { useApi } from "../lib/context";
import { KATEGORIE_FARBE } from "../pages/verbund/RisikoPage";

const BSI: Omit<RisikoMatrix, "version" | "standard"> = {
  haeufigkeiten: ["selten", "mittel", "häufig", "sehr häufig"],
  auswirkungen: [
    "vernachlässigbar",
    "begrenzt",
    "beträchtlich",
    "existenzbedrohend",
  ],
  kategorien: ["gering", "mittel", "hoch", "sehr hoch"],
  zellen: [
    [1, 1, 1, 2],
    [1, 2, 2, 3],
    [1, 2, 3, 4],
    [1, 3, 4, 4],
  ],
  akzeptanzBis: 1,
};

/** Risk matrix of the tenant (BSI 200-3): labels, 4×4 cells and acceptance limit. */
export function RisikomatrixEditor({ schreibbar }: { schreibbar: boolean }) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["risikomatrix"], queryFn: api.risikomatrix });
  const [m, setM] = useState<RisikoMatrix | null>(null);
  useEffect(() => {
    if (q.data) setM(structuredClone(q.data));
  }, [q.data]);
  const save = useMutation({
    mutationFn: () => api.putRisikomatrix(m!),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["risikomatrix"] });
      qc.invalidateQueries({ queryKey: ["verbuende"] });
      notifications.show({
        color: "green",
        message: t("Risikomatrix gespeichert"),
      });
    },
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });
  if (!m) return null;
  const monoton = m.zellen.every((row, h) =>
    row.every(
      (c, a) =>
        (h === 0 || c >= m.zellen[h - 1][a]) && (a === 0 || c >= row[a - 1]),
    ),
  );
  const label = (
    key: "haeufigkeiten" | "auswirkungen" | "kategorien",
    i: number,
  ) => (
    <TextInput
      size="xs"
      aria-label={`${t({ haeufigkeiten: "Häufigkeit", auswirkungen: "Auswirkung", kategorien: "Risikokategorie" }[key])} ${i + 1}`}
      value={m[key][i]}
      readOnly={!schreibbar}
      maxLength={60}
      onChange={(e) => {
        const n = structuredClone(m);
        n[key][i] = e.currentTarget.value;
        setM(n);
      }}
    />
  );
  return (
    <Card>
      <Group justify="space-between" mb="xs">
        <Title order={3} size="h4">
          {t("Risikomatrix (BSI-Standard 200-3)")}
        </Title>
        <Text size="xs" c="dimmed">
          {m.standard ? "Standard des BSI" : `angepasst · Version ${m.version}`}
        </Text>
      </Group>
      <Text size="sm" c="dimmed" mb="md">
        {t(
          "Gilt für alle Informationsverbünde des Mandanten. Häufigkeit × Auswirkung ergibt die Risikokategorie; bis zur Akzeptanzgrenze gelten Risiken ohne weitere Behandlung als tragbar.",
        )}
      </Text>
      <Stack gap="sm">
        <Table withColumnBorders verticalSpacing={4} fz="xs">
          <Table.Thead>
            <Table.Tr>
              <Table.Th w={150}>{t("Häufigkeit \\ Auswirkung")}</Table.Th>
              {[0, 1, 2, 3].map((a) => (
                <Table.Th key={a}>{label("auswirkungen", a)}</Table.Th>
              ))}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {[3, 2, 1, 0].map((h) => (
              <Table.Tr key={h}>
                <Table.Td>{label("haeufigkeiten", h)}</Table.Td>
                {[0, 1, 2, 3].map((a) => {
                  const k = m.zellen[h][a];
                  return (
                    <Table.Td
                      key={a}
                      style={{
                        background: `var(--mantine-color-${KATEGORIE_FARBE[k]}-light)`,
                      }}
                    >
                      <Select
                        size="xs"
                        variant="unstyled"
                        aria-label={t("Risikokategorie für {{h}} × {{a}}", {
                          h: m.haeufigkeiten[h],
                          a: m.auswirkungen[a],
                        })}
                        readOnly={!schreibbar}
                        allowDeselect={false}
                        value={String(k)}
                        data={m.kategorien.map((l, i) => ({
                          value: String(i + 1),
                          label: l,
                        }))}
                        onChange={(v) => {
                          const n = structuredClone(m);
                          n.zellen[h][a] = Number(v);
                          setM(n);
                        }}
                      />
                    </Table.Td>
                  );
                })}
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
        <SimpleGrid cols={{ base: 2, md: 5 }}>
          {[0, 1, 2, 3].map((i) => (
            <Stack key={i} gap={2}>
              <Text size="xs" c="dimmed">
                {t("Kategorie")} {i + 1}
              </Text>
              {label("kategorien", i)}
            </Stack>
          ))}
          <Select
            label={t("Akzeptanzgrenze")}
            size="xs"
            readOnly={!schreibbar}
            allowDeselect={false}
            value={String(m.akzeptanzBis)}
            data={m.kategorien.map((l, i) => ({
              value: String(i + 1),
              label: `bis „${l}“`,
            }))}
            onChange={(v) => setM({ ...m, akzeptanzBis: Number(v) })}
          />
        </SimpleGrid>
        {!monoton && (
          <Alert color="red">
            {t(
              "Die Kategorie darf mit steigender Häufigkeit oder Auswirkung nicht sinken.",
            )}
          </Alert>
        )}
        {schreibbar && (
          <Group justify="space-between">
            <Button
              variant="subtle"
              size="xs"
              onClick={() => setM({ ...m, ...structuredClone(BSI) })}
            >
              {t("BSI-Standard wiederherstellen")}
            </Button>
            <Button
              size="xs"
              disabled={!monoton}
              loading={save.isPending}
              onClick={() => save.mutate()}
            >
              {t("Speichern")}
            </Button>
          </Group>
        )}
      </Stack>
    </Card>
  );
}
