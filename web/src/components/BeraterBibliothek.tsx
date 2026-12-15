import { useTranslation } from "react-i18next";
import {
  Badge,
  Button,
  Card,
  Group,
  Stack,
  Table,
  Text,
  Title,
} from "@mantine/core";
import { IconBooks } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import { useApi } from "../lib/context";
import { Fehler } from "./Fehler";

/** Own catalogs of the person's other tenants (where they are ISB or
 * administration), copied into the selected tenant: maintain once, use
 * for every customer. Hidden when there is nothing to offer. */
export function BeraterBibliothek() {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["kataloge", "bibliothek"],
    queryFn: api.katalogBibliothek,
  });
  const kopieren = useMutation({
    mutationFn: (x: { quelleMandant: string; katalogId: string }) =>
      api.katalogAusMandant(x.quelleMandant, x.katalogId),
    onSuccess: (k) => {
      void qc.invalidateQueries({ queryKey: ["kataloge"] });
      void qc.invalidateQueries({ queryKey: ["gefaehrdungen"] });
      notifications.show({
        color: "green",
        message:
          t("Katalog {{k}} übernommen", { k: k.titel }) +
          (k.zuordnungen > 0
            ? " – " + t("{{n}} Zuordnungen übernommen", { n: k.zuordnungen })
            : "") +
          (k.zuordnungenOhneZiel > 0
            ? " – " +
              t(
                "{{n}} Zuordnungen zu Katalogen, die es hier nicht gibt, nicht übernommen",
                { n: k.zuordnungenOhneZiel },
              )
            : ""),
      });
    },
  });
  if (q.error) return <Fehler kompakt error={q.error} />;
  if (!q.data || !q.data.some((m) => m.kataloge.length > 0)) return null;
  return (
    <Card mb="md">
      <Stack gap="sm">
        <Group gap="xs">
          <IconBooks size={20} aria-hidden />
          <Title order={2} size="h4">
            {t("Aus der Berater-Bibliothek")}
          </Title>
        </Group>
        <Text size="sm" c="dimmed">
          {t(
            "Eigene Kataloge aus deinen anderen Mandanten, in denen du ISB oder Administration bist – einmal pflegen, bei jedem Kunden nutzen. Übernommen wird eine unabhängige Kopie mit Anforderungen und eigenen Gefährdungen; der Quell-Mandant wird hier nicht genannt. Titel und Texte werden unverändert kopiert: Prüfe vorher, ob sie Angaben über einen anderen Kunden enthalten.",
          )}
        </Text>
        <Table.ScrollContainer minWidth={560}>
          <Table verticalSpacing={6}>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t("Katalog")}</Table.Th>
                <Table.Th>{t("Mandant")}</Table.Th>
                <Table.Th>{t("Umfang")}</Table.Th>
                <Table.Th />
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {q.data.flatMap((m) =>
                m.kataloge.map((k) => (
                  <Table.Tr key={k.id}>
                    <Table.Td>
                      <Text size="sm" fw={500}>
                        {k.titel}
                      </Text>
                      <Text size="xs" c="dimmed">
                        {k.kuerzel} · {t("Version")} {k.version}
                      </Text>
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm">{m.mandantName}</Text>
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm">
                        {t("{{n}} Anforderungen", { n: k.anforderungen })}
                        {k.gefaehrdungen > 0 &&
                          `, ${t("{{n}} Gefährdungen", { n: k.gefaehrdungen })}`}
                      </Text>
                    </Table.Td>
                    <Table.Td>
                      {k.vorhanden ? (
                        <Badge color="gray" variant="light">
                          {t("bereits vorhanden")}
                        </Badge>
                      ) : (
                        <Group gap="xs" wrap="nowrap">
                          {k.neuer && (
                            <Badge color="blue" variant="light">
                              {t("neuere Version (hier: {{v}})", {
                                v: k.hierVersionen.join(", "),
                              })}
                            </Badge>
                          )}
                          <Button
                            size="xs"
                            variant="light"
                            loading={
                              kopieren.isPending &&
                              kopieren.variables?.katalogId === k.id
                            }
                            onClick={() =>
                              kopieren.mutate({
                                quelleMandant: m.mandant,
                                katalogId: k.id,
                              })
                            }
                          >
                            {t("Übernehmen")}
                          </Button>
                        </Group>
                      )}
                    </Table.Td>
                  </Table.Tr>
                )),
              )}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        {kopieren.error && <Fehler kompakt error={kopieren.error} />}
      </Stack>
    </Card>
  );
}
