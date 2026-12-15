import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  ActionIcon,
  Alert,
  Anchor,
  Badge,
  Button,
  Card,
  Code,
  CopyButton,
  Group,
  MultiSelect,
  Select,
  Switch,
  Stack,
  Table,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import {
  IconBan,
  IconKey,
  IconPlayerPlay,
  IconPlus,
  IconTrash,
  IconWebhook,
} from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import {
  canDelete,
  ENTITY_LABELS,
  type ApiToken,
  type Webhook,
  type WebhookFormat,
} from "../api";
import { useApi, useMe } from "../lib/context";
import { locale } from "../i18n";
import { Fehler } from "../components/Fehler";

/** Interfaces for integrations (CMDB, ticket system, SIEM, scripts):
 * API tokens bound to this tenant and one role. */
export function SchnittstellenPage() {
  const { t } = useTranslation();
  const { data: me } = useMe();
  if (!canDelete(me)) {
    return (
      <Text c="dimmed">
        {t("Schnittstellen verwalten ISB und Administration.")}
      </Text>
    );
  }
  return (
    <Stack>
      <div>
        <Title order={1}>{t("Schnittstellen")}</Title>
        <Text c="dimmed" size="sm" maw={720}>
          {t(
            "Anbindung anderer Systeme an Basalt, z. B. CMDB, Ticketsystem oder eigene Skripte. Sie nutzen dieselbe REST-API wie die Oberfläche.",
          )}{" "}
          <Anchor
            component={Link}
            to="/hilfe/$kapitel"
            params={{ kapitel: "16-schnittstellen" } as never}
          >
            {t("Mehr im Handbuch")}
          </Anchor>
        </Text>
      </div>
      <ApiTokenKarte />
      <WebhookKarte />
    </Stack>
  );
}

const rollen = ["reader", "editor"] as const;

function ApiTokenKarte() {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["api-token"], queryFn: api.apiTokens });
  const [name, setName] = useState("");
  const [rolle, setRolle] = useState<ApiToken["rolle"]>("reader");
  const [tage, setTage] = useState("90");
  const [neu, setNeu] = useState<ApiToken | null>(null);
  const anlegen = useMutation({
    mutationFn: () =>
      api.apiTokenAnlegen({ name: name.trim(), rolle, gueltigTage: +tage }),
    onSuccess: (tok) => {
      setNeu(tok);
      setName("");
      void qc.invalidateQueries({ queryKey: ["api-token"] });
    },
  });
  const widerrufen = useMutation({
    mutationFn: (id: string) => api.apiTokenWiderrufen(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["api-token"] }),
  });
  const datum = (s?: string | null) =>
    s ? new Date(s).toLocaleDateString(locale()) : "–";
  const rollenName = (r: string) =>
    r === "editor" ? t("Bearbeiten") : t("Lesen");
  const jetzt = Date.now();
  if (q.error) return <Fehler error={q.error} />;
  return (
    <Card component="section" aria-labelledby="api-token-titel">
      <Stack gap="sm">
        <Group gap="xs">
          <IconKey size={20} aria-hidden />
          <Title order={2} size="h4" id="api-token-titel">
            {t("API-Tokens")}
          </Title>
        </Group>
        <Text size="sm" c="dimmed" maw={760}>
          {t(
            "Ein Token gehört zu diesem Mandanten und hat die Rolle Lesen oder Bearbeiten. Eingeschränkte Informationsverbünde sieht es nicht. Änderungen erscheinen im Änderungsprotokoll mit dem Namen des Tokens. Ein Token läuft spätestens nach einem Jahr ab.",
          )}
        </Text>
        {neu?.token && (
          <Alert
            variant="light"
            color="green"
            title={t("Token „{{n}}“ angelegt", { n: neu.name })}
            withCloseButton
            onClose={() => setNeu(null)}
          >
            <Stack gap="xs">
              <Text size="sm">
                {t(
                  "Er wird nur jetzt angezeigt. Hinterlege ihn im anderen System; Basalt speichert nur eine Prüfsumme.",
                )}
              </Text>
              <Group gap="xs" wrap="nowrap">
                <TextInput
                  value={neu.token}
                  readOnly
                  style={{ flex: 1 }}
                  aria-label={t("API-Token")}
                  styles={{ input: { fontFamily: "monospace" } }}
                />
                <CopyButton value={neu.token}>
                  {({ copied, copy }) => (
                    <Button size="xs" variant="light" onClick={copy}>
                      {copied ? t("Kopiert") : t("Kopieren")}
                    </Button>
                  )}
                </CopyButton>
              </Group>
              <Text size="xs" c="dimmed">
                {t("Verwendung: HTTP-Header")}{" "}
                <Code>Authorization: Bearer {neu.anzeige}…</Code>
              </Text>
            </Stack>
          </Alert>
        )}
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (name.trim()) anlegen.mutate();
          }}
        >
          <Group align="flex-end" gap="xs">
            <TextInput
              label={t("Name")}
              description={t("Wofür, z. B. „CMDB-Abgleich“")}
              value={name}
              onChange={(e) => setName(e.currentTarget.value)}
              maxLength={200}
              required
              style={{ flex: 1, minWidth: 200 }}
            />
            <Select
              label={t("Rolle")}
              data={rollen.map((r) => ({ value: r, label: rollenName(r) }))}
              value={rolle}
              onChange={(v) => v && setRolle(v as ApiToken["rolle"])}
              allowDeselect={false}
              w={140}
            />
            <Select
              label={t("Gültig")}
              data={[
                { value: "30", label: t("30 Tage") },
                { value: "90", label: t("90 Tage") },
                { value: "180", label: t("180 Tage") },
                { value: "365", label: t("1 Jahr") },
              ]}
              value={tage}
              onChange={(v) => v && setTage(v)}
              allowDeselect={false}
              w={120}
            />
            <Button
              type="submit"
              leftSection={<IconPlus size={16} />}
              loading={anlegen.isPending}
              disabled={!name.trim()}
            >
              {t("Token anlegen")}
            </Button>
          </Group>
        </form>
        {anlegen.error && <Fehler kompakt error={anlegen.error} />}
        <Table.ScrollContainer minWidth={640}>
          <Table verticalSpacing={6}>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t("Name")}</Table.Th>
                <Table.Th>{t("Rolle")}</Table.Th>
                <Table.Th>{t("Gültig bis")}</Table.Th>
                <Table.Th>{t("Zuletzt genutzt")}</Table.Th>
                <Table.Th>{t("Angelegt von")}</Table.Th>
                <Table.Th w={50} />
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {(q.data ?? []).map((tok) => {
                const abgelaufen = new Date(tok.gueltigBis).getTime() < jetzt;
                return (
                  <Table.Tr
                    key={tok.id}
                    style={{
                      opacity: tok.widerrufenAm || abgelaufen ? 0.6 : 1,
                    }}
                  >
                    <Table.Td>
                      <Text size="sm" fw={600}>
                        {tok.name}
                      </Text>
                      <Text size="xs" c="dimmed" ff="monospace">
                        {tok.anzeige}…
                      </Text>
                    </Table.Td>
                    <Table.Td>{rollenName(tok.rolle)}</Table.Td>
                    <Table.Td>
                      {tok.widerrufenAm ? (
                        <Badge color="gray" variant="light" tt="none">
                          {t("widerrufen {{d}}", {
                            d: datum(tok.widerrufenAm),
                          })}
                        </Badge>
                      ) : abgelaufen ? (
                        <Badge color="gray" variant="light" tt="none">
                          {t("abgelaufen")}
                        </Badge>
                      ) : (
                        datum(tok.gueltigBis)
                      )}
                    </Table.Td>
                    <Table.Td>{datum(tok.zuletzt)}</Table.Td>
                    <Table.Td>
                      <Text size="sm">
                        {tok.createdByName || tok.createdBy}
                      </Text>
                      <Text size="xs" c="dimmed">
                        {datum(tok.createdAt)}
                      </Text>
                    </Table.Td>
                    <Table.Td>
                      {!tok.widerrufenAm && !abgelaufen && (
                        <ActionIcon
                          variant="subtle"
                          color="red"
                          aria-label={t("{{n}} widerrufen", { n: tok.name })}
                          title={t("Widerrufen")}
                          loading={
                            widerrufen.isPending &&
                            widerrufen.variables === tok.id
                          }
                          onClick={() => {
                            if (
                              window.confirm(
                                t(
                                  "Token „{{n}}“ widerrufen? Das andere System verliert sofort den Zugriff.",
                                  { n: tok.name },
                                ),
                              )
                            )
                              widerrufen.mutate(tok.id);
                          }}
                        >
                          <IconBan size={16} />
                        </ActionIcon>
                      )}
                    </Table.Td>
                  </Table.Tr>
                );
              })}
              {q.data?.length === 0 && (
                <Table.Tr>
                  <Table.Td colSpan={6}>
                    <Text size="sm" c="dimmed">
                      {t("Noch keine API-Tokens.")}
                    </Text>
                  </Table.Td>
                </Table.Tr>
              )}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        {widerrufen.error && <Fehler kompakt error={widerrufen.error} />}
      </Stack>
    </Card>
  );
}

/** Webhooks: Basalt reports changes to another system. Thin messages:
 * object type, id, action and Verbund – no contents, no person. */
function WebhookKarte() {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["webhooks"], queryFn: api.webhooks });
  const typen = useQuery({
    queryKey: ["webhook-typen"],
    queryFn: api.webhookTypen,
    staleTime: Infinity,
  });
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [ereignisse, setEreignisse] = useState<string[]>([]);
  const [format, setFormat] = useState<WebhookFormat>("basalt");
  const [neu, setNeu] = useState<Webhook | null>(null);
  const [test, setTest] = useState<Record<string, string>>({});
  const neuLaden = () => void qc.invalidateQueries({ queryKey: ["webhooks"] });
  const anlegen = useMutation({
    mutationFn: () =>
      api.webhookAnlegen({
        name: name.trim(),
        url: url.trim(),
        ereignisse,
        format,
      }),
    onSuccess: (w) => {
      // The secret only matters for Basalt's signed messages.
      setNeu(w.format === "basalt" ? w : null);
      setName("");
      setUrl("");
      setEreignisse([]);
      setFormat("basalt");
      neuLaden();
    },
  });
  const schalten = useMutation({
    mutationFn: (w: Webhook) =>
      api.webhookAendern(w.id, {
        name: w.name,
        url: w.url,
        ereignisse: w.ereignisse,
        aktiv: !w.aktiv,
        version: w.version,
      }),
    onSuccess: neuLaden,
  });
  const loeschen = useMutation({
    mutationFn: (id: string) => api.webhookLoeschen(id),
    onSuccess: neuLaden,
  });
  const testen = useMutation({
    mutationFn: (id: string) => api.webhookTesten(id),
    onSuccess: (r, id) =>
      setTest((x) => ({
        ...x,
        [id]: r.ok
          ? t("Test zugestellt ({{s}})", { s: r.status })
          : t("Test fehlgeschlagen: {{f}}", { f: r.fehler }),
      })),
  });
  const typName = (x: string) => t(ENTITY_LABELS[x] ?? x);
  const zeit = (s?: string | null) =>
    s ? new Date(s).toLocaleString(locale()) : "–";
  if (q.error) return <Fehler error={q.error} />;
  return (
    <Card component="section" aria-labelledby="webhook-titel">
      <Stack gap="sm">
        <Group gap="xs">
          <IconWebhook size={20} aria-hidden />
          <Title order={2} size="h4" id="webhook-titel">
            {t("Webhooks")}
          </Title>
        </Group>
        <Text size="sm" c="dimmed" maw={760}>
          {t(
            "Basalt meldet Änderungen an eine Adresse des anderen Systems: welches Objekt welchen Typs in welchem Informationsverbund angelegt, geändert oder gelöscht wurde. Inhalte und Personen enthält die Meldung nicht; Einzelheiten holt das System mit einem API-Token. Eingeschränkte Informationsverbünde werden nicht gemeldet. Für einen Kanal in Teams, Slack, Mattermost oder Rocket.Chat wähle das passende Format: Die Nachricht nennt dann nur Art und Zahl der Änderungen mit einem Link.",
          )}
        </Text>
        {neu?.geheimnis && (
          <Alert
            variant="light"
            color="green"
            title={t("Webhook „{{n}}“ angelegt", { n: neu.name })}
            withCloseButton
            onClose={() => setNeu(null)}
          >
            <Stack gap="xs">
              <Text size="sm">
                {t(
                  "Mit diesem Geheimnis prüft das andere System die Signatur (Header X-Basalt-Signatur). Es wird nur jetzt angezeigt.",
                )}
              </Text>
              <Group gap="xs" wrap="nowrap">
                <TextInput
                  value={neu.geheimnis}
                  readOnly
                  style={{ flex: 1 }}
                  aria-label={t("Geheimnis")}
                  styles={{ input: { fontFamily: "monospace" } }}
                />
                <CopyButton value={neu.geheimnis}>
                  {({ copied, copy }) => (
                    <Button size="xs" variant="light" onClick={copy}>
                      {copied ? t("Kopiert") : t("Kopieren")}
                    </Button>
                  )}
                </CopyButton>
              </Group>
            </Stack>
          </Alert>
        )}
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (name.trim() && url.trim()) anlegen.mutate();
          }}
        >
          <Group align="flex-end" gap="xs">
            <TextInput
              label={t("Name")}
              value={name}
              onChange={(e) => setName(e.currentTarget.value)}
              maxLength={200}
              required
              w={200}
            />
            <TextInput
              label={t("Adresse")}
              placeholder="https://cmdb.example.org/basalt"
              value={url}
              onChange={(e) => setUrl(e.currentTarget.value)}
              maxLength={2000}
              required
              style={{ flex: 1, minWidth: 240 }}
            />
            <Select
              label={t("Format")}
              data={[
                { value: "basalt", label: t("Basalt (JSON, signiert)") },
                { value: "teams", label: "Microsoft Teams" },
                { value: "slack", label: t("Slack, Mattermost, Rocket.Chat") },
              ]}
              value={format}
              onChange={(v) => setFormat((v as WebhookFormat) ?? "basalt")}
              allowDeselect={false}
              w={220}
            />
            <MultiSelect
              label={t("Objekttypen")}
              placeholder={ereignisse.length ? undefined : t("alle")}
              data={(typen.data ?? []).map((x) => ({
                value: x,
                label: typName(x),
              }))}
              value={ereignisse}
              onChange={setEreignisse}
              clearable
              searchable
              w={260}
            />
            <Button
              type="submit"
              leftSection={<IconPlus size={16} />}
              loading={anlegen.isPending}
              disabled={!name.trim() || !url.trim()}
            >
              {t("Webhook anlegen")}
            </Button>
          </Group>
        </form>
        {anlegen.error && <Fehler kompakt error={anlegen.error} />}
        <Table.ScrollContainer minWidth={680}>
          <Table verticalSpacing={6}>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t("Name")}</Table.Th>
                <Table.Th>{t("Objekttypen")}</Table.Th>
                <Table.Th>{t("Zustellung")}</Table.Th>
                <Table.Th>{t("Aktiv")}</Table.Th>
                <Table.Th w={80} />
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {(q.data ?? []).map((w) => (
                <Table.Tr key={w.id}>
                  <Table.Td>
                    <Text size="sm" fw={600}>
                      {w.name}
                    </Text>
                    <Text
                      size="xs"
                      c="dimmed"
                      style={{ wordBreak: "break-all" }}
                    >
                      {w.url}
                    </Text>
                    {w.format !== "basalt" && (
                      <Text size="xs" c="dimmed">
                        {w.format === "teams"
                          ? "Microsoft Teams"
                          : t("Slack, Mattermost, Rocket.Chat")}
                      </Text>
                    )}
                  </Table.Td>
                  <Table.Td>
                    <Text size="sm">
                      {w.ereignisse.length
                        ? w.ereignisse.map(typName).join(", ")
                        : t("alle")}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    <Text size="sm">
                      {t("zuletzt {{z}}", { z: zeit(w.letzteZustellung) })}
                    </Text>
                    {w.fehler > 0 && (
                      <Text size="xs" c="red">
                        {t("{{n}} Fehlversuche, zuletzt: {{f}}", {
                          n: w.fehler,
                          f: w.letzterFehler,
                        })}
                      </Text>
                    )}
                    {!w.aktiv && w.fehler > 0 && (
                      <Text size="xs" c="dimmed">
                        {t(
                          "Nach wiederholten Fehlern abgeschaltet. Beim Einschalten werden die seitdem aufgelaufenen Änderungen nachgeliefert.",
                        )}
                      </Text>
                    )}
                    {test[w.id] && (
                      <Text size="xs" c="dimmed">
                        {test[w.id]}
                      </Text>
                    )}
                  </Table.Td>
                  <Table.Td>
                    <Switch
                      checked={w.aktiv}
                      onChange={() => schalten.mutate(w)}
                      disabled={schalten.isPending}
                      aria-label={t("{{n}} aktiv", { n: w.name })}
                    />
                  </Table.Td>
                  <Table.Td>
                    <Group gap={4} justify="flex-end" wrap="nowrap">
                      <ActionIcon
                        variant="subtle"
                        aria-label={t("{{n}} testen", { n: w.name })}
                        title={t("Testmeldung senden")}
                        loading={testen.isPending && testen.variables === w.id}
                        onClick={() => testen.mutate(w.id)}
                      >
                        <IconPlayerPlay size={16} />
                      </ActionIcon>
                      <ActionIcon
                        variant="subtle"
                        color="red"
                        aria-label={t("{{n}} löschen", { n: w.name })}
                        loading={
                          loeschen.isPending && loeschen.variables === w.id
                        }
                        onClick={() => {
                          if (
                            window.confirm(
                              t("Webhook „{{n}}“ löschen?", { n: w.name }),
                            )
                          )
                            loeschen.mutate(w.id);
                        }}
                      >
                        <IconTrash size={16} />
                      </ActionIcon>
                    </Group>
                  </Table.Td>
                </Table.Tr>
              ))}
              {q.data?.length === 0 && (
                <Table.Tr>
                  <Table.Td colSpan={5}>
                    <Text size="sm" c="dimmed">
                      {t("Noch keine Webhooks.")}
                    </Text>
                  </Table.Td>
                </Table.Tr>
              )}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        {(schalten.error || loeschen.error || testen.error) && (
          <Fehler
            kompakt
            error={schalten.error ?? loeschen.error ?? testen.error}
          />
        )}
      </Stack>
    </Card>
  );
}
