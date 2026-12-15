import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import {
  Anchor,
  Badge,
  Button,
  Collapse,
  Group,
  Stack,
  Table,
  Text,
} from "@mantine/core";
import { notifications } from "@mantine/notifications";
import type { AuditZeitstempel, ZeitstempelStatus } from "../api";
import { useApi } from "../lib/context";
import { locale } from "../i18n";

const FARBE: Record<ZeitstempelStatus, string> = {
  bestaetigt: "green",
  archiviert: "gray",
  abweichung: "red",
  fehlt: "red",
  token_ungueltig: "red",
};

/** Host of the TSA URL, for a compact display. */
const host = (url: string) => {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
};

/**
 * RFC 3161 time stamps of the audit chain: the latest one next to the
 * integrity check, the list with downloads for an external check.
 */
export function AuditZeitstempelAbschnitt() {
  const { t } = useTranslation();
  const api = useApi();
  const [offen, setOffen] = useState(false);
  const q = useQuery({
    queryKey: ["audit-zeitstempel"],
    queryFn: api.auditZeitstempel,
  });
  const statusText: Record<ZeitstempelStatus, string> = {
    bestaetigt: t("bestätigt"),
    archiviert: t("archiviert"),
    abweichung: t("Kette weicht ab"),
    fehlt: t("Eintrag fehlt"),
    token_ungueltig: t("Zeitstempel ungültig"),
  };
  const zeit = (z: AuditZeitstempel) =>
    new Date(z.zeit).toLocaleString(locale(), {
      dateStyle: "medium",
      timeStyle: "short",
    });
  const laden = (z: AuditZeitstempel, teil: "stempel.tsr" | "daten.txt") =>
    api
      .auditZeitstempelLaden(z, teil)
      .catch((e: Error) =>
        notifications.show({ color: "red", message: e.message }),
      );

  if (!q.data) return null;
  const { aktiv, tsa, eintraege } = q.data;
  const letzter = eintraege[0];
  if (!aktiv && !letzter) return null;
  const problem = eintraege.some((z) => FARBE[z.status] === "red");

  return (
    <Stack gap={6}>
      <Group gap="sm" wrap="wrap">
        <Text size="sm" fw={600}>
          {t("Zeitstempel (RFC 3161)")}
        </Text>
        {letzter ? (
          <Text size="sm">
            {t("zuletzt {{zeit}} von {{tsa}}, Eintrag #{{id}}", {
              zeit: zeit(letzter),
              tsa: host(letzter.tsa),
              id: letzter.letzteId,
            })}
          </Text>
        ) : (
          <Text size="sm" c="dimmed">
            {t("noch keiner; {{tsa}} stempelt den nächsten Kettenstand", {
              tsa: host(tsa ?? ""),
            })}
          </Text>
        )}
        {letzter && (
          <Badge
            variant="light"
            color={problem ? "red" : FARBE[letzter.status]}
          >
            {problem ? t("Abweichung gefunden") : statusText[letzter.status]}
          </Badge>
        )}
        {!aktiv && (
          <Text size="sm" c="dimmed">
            {t("kein Zeitstempeldienst mehr eingerichtet")}
          </Text>
        )}
        {eintraege.length > 0 && (
          <Button
            variant="subtle"
            size="compact-sm"
            onClick={() => setOffen((o) => !o)}
            aria-expanded={offen}
          >
            {offen ? t("Zeitstempel ausblenden") : t("Alle Zeitstempel")}
          </Button>
        )}
      </Group>
      <Collapse expanded={offen}>
        <Stack gap={6}>
          <Text size="xs" c="dimmed" maw={720}>
            {t(
              "Unabhängig prüfbar: Antwort und Daten herunterladen, dann openssl ts -verify -in <Antwort> -data <Daten> -CAfile <Zertifikat der TSA>.",
            )}
          </Text>
          <Table fz="sm" verticalSpacing={4}>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t("Zeit")}</Table.Th>
                <Table.Th>{t("Kettenstand")}</Table.Th>
                <Table.Th>{t("Dienst")}</Table.Th>
                <Table.Th>{t("Status")}</Table.Th>
                <Table.Th>{t("Nachweis")}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {eintraege.map((z) => (
                <Table.Tr key={z.id}>
                  <Table.Td>{zeit(z)}</Table.Td>
                  <Table.Td>
                    {t("#{{id}}, {{anzahl}} Einträge", {
                      id: z.letzteId,
                      anzahl: z.anzahl,
                    })}
                  </Table.Td>
                  <Table.Td>{host(z.tsa)}</Table.Td>
                  <Table.Td>
                    <Badge variant="light" color={FARBE[z.status]}>
                      {statusText[z.status]}
                    </Badge>
                    {z.kette === "ungeprueft" && z.status === "bestaetigt" && (
                      <Text span size="xs" c="dimmed" ml={6}>
                        {t("Zertifikat nicht gegen CA geprüft")}
                      </Text>
                    )}
                  </Table.Td>
                  <Table.Td>
                    <Group gap="xs">
                      <Anchor
                        component="button"
                        size="sm"
                        onClick={() => void laden(z, "stempel.tsr")}
                      >
                        {t("Antwort")}
                      </Anchor>
                      <Anchor
                        component="button"
                        size="sm"
                        onClick={() => void laden(z, "daten.txt")}
                      >
                        {t("Daten")}
                      </Anchor>
                    </Group>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Stack>
      </Collapse>
    </Stack>
  );
}
