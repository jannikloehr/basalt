import { useState } from "react";
import {
  Alert,
  Anchor,
  Badge,
  Card,
  Grid,
  Group,
  Loader,
  SegmentedControl,
  SimpleGrid,
  Stack,
  Table,
  Text,
  Title,
} from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import {
  canAudit,
  ENTITY_LABELS,
  type CheckStatistik,
  type Cockpit,
} from "../api";
import { locale } from "../i18n";
import { STATUS, umsetzungsgrad } from "../lib/check";
import { useApi, useMe } from "../lib/context";
import { Fehler } from "../components/Fehler";

// Order and colours of the status segments (same as in the check).
const SEGMENTE: { key: keyof CheckStatistik; status: string; farbe: string }[] =
  [
    { key: "ja", status: "ja", farbe: "var(--mantine-color-green-8)" },
    {
      key: "entbehrlich",
      status: "entbehrlich",
      farbe: "var(--mantine-color-blue-7)",
    },
    {
      key: "teilweise",
      status: "teilweise",
      farbe: "var(--mantine-color-yellow-6)",
    },
    { key: "nein", status: "nein", farbe: "var(--mantine-color-red-7)" },
    {
      key: "offen",
      status: "offen",
      farbe: "var(--mantine-color-default-border)",
    },
  ];

/** Stacked bar of the implementation status, with the numbers as its name. */
function Verteilung({ s }: { s: CheckStatistik }) {
  const { t } = useTranslation();
  const label = SEGMENTE.map(
    (x) =>
      `${t(STATUS.find((y) => y.value === x.status)?.label ?? x.status)}: ${s[x.key]}`,
  ).join(", ");
  return (
    <div className="verteilung" role="img" aria-label={label} title={label}>
      {SEGMENTE.map((x) =>
        s[x.key] > 0 ? (
          <span
            key={x.key}
            style={{ flexGrow: s[x.key], background: x.farbe }}
          />
        ) : null,
      )}
    </div>
  );
}

function Legende() {
  const { t } = useTranslation();
  return (
    <Group gap="md" aria-hidden="true">
      {SEGMENTE.map((x) => (
        <Group key={x.key} gap={6}>
          <span className="legende-punkt" style={{ background: x.farbe }} />
          <Text size="xs" c="dimmed">
            {t(STATUS.find((y) => y.value === x.status)?.label ?? x.status)}
          </Text>
        </Group>
      ))}
    </Group>
  );
}

/** Radar of the degree of implementation per area; table as alternative. */
function Netz({ bereiche }: { bereiche: Cockpit["bereiche"] }) {
  const { t } = useTranslation();
  const [ansicht, setAnsicht] = useState("netz");
  const n = bereiche.length;
  const r = 110,
    cx = 170,
    cy = 140;
  const punkt = (i: number, f: number) => {
    const w = (Math.PI * 2 * i) / n - Math.PI / 2;
    return [cx + Math.cos(w) * r * f, cy + Math.sin(w) * r * f];
  };
  const grad = bereiche.map((b) => umsetzungsgrad(b.check) / 100);
  return (
    <Stack gap="xs">
      <SegmentedControl
        size="xs"
        w="fit-content"
        value={ansicht}
        onChange={setAnsicht}
        data={[
          { value: "netz", label: t("Netzdiagramm") },
          { value: "tabelle", label: t("Als Tabelle") },
        ]}
      />
      {ansicht === "netz" && n >= 3 ? (
        <svg
          viewBox="0 0 340 280"
          width="100%"
          style={{ maxWidth: 520 }}
          role="img"
          aria-label={t(
            "Umsetzungsgrad je Bereich als Netzdiagramm; Werte in der Tabellenansicht",
          )}
        >
          {[0.25, 0.5, 0.75, 1].map((f) => (
            <polygon
              key={f}
              points={bereiche.map((_, i) => punkt(i, f).join(",")).join(" ")}
              fill="none"
              stroke="var(--mantine-color-default-border)"
            />
          ))}
          {bereiche.map((b, i) => {
            const [x, y] = punkt(i, 1);
            const [lx, ly] = punkt(i, 1.16);
            return (
              <g key={b.key}>
                <line
                  x1={cx}
                  y1={cy}
                  x2={x}
                  y2={y}
                  stroke="var(--mantine-color-default-border)"
                />
                <text
                  x={lx}
                  y={ly}
                  fontSize="10"
                  textAnchor={
                    lx < cx - 5 ? "end" : lx > cx + 5 ? "start" : "middle"
                  }
                  dominantBaseline="middle"
                  fill="var(--mantine-color-text)"
                >
                  {b.key}
                </text>
              </g>
            );
          })}
          <polygon
            points={grad
              .map((g, i) => punkt(i, Math.max(g, 0.02)).join(","))
              .join(" ")}
            fill="color-mix(in srgb, var(--mantine-color-brand-6) 22%, transparent)"
            stroke="var(--mantine-color-brand-6)"
            strokeWidth="2"
          />
        </svg>
      ) : (
        <Table fz="sm" verticalSpacing={4}>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t("Bereich")}</Table.Th>
              <Table.Th ta="right">{t("Anforderungen")}</Table.Th>
              <Table.Th ta="right">{t("Umsetzungsgrad")}</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {bereiche.map((b) => (
              <Table.Tr key={b.key}>
                <Table.Td>
                  {b.key} {b.titel && b.titel !== b.key ? `– ${b.titel}` : ""}
                </Table.Td>
                <Table.Td ta="right">
                  {b.check.gesamt.toLocaleString(locale())}
                </Table.Td>
                <Table.Td ta="right">{umsetzungsgrad(b.check)} %</Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}
    </Stack>
  );
}

function Abschnitt({
  titel,
  mehr,
  children,
}: {
  titel: string;
  mehr?: { to: string; label: string };
  children: React.ReactNode;
}) {
  return (
    <Card component="section">
      <Group justify="space-between" mb="sm">
        <Title order={2} size="h4">
          {titel}
        </Title>
        {mehr && (
          <Anchor component={Link} to={mehr.to} size="sm">
            {mehr.label}
          </Anchor>
        )}
      </Group>
      {children}
    </Card>
  );
}

export function CockpitPage() {
  const { t } = useTranslation();
  const api = useApi();
  const { data: me } = useMe();
  const q = useQuery({ queryKey: ["cockpit"], queryFn: api.cockpit });
  const aufgaben = useQuery({ queryKey: ["aufgaben"], queryFn: api.aufgaben });
  const audit = useQuery({
    queryKey: ["audit", "cockpit"],
    queryFn: () => api.audit({ limit: 8 }),
    enabled: canAudit(me),
  });
  if (q.isLoading) return <Loader />;
  if (q.error) return <Fehler error={q.error} />;
  const c = q.data!;
  const kennzahlen: [string, string, string | undefined][] = [
    [t("Informationsverbünde"), String(c.verbuende.length), undefined],
    [
      t("Umsetzungsgrad"),
      `${umsetzungsgrad(c.gesamt)} %`,
      t("{{n}} Anforderungen bewertet von {{gesamt}}", {
        n: (c.gesamt.gesamt - c.gesamt.offen).toLocaleString(locale()),
        gesamt: c.gesamt.gesamt.toLocaleString(locale()),
      }),
    ],
    [
      t("Risiken über der Akzeptanzgrenze"),
      String(c.risikenOffen),
      t("ohne Behandlung"),
    ],
    [
      t("Überfällige Maßnahmen"),
      String(c.ueberfaellig),
      t("Termin überschritten"),
    ],
  ];
  return (
    <Stack gap="lg">
      <div>
        <Title order={1} size="h2">
          {t("Cockpit")}
        </Title>
        <Text size="sm" c="dimmed">
          {t(
            "Stand der Informationssicherheit über alle Informationsverbünde dieses Mandanten.",
          )}
        </Text>
      </div>
      {c.abgeschnitten && (
        <Alert color="yellow">
          {t("Es werden die ersten 50 Informationsverbünde ausgewertet.")}
        </Alert>
      )}
      {c.verbuende.length === 0 ? (
        <Alert color="gray" title={t("Noch keine Informationsverbünde")}>
          <Anchor component={Link} to="/verbuende">
            {t("Ersten Informationsverbund anlegen")}
          </Anchor>
        </Alert>
      ) : (
        <>
          <Card
            padding={0}
            component="section"
            aria-label={t("Kennzahlen")}
            style={{ overflow: "hidden" }}
          >
            <SimpleGrid
              cols={{ base: 1, xs: 2, lg: 4 }}
              spacing={0}
              className="bestand"
            >
              {kennzahlen.map(([label, wert, hinweis], i) => (
                <div key={label} className="bestand-zelle">
                  <Text
                    fz={28}
                    fw={700}
                    lh={1.1}
                    c={(i === 2 || i === 3) && wert !== "0" ? "red" : undefined}
                  >
                    {wert}
                  </Text>
                  <Text size="sm">{label}</Text>
                  {hinweis && (
                    <Text size="xs" c="dimmed">
                      {hinweis}
                    </Text>
                  )}
                </div>
              ))}
            </SimpleGrid>
          </Card>

          <Grid gap="lg">
            <Grid.Col span={{ base: 12, lg: 7 }}>
              <Abschnitt
                titel={t("Umsetzung je Informationsverbund")}
                mehr={{ to: "/verbuende", label: t("Alle Verbünde") }}
              >
                <Stack gap="sm">
                  {c.verbuende.map((v) => (
                    <div key={v.id}>
                      <Group justify="space-between" gap="xs" wrap="nowrap">
                        <Anchor
                          component={Link}
                          to="/verbuende/$id"
                          params={{ id: v.id } as never}
                          size="sm"
                          fw={600}
                          lineClamp={1}
                        >
                          {v.name}
                        </Anchor>
                        <Group gap={6} wrap="nowrap">
                          {v.risikenOffen > 0 && (
                            <Badge color="red" variant="light" size="sm">
                              {t("{{count}} Risiken offen", {
                                count: v.risikenOffen,
                              })}
                            </Badge>
                          )}
                          {v.ueberfaellig > 0 && (
                            <Badge color="orange" variant="light" size="sm">
                              {t("{{count}} überfällig", {
                                count: v.ueberfaellig,
                              })}
                            </Badge>
                          )}
                          <Text size="sm" fw={600} w={48} ta="right">
                            {umsetzungsgrad(v.check)} %
                          </Text>
                        </Group>
                      </Group>
                      <Verteilung s={v.check} />
                    </div>
                  ))}
                  <Legende />
                </Stack>
              </Abschnitt>
            </Grid.Col>
            <Grid.Col span={{ base: 12, lg: 5 }}>
              <Abschnitt titel={t("Fällige Maßnahmen")}>
                {c.faellig.length === 0 ? (
                  <Text size="sm" c="dimmed">
                    {t(
                      "Keine offenen Maßnahmen mit Termin. Termine setzt du im IT-Grundschutz-Check.",
                    )}
                  </Text>
                ) : (
                  <Stack gap={6}>
                    {c.faellig.slice(0, 8).map((m) => (
                      <Group
                        key={m.verbundId + m.kennung + m.zielobjekt}
                        justify="space-between"
                        wrap="nowrap"
                        align="flex-start"
                        className="faellig-zeile"
                      >
                        <div style={{ minWidth: 0 }}>
                          <Anchor
                            component={Link}
                            to="/verbuende/$id/check"
                            params={{ id: m.verbundId } as never}
                            size="sm"
                            fw={600}
                            lineClamp={1}
                          >
                            <span className="kennung">{m.kennung}</span>{" "}
                            {m.titel}
                          </Anchor>
                          <Text size="xs" c="dimmed" lineClamp={1}>
                            {m.verbund} ·{" "}
                            {m.zielobjekt === m.verbund
                              ? t("übergreifend")
                              : m.zielobjekt}
                            {m.verantwortlich ? ` · ${m.verantwortlich}` : ""}
                          </Text>
                        </div>
                        <Badge
                          color={m.ueberfaellig ? "red" : "gray"}
                          variant={m.ueberfaellig ? "filled" : "light"}
                          style={{ flexShrink: 0 }}
                        >
                          {new Date(m.termin).toLocaleDateString(locale())}
                        </Badge>
                      </Group>
                    ))}
                    {c.faellig.length > 8 && (
                      <Text size="xs" c="dimmed">
                        {t("… und {{count}} weitere mit Termin", {
                          count: c.faellig.length - 8,
                        })}
                      </Text>
                    )}
                  </Stack>
                )}
              </Abschnitt>
            </Grid.Col>

            {(aufgaben.data ?? []).length > 0 && (
              <Grid.Col span={12}>
                <Abschnitt
                  titel={t("Meine Aufgaben")}
                  mehr={{ to: "/aufgaben", label: t("Alle anzeigen") }}
                >
                  <Stack gap={6}>
                    {(aufgaben.data ?? []).slice(0, 5).map((a) => (
                      <Group
                        key={a.anforderungId + (a.zielobjektId ?? "")}
                        justify="space-between"
                        wrap="nowrap"
                      >
                        <div style={{ minWidth: 0 }}>
                          <Anchor
                            component={Link}
                            to="/verbuende/$id/check"
                            params={{ id: a.verbundId } as never}
                            search={
                              {
                                ziel: a.zielobjektId ?? "verbund",
                                anforderung: a.anforderungId,
                              } as never
                            }
                            size="sm"
                            fw={600}
                            lineClamp={1}
                          >
                            <span className="kennung">{a.kennung}</span>{" "}
                            {a.titel}
                          </Anchor>
                          <Text size="xs" c="dimmed" lineClamp={1}>
                            {a.verbund} · {a.zielobjekt || t("übergreifend")}
                          </Text>
                        </div>
                        {a.termin && (
                          <Badge
                            color={a.ueberfaellig ? "red" : "gray"}
                            variant={a.ueberfaellig ? "filled" : "light"}
                            style={{ flexShrink: 0 }}
                          >
                            {new Date(a.termin).toLocaleDateString(locale())}
                          </Badge>
                        )}
                      </Group>
                    ))}
                  </Stack>
                </Abschnitt>
              </Grid.Col>
            )}
            {c.freigaben.length > 0 && (
              <Grid.Col span={12}>
                <Abschnitt titel={t("Ausstehende Freigaben")}>
                  <Stack gap={6}>
                    {c.freigaben.map((f) => (
                      <Group
                        key={f.risikoId}
                        justify="space-between"
                        wrap="nowrap"
                      >
                        <div style={{ minWidth: 0 }}>
                          <Anchor
                            component={Link}
                            to="/verbuende/$id/risiko"
                            params={{ id: f.verbundId } as never}
                            size="sm"
                            fw={600}
                            lineClamp={1}
                          >
                            {t("Risikoübernahme")}:{" "}
                            <span className="kennung">{f.gefaehrdung}</span>{" "}
                            {f.titel}
                          </Anchor>
                          <Text size="xs" c="dimmed">
                            {f.verbund} ·{" "}
                            {t("von {{wer}} seit {{wann}}", {
                              wer: f.beantragtVon,
                              wann: new Date(f.seit).toLocaleDateString(
                                locale(),
                              ),
                            })}
                          </Text>
                        </div>
                        <Badge
                          color={f.darfFreigeben ? "orange" : "gray"}
                          variant="light"
                          style={{ flexShrink: 0 }}
                        >
                          {f.darfFreigeben
                            ? t("wartet auf dich")
                            : t("wartet auf Freigabe")}
                        </Badge>
                      </Group>
                    ))}
                  </Stack>
                </Abschnitt>
              </Grid.Col>
            )}
            <Grid.Col span={{ base: 12, lg: 7 }}>
              <Abschnitt
                titel={t("Umsetzung je Regelwerk")}
                mehr={{ to: "/kataloge", label: t("Kataloge") }}
              >
                <Stack gap="sm">
                  {c.kataloge.map((k) => (
                    <div key={k.key}>
                      <Group justify="space-between" gap="xs" wrap="nowrap">
                        <Text size="sm" fw={600} lineClamp={1}>
                          {k.titel}
                        </Text>
                        <Text
                          size="sm"
                          c="dimmed"
                          style={{ whiteSpace: "nowrap" }}
                        >
                          {(k.check.ja + k.check.entbehrlich).toLocaleString(
                            locale(),
                          )}{" "}
                          / {k.check.gesamt.toLocaleString(locale())} ·{" "}
                          {umsetzungsgrad(k.check)} %
                        </Text>
                      </Group>
                      <Verteilung s={k.check} />
                    </div>
                  ))}
                </Stack>
              </Abschnitt>
            </Grid.Col>
            <Grid.Col span={{ base: 12, lg: 5 }}>
              <Abschnitt titel={t("Umsetzungsgrad je Bereich")}>
                {c.bereiche.length > 0 ? (
                  <Netz bereiche={c.bereiche} />
                ) : (
                  <Text size="sm" c="dimmed">
                    {t("Noch keine modellierten Anforderungen.")}
                  </Text>
                )}
              </Abschnitt>
            </Grid.Col>

            {canAudit(me) && (
              <Grid.Col span={12}>
                <Abschnitt
                  titel={t("Letzte Änderungen")}
                  mehr={{ to: "/audit", label: t("Änderungsprotokoll") }}
                >
                  {(audit.data ?? []).length === 0 ? (
                    <Text size="sm" c="dimmed">
                      {t("Keine Einträge.")}
                    </Text>
                  ) : (
                    <Table fz="sm" verticalSpacing={4}>
                      <Table.Tbody>
                        {(audit.data ?? []).map((e) => (
                          <Table.Tr key={e.id}>
                            <Table.Td w={170} c="dimmed">
                              {new Date(e.at).toLocaleString(locale())}
                            </Table.Td>
                            <Table.Td w={180}>{e.actor.name}</Table.Td>
                            <Table.Td>
                              {t(
                                {
                                  create: "hat angelegt:",
                                  update: "hat geändert:",
                                  delete: "hat gelöscht:",
                                  restore: "hat wiederhergestellt:",
                                }[e.action] ?? e.action,
                              )}{" "}
                              {t(ENTITY_LABELS[e.entityType] ?? e.entityType)}
                              {e.reason ? ` – ${e.reason}` : ""}
                            </Table.Td>
                          </Table.Tr>
                        ))}
                      </Table.Tbody>
                    </Table>
                  )}
                </Abschnitt>
              </Grid.Col>
            )}
          </Grid>
        </>
      )}
    </Stack>
  );
}
