import {
  Alert,
  Anchor,
  Badge,
  Card,
  Group,
  Loader,
  Stack,
  Table,
  Text,
  Title,
} from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { locale } from "../i18n";
import { StatusBadge } from "../lib/check";
import { useApi } from "../lib/context";
import { MODALVERB_COLOR } from "../lib/katalog";
import { Fehler } from "../components/Fehler";

/** Requirements assigned to me whose implementation is still open. */
export function AufgabenPage() {
  const { t } = useTranslation();
  const api = useApi();
  const q = useQuery({ queryKey: ["aufgaben"], queryFn: api.aufgaben });
  if (q.isLoading) return <Loader />;
  if (q.error) return <Fehler error={q.error} />;
  const liste = q.data ?? [];
  const verbuende = [
    ...new Map(liste.map((a) => [a.verbundId, a.verbund])).entries(),
  ];
  return (
    <Stack gap="lg">
      <div>
        <Title order={1} size="h2">
          {t("Meine Aufgaben")}
        </Title>
        <Text size="sm" c="dimmed">
          {t(
            "Anforderungen, deren Umsetzung du dokumentierst. Erledigt ist eine Aufgabe, sobald sie „umgesetzt“ oder „entbehrlich“ ist.",
          )}
        </Text>
      </div>
      {liste.length === 0 && (
        <Alert color="gray">
          {t("Dir sind derzeit keine offenen Anforderungen zugewiesen.")}
        </Alert>
      )}
      {verbuende.map(([vid, name]) => {
        const eigene = liste.filter((a) => a.verbundId === vid);
        return (
          <Card key={vid} p={0} component="section" aria-label={name}>
            <Group justify="space-between" px="lg" pt="md" pb="xs">
              <Title order={2} size="h4">
                {name}
              </Title>
              <Text size="sm" c="dimmed">
                {t("{{count}} offen", { count: eigene.length })}
              </Text>
            </Group>
            <Table fz="sm" verticalSpacing={6}>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>{t("Anforderung")}</Table.Th>
                  <Table.Th>{t("Zielobjekt")}</Table.Th>
                  <Table.Th>{t("Status")}</Table.Th>
                  <Table.Th>{t("Termin")}</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {eigene.map((a) => (
                  <Table.Tr key={a.anforderungId + (a.zielobjektId ?? "")}>
                    <Table.Td>
                      <Anchor
                        component={Link}
                        to="/verbuende/$id/check"
                        params={{ id: vid } as never}
                        search={
                          {
                            ziel: a.zielobjektId ?? "verbund",
                            anforderung: a.anforderungId,
                          } as never
                        }
                        fw={600}
                        size="sm"
                      >
                        <span className="kennung">{a.kennung}</span> {a.titel}
                      </Anchor>{" "}
                      <Badge
                        size="xs"
                        variant="light"
                        color={MODALVERB_COLOR[a.modalverb] ?? "gray"}
                      >
                        {a.modalverb}
                      </Badge>
                    </Table.Td>
                    <Table.Td>
                      {a.zielobjekt || t("Informationsverbund (übergreifend)")}
                    </Table.Td>
                    <Table.Td>
                      <StatusBadge status={a.status} />
                    </Table.Td>
                    <Table.Td>
                      {a.termin ? (
                        <Badge
                          color={a.ueberfaellig ? "red" : "gray"}
                          variant={a.ueberfaellig ? "filled" : "light"}
                        >
                          {new Date(a.termin).toLocaleDateString(locale())}
                        </Badge>
                      ) : (
                        <Text size="sm" c="dimmed">
                          –
                        </Text>
                      )}
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Card>
        );
      })}
    </Stack>
  );
}
