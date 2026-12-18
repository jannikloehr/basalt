import { useTranslation } from "react-i18next";
import { useEffect, useState } from "react";
import {
  ActionIcon,
  Alert,
  Badge,
  Button,
  Card,
  Code,
  Group,
  Modal,
  Stack,
  Switch,
  Table,
  Text,
  TextInput,
  Title,
  Tooltip,
} from "@mantine/core";
import { IconPlus, IconTerminal2, IconUsersPlus } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import type { RegisterMandant } from "../api";
import { useApi } from "../lib/context";
import { Fehler } from "../components/Fehler";
import { tServer } from "../i18n";
import { KENNUNG_RE, kennungAus } from "./EinrichtungPage";
import { IdentityProviderKarte } from "../components/IdentityProvider";

/** Administration of the instance by its operator: deployment model and,
 * for service providers, the register of client tenants. */
export function PlattformPage() {
  const { t } = useTranslation();
  const api = useApi();
  const e = useQuery({ queryKey: ["einrichtung"], queryFn: api.einrichtung });
  if (e.error) return <Fehler error={e.error} />;
  if (!e.data) return null;
  const dienstleister = e.data.betrieb === "dienstleister";
  return (
    <Stack>
      <div>
        <Title order={1}>{t("Betrieb")}</Title>
        <Text c="dimmed" size="sm" maw={720}>
          {dienstleister
            ? t(
                "Diese Instanz betreibt ein Dienstleister für mehrere Kunden. Jeder Kunde ist ein eigener Mandant; nur registrierte, aktive Mandanten sind erreichbar.",
              )
            : t(
                "Diese Instanz betreibt die Organisation selbst: ein Mandant, alle Personen des Identity Providers gehören dazu.",
              )}
        </Text>
      </div>
      <BetriebKarte />
      <MandantenRegister dienstleister={dienstleister} />
      <IdentityProviderKarte dienstleister={dienstleister} />
    </Stack>
  );
}

function BetriebKarte() {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const { data: e } = useQuery({
    queryKey: ["einrichtung"],
    queryFn: api.einrichtung,
  });
  const [organisation, setOrganisation] = useState("");
  const [wechsel, setWechsel] = useState(false);
  useEffect(() => {
    if (e) setOrganisation(e.organisation);
  }, [e]);
  const speichern = useMutation({
    mutationFn: (betrieb: "eigenbetrieb" | "dienstleister") =>
      api.putBetrieb({
        betrieb,
        organisation: organisation.trim(),
        version: e!.version ?? 0,
      }),
    onSuccess: (neu, betrieb) => {
      qc.setQueryData(["einrichtung"], neu);
      if (betrieb !== e?.betrieb) {
        // Roles and tenants of everyone change: start fresh.
        window.location.assign("/");
        return;
      }
      notifications.show({ color: "green", message: t("Gespeichert") });
    },
  });
  if (!e || !e.betrieb) return null;
  const ziel = e.betrieb === "eigenbetrieb" ? "dienstleister" : "eigenbetrieb";
  return (
    <Card>
      <Stack gap="sm">
        <Group justify="space-between">
          <Title order={2} size="h4">
            {t("Instanz")}
          </Title>
          <Badge variant="light">
            {e.betrieb === "eigenbetrieb"
              ? t("Eigenbetrieb")
              : t("Dienstleister")}
          </Badge>
        </Group>
        <Group align="flex-end">
          <TextInput
            label={
              e.betrieb === "eigenbetrieb"
                ? t("Name der Organisation")
                : t("Name des Dienstleisters")
            }
            value={organisation}
            maxLength={200}
            onChange={(x) => setOrganisation(x.currentTarget.value)}
            style={{ flex: 1 }}
          />
          <Button
            disabled={!organisation.trim() || organisation === e.organisation}
            loading={speichern.isPending && speichern.variables === e.betrieb}
            onClick={() => speichern.mutate(e.betrieb as "eigenbetrieb")}
          >
            {t("Speichern")}
          </Button>
        </Group>
        <Group justify="flex-end">
          <Button variant="default" onClick={() => setWechsel(true)}>
            {ziel === "dienstleister"
              ? t("Auf Dienstleister-Betrieb umstellen")
              : t("Auf Eigenbetrieb umstellen")}
          </Button>
        </Group>
        {speichern.error && <Fehler kompakt error={speichern.error} />}
      </Stack>
      <Modal
        opened={wechsel}
        onClose={() => setWechsel(false)}
        title={
          ziel === "dienstleister"
            ? t("Auf Dienstleister-Betrieb umstellen")
            : t("Auf Eigenbetrieb umstellen")
        }
        closeButtonProps={{ "aria-label": t("Schließen") }}
      >
        <Stack>
          {ziel === "dienstleister" ? (
            <Alert color="orange">
              {t(
                "Der bisherige Mandant ({{m}}) bleibt mit allen Daten erhalten. Danach zählt nur noch die Mitgliedschaft in Gruppen: Wer nicht in {{g}} oder einer Rollen-Untergruppe ist, verliert den Zugang. Lege die Gruppen im Identity Provider vorher an.",
                { m: e.mandant, g: `/tenants/${e.mandant}` },
              )}
            </Alert>
          ) : (
            <Alert color="orange">
              {t(
                "Möglich, wenn genau ein Mandant aktiv ist. Danach gehören alle Personen des Identity Providers mit ihren Realm-Rollen zu diesem Mandanten.",
              )}
            </Alert>
          )}
          {speichern.error && <Fehler kompakt error={speichern.error} />}
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setWechsel(false)}>
              {t("Abbrechen")}
            </Button>
            <Button
              color="orange"
              loading={speichern.isPending}
              onClick={() => speichern.mutate(ziel)}
            >
              {t("Umstellen")}
            </Button>
          </Group>
        </Stack>
      </Modal>
    </Card>
  );
}

function MandantenRegister({ dienstleister }: { dienstleister: boolean }) {
  const { t, i18n } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["plattform", "mandanten"],
    queryFn: api.mandantRegister,
  });
  const [neu, setNeu] = useState(false);
  const e = useQuery({ queryKey: ["einrichtung"], queryFn: api.einrichtung });
  const automatisch = !!e.data?.keycloakAutomatisch;
  const skript = useMutation({ mutationFn: api.keycloakSkript });
  const gruppen = useMutation({
    mutationFn: api.keycloakGruppen,
    onSuccess: (k, id) =>
      notifications.show({
        color: "green",
        title: t("Keycloak-Gruppen für {{m}}", { m: id }),
        message: k.angelegt.length
          ? t("Angelegt: {{g}}", { g: k.angelegt.join(", ") })
          : t("Alle Gruppen waren schon vorhanden."),
        autoClose: 10000,
      }),
  });
  const aendern = useMutation({
    mutationFn: (m: RegisterMandant) =>
      api.updateRegisterMandant(m.id, {
        name: m.name,
        aktiv: !m.aktiv,
        version: m.version,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["plattform", "mandanten"] });
      void qc.invalidateQueries({ queryKey: ["mandanten"] });
    },
  });
  if (q.error) return <Fehler error={q.error} />;
  return (
    <Card>
      <Stack gap="sm">
        <Group justify="space-between">
          <Title order={2} size="h4">
            {dienstleister ? t("Kunden-Mandanten") : t("Mandant")}
          </Title>
          {dienstleister && (
            <Button
              leftSection={<IconPlus size={16} />}
              onClick={() => setNeu(true)}
            >
              {t("Mandant anlegen")}
            </Button>
          )}
        </Group>
        <Table.ScrollContainer minWidth={560}>
          <Table verticalSpacing={6}>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t("Name")}</Table.Th>
                <Table.Th>{t("Gruppe im Identity Provider")}</Table.Th>
                <Table.Th>{t("Angelegt")}</Table.Th>
                <Table.Th>{t("Aktiv")}</Table.Th>
                {dienstleister && <Table.Th w={90} />}
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {(q.data ?? []).map((m) => (
                <Table.Tr key={m.id}>
                  <Table.Td>
                    <Text size="sm" fw={600}>
                      {m.name}
                    </Text>
                    <Text size="xs" c="dimmed">
                      {m.id}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    {dienstleister ? (
                      <Code>{m.gruppe}</Code>
                    ) : (
                      <Text size="xs" c="dimmed">
                        {t("nicht nötig (Realm-Rollen)")}
                      </Text>
                    )}
                  </Table.Td>
                  <Table.Td>
                    <Text size="sm">
                      {new Date(m.angelegtAm).toLocaleDateString(i18n.language)}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    <Switch
                      checked={m.aktiv}
                      disabled={!dienstleister || aendern.isPending}
                      onChange={() => aendern.mutate(m)}
                      aria-label={t("{{m}} aktiv", { m: m.name })}
                    />
                  </Table.Td>
                  {dienstleister && (
                    <Table.Td>
                      <Group gap={4} justify="flex-end" wrap="nowrap">
                        {automatisch && (
                          <Tooltip label={t("Gruppen in Keycloak anlegen")}>
                            <ActionIcon
                              variant="subtle"
                              aria-label={t(
                                "Keycloak-Gruppen für {{m}} anlegen",
                                { m: m.name },
                              )}
                              loading={
                                gruppen.isPending && gruppen.variables === m.id
                              }
                              onClick={() => gruppen.mutate(m.id)}
                            >
                              <IconUsersPlus size={16} />
                            </ActionIcon>
                          </Tooltip>
                        )}
                        <Tooltip label={t("Skript für Keycloak (kcadm.sh)")}>
                          <ActionIcon
                            variant="subtle"
                            aria-label={t(
                              "Keycloak-Skript für {{m}} herunterladen",
                              { m: m.name },
                            )}
                            loading={
                              skript.isPending && skript.variables === m.id
                            }
                            onClick={() => skript.mutate(m.id)}
                          >
                            <IconTerminal2 size={16} />
                          </ActionIcon>
                        </Tooltip>
                      </Group>
                    </Table.Td>
                  )}
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        {(aendern.error ?? gruppen.error ?? skript.error) && (
          <Fehler
            kompakt
            error={aendern.error ?? gruppen.error ?? skript.error}
          />
        )}
        {dienstleister && (
          <Text size="xs" c="dimmed">
            {t(
              "Deaktivierte Mandanten sind für niemanden erreichbar, ihre Daten bleiben erhalten. Endgültig löschen: grc mandant-offboarding (siehe Betriebshandbuch).",
            )}{" "}
            {automatisch
              ? t(
                  "Gruppen in Keycloak legt Grisma beim Anlegen automatisch an; das Skript ist die Alternative ohne Service-Account.",
                )
              : t(
                  "Die Gruppen in Keycloak legt das Skript je Mandant an (kcadm.sh mit Admin-Anmeldung); Grisma selbst braucht dafür keine Keycloak-Rechte.",
                )}
          </Text>
        )}
      </Stack>
      <Modal
        opened={neu}
        onClose={() => setNeu(false)}
        title={t("Mandant anlegen")}
        closeButtonProps={{ "aria-label": t("Schließen") }}
      >
        {neu && <NeuerMandant onDone={() => setNeu(false)} />}
      </Modal>
    </Card>
  );
}

function NeuerMandant({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const [kennung, setKennung] = useState<string | null>(null);
  const id = kennung ?? kennungAus(name);
  const anlegen = useMutation({
    mutationFn: () => api.createRegisterMandant({ id, name: name.trim() }),
    onSuccess: (m) => {
      void qc.invalidateQueries({ queryKey: ["plattform", "mandanten"] });
      void qc.invalidateQueries({ queryKey: ["mandanten"] });
      const k = m.keycloak;
      notifications.show({
        color: k?.fehler ? "orange" : "green",
        title: t("Mandant angelegt"),
        message: !k
          ? t(
              "Jetzt im Identity Provider die Gruppe {{g}} mit Rollen-Untergruppen anlegen (Skript in der Tabelle) und Personen zuordnen.",
              { g: m.gruppe },
            )
          : k.fehler
            ? tServer(k.fehler)
            : t(
                "Die Gruppe {{g}} mit Rollen-Untergruppen ist in Keycloak angelegt. Jetzt Personen zuordnen.",
                { g: m.gruppe },
              ),
        autoClose: 10000,
      });
      onDone();
    },
  });
  return (
    <Stack>
      <TextInput
        label={t("Name des Kunden")}
        required
        maxLength={200}
        value={name}
        onChange={(e) => setName(e.currentTarget.value)}
        data-autofocus
      />
      <TextInput
        label={t("Kennung")}
        description={t(
          "Nicht änderbar; Teil der Gruppe /tenants/<kennung> im Identity Provider.",
        )}
        required
        value={id}
        error={id && !KENNUNG_RE.test(id) ? t("Ungültige Kennung") : undefined}
        onChange={(e) => setKennung(e.currentTarget.value)}
      />
      {anlegen.error && <Fehler kompakt error={anlegen.error} />}
      <Group justify="flex-end">
        <Button variant="default" onClick={onDone}>
          {t("Abbrechen")}
        </Button>
        <Button
          disabled={!name.trim() || !KENNUNG_RE.test(id)}
          loading={anlegen.isPending}
          onClick={() => anlegen.mutate()}
        >
          {t("Anlegen")}
        </Button>
      </Group>
    </Stack>
  );
}
