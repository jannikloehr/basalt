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
import { Link, useNavigate } from "@tanstack/react-router";
import { zeileOeffnet } from "../lib/a11y";
import { useTranslation } from "react-i18next";
import { locale } from "../i18n";
import { StatusBadge } from "../lib/check";
import type {
  Aufgabe,
  Rueckfrage,
  UmsetzungsStatus,
  VerfolgungsStatus,
} from "../api";
import { ErgebnisBadge, VerfolgungBadge } from "../components/Feststellungen";
import { useApi } from "../lib/context";
import { MODALVERB_COLOR } from "../lib/katalog";
import { Fehler } from "../components/Fehler";

/** Requirements assigned to me whose implementation is still open. */
export function AufgabenPage() {
  const { t } = useTranslation();
  const api = useApi();
  const navigate = useNavigate();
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
      <Rueckfragen />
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
                {eigene.map((a) =>
                  a.typ === "feststellung" ? (
                    <FeststellungZeile key={a.pruefpunktId} a={a} vid={vid} />
                  ) : (
                    <Table.Tr
                      key={a.anforderungId + (a.zielobjektId ?? "")}
                      {...zeileOeffnet(() =>
                        navigate({
                          to: "/verbuende/$id/check",
                          params: { id: vid },
                          search: {
                            ziel: a.zielobjektId ?? "verbund",
                            anforderung: a.anforderungId,
                          } as never,
                        }),
                      )}
                      tabIndex={-1}
                    >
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
                          onClick={(e) => e.stopPropagation()}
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
                        {a.zielobjekt ||
                          t("Informationsverbund (übergreifend)")}
                      </Table.Td>
                      <Table.Td>
                        <StatusBadge status={a.status as UmsetzungsStatus} />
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
                  ),
                )}
              </Table.Tbody>
            </Table>
          </Card>
        );
      })}
    </Stack>
  );
}

/** Open questions in which someone mentioned me (@username). */
function Rueckfragen() {
  const { t } = useTranslation();
  const api = useApi();
  const q = useQuery({ queryKey: ["rueckfragen"], queryFn: api.rueckfragen });
  const l = q.data ?? [];
  if (l.length === 0) return null;
  const ziel = (r: Rueckfrage) => {
    switch (r.objekt) {
      case "umsetzung":
        return {
          to: "/verbuende/$id/check",
          search: {
            ziel: r.zielobjektId ?? "verbund",
            anforderung: r.anforderungId,
          },
        };
      case "zielobjekt":
        return {
          to: "/verbuende/$id/struktur",
          search: { objekt: r.zielobjektId },
        };
      case "risiko":
        return {
          to: "/verbuende/$id/risiko",
          search: { risiko: r.risikoId ?? undefined },
        };
      case "pruefpunkt":
        return r.auditId
          ? {
              to: "/verbuende/$id/audits/$auditId",
              search: {},
              auditId: r.auditId,
            }
          : { to: "/verbuende/$id/audits", search: {} };
      default:
        // Comment on the Verbund itself: its comment section.
        return { to: "/verbuende/$id", search: {}, hash: "kommentare" };
    }
  };
  return (
    <Card component="section" aria-label={t("Rückfragen an mich")}>
      <Group justify="space-between" mb="xs">
        <Title order={2} size="h4">
          {t("Rückfragen an mich")}
        </Title>
        <Badge color="grape" variant="light">
          {l.length}
        </Badge>
      </Group>
      <Stack gap="sm">
        {l.map((r) => {
          const z = ziel(r);
          return (
            <div key={r.id}>
              <Anchor
                component={Link}
                to={z.to as never}
                params={{ id: r.verbundId, auditId: z.auditId } as never}
                search={z.search as never}
                hash={(z as { hash?: string }).hash}
                fw={600}
                size="sm"
              >
                {[r.kennung, r.titel || r.zielobjekt]
                  .filter(Boolean)
                  .join(" ") || t("Informationsverbund")}
              </Anchor>
              <Text size="xs" c="dimmed">
                {r.verbund}
                {r.zielobjekt && r.kennung ? ` · ${r.zielobjekt}` : ""} ·{" "}
                {r.autorName},{" "}
                {new Date(r.createdAt).toLocaleDateString(locale())}
              </Text>
              <Text size="sm" lineClamp={2} style={{ whiteSpace: "pre-wrap" }}>
                {r.text}
              </Text>
            </div>
          );
        })}
      </Stack>
    </Card>
  );
}

/** An audit finding assigned to me: opens the checkpoint in the audit. */
function FeststellungZeile({ a, vid }: { a: Aufgabe; vid: string }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const ziel = {
    to: "/verbuende/$id/audits/$auditId",
    params: { id: vid, auditId: a.auditId } as never,
    search: { punkt: a.pruefpunktId } as never,
  };
  return (
    <Table.Tr {...zeileOeffnet(() => navigate(ziel as never))} tabIndex={-1}>
      <Table.Td>
        <Anchor
          component={Link}
          {...(ziel as object)}
          fw={600}
          size="sm"
          onClick={(e: React.MouseEvent) => e.stopPropagation()}
        >
          <span className="kennung">{a.kennung}</span> {a.titel}
        </Anchor>{" "}
        {a.ergebnis && <ErgebnisBadge ergebnis={a.ergebnis} />}
        <Text size="xs" c="dimmed">
          {t("Feststellung aus „{{audit}}“", { audit: a.auditTitel })}
        </Text>
      </Table.Td>
      <Table.Td>
        {a.zielobjekt || t("Informationsverbund (übergreifend)")}
      </Table.Td>
      <Table.Td>
        <VerfolgungBadge status={a.status as VerfolgungsStatus} />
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
  );
}
