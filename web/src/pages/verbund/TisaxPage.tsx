import { useTranslation } from "react-i18next";
import { useState } from "react";
import {
  Alert,
  Badge,
  Button,
  Card,
  Drawer,
  Group,
  Loader,
  SegmentedControl,
  SimpleGrid,
  Stack,
  Table,
  Text,
  Textarea,
  Title,
  Tooltip,
} from "@mantine/core";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import { canWrite, type Tisax, type TisaxKontrolle } from "../../api";
import { useApi, useMe } from "../../lib/context";
import { SOA_STATUS } from "./SoaPage";
import { useVerbundId } from "./VerbundLayout";
import { zeileOeffnet } from "../../lib/a11y";
import { Fehler } from "../../components/Fehler";
import { TisaxLabelKarte } from "../../components/TisaxLabelKarte";

const farbe = (rg: number | null, ziel: number) =>
  rg === null
    ? "gray"
    : rg >= ziel
      ? "green"
      : rg >= ziel - 1
        ? "yellow"
        : "red";

export function TisaxPage() {
  const { t } = useTranslation();
  const vid = useVerbundId();
  const api = useApi();
  const { data: me } = useMe();
  const [offen, setOffen] = useState<TisaxKontrolle | null>(null);
  const [filter, setFilter] = useState("alle");
  const q = useQuery({
    queryKey: ["verbuende", vid, "tisax"],
    queryFn: () => api.tisax(vid),
  });
  if (q.isLoading) return <Loader />;
  if (q.error) return <Fehler error={q.error} />;
  const d = q.data!;
  const labelKarte = (
    <TisaxLabelKarte
      vid={vid}
      label={d.label}
      zielNamen={d.zielNamen}
      writable={canWrite(me)}
    />
  );
  if (!d.katalog) {
    return (
      <Stack>
        {labelKarte}
        <Alert color="gray" title={t("Kein VDA-ISA-Katalog zugeordnet")}>
          {t(
            "Importiere den lizenzierten ISA-Fragebogen (Excel) unter Import → Eigene Bausteine / Kataloge mit dem Typ „tisax“ und wähle ihn im IT-Grundschutz-Check unter „Kataloge wählen“ für diesen Informationsverbund aus.",
          )}
        </Alert>
      </Stack>
    );
  }
  const s = d.statistik;
  const rows = d.kontrollen.filter((k) =>
    filter === "alle"
      ? true
      : filter === "unter"
        ? k.reifegrad === null || k.reifegrad < d.ziel
        : k.reifegrad === null && k.vorschlag !== null,
  );
  const kapitel = [...new Set(rows.map((k) => k.kapitel))];
  return (
    <Stack>
      <div>
        <Title order={2} size="h3">
          {t("TISAX – VDA Information Security Assessment")}
        </Title>
        <Text size="sm" c="dimmed" maw={800}>
          {t("Reifegrad 0–5 je Kontrolle aus „")}
          {d.katalog.titel}
          {t("“, Ziel")} {d.ziel}{" "}
          {t(
            "(etabliert). Vorschläge stammen aus dem IT-Grundschutz-Check über die ISO-27001-Verweise des ISA und die BSI-Zuordnung ISO 27001 → Grundschutz++.",
          )}
        </Text>
      </div>
      {labelKarte}
      <SimpleGrid cols={{ base: 2, md: 4 }}>
        {[
          ["Ziel erreicht", s.erreicht ?? 0, "green"],
          ["unter Ziel", s.abweichung ?? 0, "red"],
          ["nicht bewertet", s.offen ?? 0, "gray"],
          ["mit Vorschlag", s.mit_vorschlag ?? 0, "blue"],
        ].map(([l, n, c]) => (
          <Card key={l as string} p="sm">
            <Text size="sm" c="dimmed">
              {t(l as string)}
            </Text>
            <Text fz={26} fw={700} c={c as string}>
              {n}
            </Text>
          </Card>
        ))}
      </SimpleGrid>
      <SegmentedControl
        w="fit-content"
        value={filter}
        onChange={setFilter}
        data={[
          { value: "alle", label: t("Alle") },
          { value: "unter", label: t("Unter Ziel / offen") },
          { value: "vorschlag", label: t("Offen mit Vorschlag") },
        ]}
      />
      {kapitel.map((kap) => (
        <Card key={kap} p={0}>
          <Text fw={700} p="sm">
            {kap}
          </Text>
          <Table highlightOnHover fz="sm" verticalSpacing={6}>
            <Table.Tbody>
              {rows
                .filter((k) => k.kapitel === kap)
                .map((k) => (
                  <Table.Tr
                    key={k.anforderungId}
                    {...zeileOeffnet(() => setOffen(k))}
                  >
                    <Table.Td w={80} ff="monospace">
                      {k.kennung}
                    </Table.Td>
                    <Table.Td>{k.titel}</Table.Td>
                    <Table.Td w={170}>
                      <Badge
                        color={farbe(k.reifegrad, d.ziel)}
                        variant={k.reifegrad === null ? "outline" : "filled"}
                      >
                        {k.reifegrad === null
                          ? "nicht bewertet"
                          : `${k.reifegrad} ${d.reifegrade[k.reifegrad]}`}
                      </Badge>
                    </Table.Td>
                    <Table.Td w={170}>
                      {k.vorschlag !== null && (
                        <Tooltip
                          label={`Grundschutz: ${SOA_STATUS[k.vorschlagBasis]?.label} (${k.grundlage} Anforderungen, ISO ${k.iso.join(", ")})`}
                        >
                          <Text size="xs" c="dimmed">
                            {t("Vorschlag")} {k.vorschlag}
                          </Text>
                        </Tooltip>
                      )}
                    </Table.Td>
                  </Table.Tr>
                ))}
            </Table.Tbody>
          </Table>
        </Card>
      ))}
      {offen && (
        <TisaxDrawer
          k={offen}
          d={d}
          edit={canWrite(me)}
          onClose={() => setOffen(null)}
        />
      )}
    </Stack>
  );
}

function TisaxDrawer({
  k,
  d,
  edit,
  onClose,
}: {
  k: TisaxKontrolle;
  d: Tisax;
  edit: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const vid = useVerbundId();
  const qc = useQueryClient();
  const [rg, setRg] = useState<number | null>(k.reifegrad);
  const [bem, setBem] = useState(k.bemerkung);
  const save = useMutation({
    mutationFn: () => api.putTisax(vid, k.anforderungId, rg, bem, k.version),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["verbuende", vid, "tisax"] });
      onClose();
    },
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });
  return (
    <Drawer
      opened
      onClose={onClose}
      position="right"
      size="lg"
      title={
        <Text fw={700}>
          {k.kennung} {k.titel}
        </Text>
      }
    >
      <Stack>
        <Text size="sm" fw={500}>
          {t("Reifegrad")}
        </Text>
        <SimpleGrid cols={3} spacing="xs">
          {d.reifegrade.map((n, i) => (
            <Button
              key={i}
              variant={rg === i ? "filled" : "light"}
              color={farbe(i, d.ziel)}
              disabled={!edit}
              onClick={() => setRg(i)}
            >
              {i} {n}
            </Button>
          ))}
        </SimpleGrid>
        {k.vorschlag !== null && (
          <Alert color="blue" variant="light">
            {t("Vorschlag aus dem IT-Grundschutz-Check:")} <b>{k.vorschlag}</b>{" "}
            – {k.grundlage} {t("modellierte Anforderungen zu ISO 27001")}{" "}
            {k.iso.join(", ")} {t("sind insgesamt „")}
            {SOA_STATUS[k.vorschlagBasis]?.label}“.
            {edit && (
              <Button
                size="compact-xs"
                ml="sm"
                variant="subtle"
                onClick={() => setRg(k.vorschlag)}
              >
                {t("übernehmen")}
              </Button>
            )}
          </Alert>
        )}
        {k.vorschlag === null && k.iso.length > 0 && (
          <Text size="xs" c="dimmed">
            ISO 27001: {k.iso.join(", ")}{" "}
            {t("– im Grundschutz-Check noch nicht bewertet.")}
          </Text>
        )}
        <Textarea
          label={t("Bemerkung / Nachweis")}
          autosize
          minRows={3}
          maxLength={4000}
          value={bem}
          readOnly={!edit}
          onChange={(e) => setBem(e.currentTarget.value)}
        />
        {edit && (
          <Group justify="space-between">
            <Button variant="subtle" color="gray" onClick={() => setRg(null)}>
              {t("Bewertung zurücksetzen")}
            </Button>
            <Button loading={save.isPending} onClick={() => save.mutate()}>
              {t("Speichern")}
            </Button>
          </Group>
        )}
      </Stack>
    </Drawer>
  );
}
