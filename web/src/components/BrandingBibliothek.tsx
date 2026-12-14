import { useTranslation } from "react-i18next";
import { Button, Group, Stack, Table, Text, Title } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useApi } from "../lib/context";
import { Fehler } from "./Fehler";

/** Brandings of the person's other tenants (where they are ISB or
 * administration), e.g. the consultancy's own corporate design, to copy
 * into this tenant. Hidden when there is nothing to offer. */
export function BrandingBibliothek() {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["kataloge", "bibliothek"],
    queryFn: api.katalogBibliothek,
  });
  const kopieren = useMutation({
    mutationFn: (x: { quelleMandant: string; brandingId: string }) =>
      api.brandingAusMandant(x.quelleMandant, x.brandingId),
    onSuccess: (b) => {
      void qc.invalidateQueries({ queryKey: ["brandings"] });
      void qc.invalidateQueries({ queryKey: ["kataloge", "bibliothek"] });
      notifications.show({
        color: "green",
        message: t("Branding „{{n}}“ übernommen", { n: b.name }),
      });
    },
  });
  if (q.error) return <Fehler kompakt error={q.error} />;
  const zeilen = (q.data ?? []).flatMap((m) =>
    m.brandings.map((b) => ({
      ...b,
      mandant: m.mandant,
      mandantName: m.mandantName,
    })),
  );
  if (zeilen.length === 0) return null;
  return (
    <Stack gap="xs" mt="lg">
      <Title order={3} size="h5">
        {t("Aus deinen anderen Mandanten")}
      </Title>
      <Text size="sm" c="dimmed">
        {t(
          "Brandings aus Mandanten, in denen du ISB oder Administration bist, z. B. das Erscheinungsbild deiner Beratung. Übernommen wird eine unabhängige Kopie mit Logo.",
        )}
      </Text>
      <Table verticalSpacing={6}>
        <Table.Tbody>
          {zeilen.map((b) => (
            <Table.Tr key={b.id}>
              <Table.Td>
                <Group gap="xs" wrap="nowrap">
                  <span
                    aria-hidden
                    style={{
                      width: 12,
                      height: 12,
                      background: b.primaerfarbe,
                      display: "inline-block",
                    }}
                  />
                  <Text size="sm">{b.name}</Text>
                </Group>
              </Table.Td>
              <Table.Td>
                <Text size="sm" c="dimmed">
                  {b.mandantName}
                </Text>
              </Table.Td>
              <Table.Td ta="right">
                {b.vorhanden ? (
                  <Text size="sm" c="dimmed">
                    {t("bereits vorhanden")}
                  </Text>
                ) : (
                  <Button
                    size="xs"
                    variant="light"
                    loading={
                      kopieren.isPending &&
                      kopieren.variables?.brandingId === b.id
                    }
                    onClick={() =>
                      kopieren.mutate({
                        quelleMandant: b.mandant,
                        brandingId: b.id,
                      })
                    }
                  >
                    {t("Übernehmen")}
                  </Button>
                )}
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
      {kopieren.error && <Fehler kompakt error={kopieren.error} />}
    </Stack>
  );
}
