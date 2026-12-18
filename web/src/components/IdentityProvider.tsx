import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  ActionIcon,
  Alert,
  Badge,
  Button,
  Card,
  Code,
  CopyButton,
  Group,
  Modal,
  PasswordInput,
  SegmentedControl,
  Select,
  Stack,
  Switch,
  Table,
  Text,
  TextInput,
  Title,
  Tooltip,
} from "@mantine/core";
import { IconLogin2, IconPlus, IconTrash } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import type { IdentityProvider, NeuerIdPInput } from "../api";
import { tServer } from "../i18n";
import { useApi } from "../lib/context";
import { Fehler } from "./Fehler";
import { ROLLEN_NAMEN } from "./rollen";

const realm = () => window.__GRC_CONFIG__.oidcAuthority.replace(/\/$/, "");
const brokerURL = (alias: string) =>
  `${realm()}/broker/${alias || "<kurzname>"}/endpoint`;

function Kopierbar({ label, wert }: { label: string; wert: string }) {
  const { t } = useTranslation();
  return (
    <Stack gap={2}>
      <Text size="xs" fw={600}>
        {label}
      </Text>
      <Group gap="xs" wrap="nowrap">
        <Code style={{ flex: 1, wordBreak: "break-all" }}>{wert}</Code>
        <CopyButton value={wert}>
          {({ copied, copy }) => (
            <Button size="compact-xs" variant="light" onClick={copy}>
              {copied ? t("Kopiert") : t("Kopieren")}
            </Button>
          )}
        </CopyButton>
      </Group>
    </Stack>
  );
}

function NeuerIdP({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation();
  const api = useApi();
  const [f, setF] = useState<NeuerIdPInput>({
    typ: "entra",
    alias: "entra",
    anzeige: "Microsoft Entra ID",
    entraTenant: "",
    discovery: "",
    metadaten: "",
    clientId: "",
    clientSecret: "",
  });
  const set = (k: keyof NeuerIdPInput, v: string) =>
    setF((x) => ({ ...x, [k]: v }));
  const anlegen = useMutation({
    mutationFn: () => api.idpAnlegen(f),
    onSuccess: onDone,
  });
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        anlegen.mutate();
      }}
    >
      <Stack>
        <SegmentedControl
          value={f.typ}
          onChange={(v) =>
            setF((x) => ({
              ...x,
              typ: v as NeuerIdPInput["typ"],
              alias: v === "entra" ? "entra" : v === "saml" ? "saml" : "oidc",
              anzeige: v === "entra" ? "Microsoft Entra ID" : "",
            }))
          }
          data={[
            { value: "entra", label: "Microsoft Entra ID" },
            { value: "oidc", label: "OpenID Connect" },
            { value: "saml", label: "SAML 2.0" },
          ]}
        />
        <Group grow>
          <TextInput
            label={t("Kurzname")}
            description={t("Teil der Adressen, später nicht änderbar")}
            value={f.alias}
            onChange={(e) => set("alias", e.currentTarget.value.toLowerCase())}
            maxLength={40}
            required
          />
          <TextInput
            label={t("Anzeigename")}
            description={t("Steht als Knopf auf der Anmeldeseite")}
            value={f.anzeige}
            onChange={(e) => set("anzeige", e.currentTarget.value)}
            maxLength={100}
          />
        </Group>
        <Alert
          variant="light"
          color="blue"
          title={t("Beim Identity Provider eintragen")}
        >
          <Stack gap="xs">
            {f.typ === "saml" ? (
              <>
                <Kopierbar
                  label={t("Entity ID (Kennung des Dienstes)")}
                  wert={realm()}
                />
                <Kopierbar
                  label={t("Assertion Consumer Service (ACS) / Antwort-URL")}
                  wert={brokerURL(f.alias)}
                />
                <Kopierbar
                  label={t("Metadaten von Keycloak")}
                  wert={`${brokerURL(f.alias)}/descriptor`}
                />
              </>
            ) : (
              <>
                <Kopierbar
                  label={t("Umleitungs-URI (Redirect URI, Typ Web)")}
                  wert={brokerURL(f.alias)}
                />
                <Kopierbar
                  label={t("Abmelde-URI (Post-Logout Redirect URI)")}
                  wert={`${brokerURL(f.alias)}/logout_response`}
                />
              </>
            )}
            {f.typ === "entra" && (
              <Text size="xs">
                {t(
                  "Entra ID: App-Registrierung anlegen (Konten nur in diesem Verzeichnis), diese Umleitungs-URI als Web-Plattform eintragen (die Abmelde-URI als „Front-Channel-Abmelde-URL“ bzw. weitere Umleitungs-URI), ein Client-Secret erzeugen. Für Rollen über Gruppen unter „Tokenkonfiguration“ den Gruppenanspruch (groups, Sicherheitsgruppen) hinzufügen.",
                )}
              </Text>
            )}
          </Stack>
        </Alert>
        {f.typ === "entra" && (
          <TextInput
            label={t("Verzeichnis-ID (Tenant ID)")}
            placeholder="00000000-0000-0000-0000-000000000000"
            value={f.entraTenant}
            onChange={(e) => set("entraTenant", e.currentTarget.value)}
            required
          />
        )}
        {f.typ === "oidc" && (
          <TextInput
            label={t("Issuer oder Discovery-URL")}
            placeholder="https://idp.example.org/.well-known/openid-configuration"
            value={f.discovery}
            onChange={(e) => set("discovery", e.currentTarget.value)}
            required
          />
        )}
        {f.typ === "saml" && (
          <TextInput
            label={t("Metadaten-URL des Identity Providers")}
            placeholder="https://idp.example.org/FederationMetadata/2007-06/FederationMetadata.xml"
            value={f.metadaten}
            onChange={(e) => set("metadaten", e.currentTarget.value)}
            required
          />
        )}
        {f.typ !== "saml" && (
          <Group grow>
            <TextInput
              label={t("Client-ID (Anwendungs-ID)")}
              value={f.clientId}
              onChange={(e) => set("clientId", e.currentTarget.value)}
              required
            />
            <PasswordInput
              label={t("Client-Secret")}
              value={f.clientSecret}
              onChange={(e) => set("clientSecret", e.currentTarget.value)}
              required
            />
          </Group>
        )}
        {anlegen.error && <Fehler kompakt error={anlegen.error} />}
        <Group justify="flex-end">
          <Button
            type="submit"
            loading={anlegen.isPending}
            leftSection={<IconPlus size={16} />}
          >
            {t("Verbinden")}
          </Button>
        </Group>
      </Stack>
    </form>
  );
}

function Zuordnungen({
  idp,
  dienstleister,
}: {
  idp: IdentityProvider;
  dienstleister: boolean;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const mandanten = useQuery({
    queryKey: ["mandant-register"],
    queryFn: api.mandantRegister,
    enabled: dienstleister,
  });
  const standardMerkmal =
    idp.typ === "saml"
      ? "http://schemas.microsoft.com/ws/2008/06/identity/claims/groups"
      : "groups";
  const [z, setZ] = useState({
    merkmal: standardMerkmal,
    wert: "",
    mandant: "",
    rolle: "reader",
  });
  const neu = () =>
    void qc.invalidateQueries({ queryKey: ["identity-provider"] });
  const fehler = (e: Error) =>
    notifications.show({ color: "red", message: tServer(e.message) });
  const anlegen = useMutation({
    mutationFn: () => api.idpZuordnung(idp.alias, z),
    onSuccess: () => {
      neu();
      setZ((x) => ({ ...x, wert: "" }));
    },
    onError: fehler,
  });
  const entfernen = useMutation({
    mutationFn: (id: string) => api.idpZuordnungEntfernen(idp.alias, id),
    onSuccess: neu,
    onError: fehler,
  });
  const ziel = (x: { gruppe?: string; rolle?: string }) => {
    if (x.rolle) return t(ROLLEN_NAMEN[x.rolle] ?? x.rolle);
    const teile = (x.gruppe ?? "").split("/").filter(Boolean);
    const rolle = teile[teile.length - 1] ?? "";
    const mandant = teile[teile.length - 2] ?? "";
    return `${t(ROLLEN_NAMEN[rolle] ?? rolle)} – ${mandant}`;
  };
  const aktive = (mandanten.data ?? []).filter((m) => m.aktiv);
  return (
    <Stack gap="xs">
      <Text size="sm" fw={600}>
        {t("Rollen aus dem Identity Provider")}
      </Text>
      {idp.zuordnungen.length === 0 ? (
        <Text size="sm" c="dimmed">
          {t(
            "Noch keine Zuordnung – Personen dieses Anbieters können sich anmelden, haben aber keine Rolle, bis du sie unter Personen → Benutzer verwalten vergibst oder hier eine Gruppe zuordnest.",
          )}
        </Text>
      ) : (
        <Table verticalSpacing={4}>
          <Table.Tbody>
            {idp.zuordnungen.map((m) => (
              <Table.Tr key={m.id}>
                <Table.Td>
                  <Text size="sm">
                    {m.wert ? (
                      <>
                        <Code>{m.merkmal}</Code> = <Code>{m.wert}</Code>
                      </>
                    ) : (
                      t("alle Personen dieses Anbieters")
                    )}
                  </Text>
                </Table.Td>
                <Table.Td>
                  <Text size="sm">→ {ziel(m)}</Text>
                </Table.Td>
                <Table.Td w={40}>
                  <ActionIcon
                    variant="subtle"
                    color="red"
                    aria-label={t("Zuordnung entfernen")}
                    onClick={() => entfernen.mutate(m.id)}
                  >
                    <IconTrash size={14} />
                  </ActionIcon>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}
      <Group align="flex-end" gap="xs">
        <TextInput
          size="xs"
          label={idp.typ === "saml" ? t("Attribut") : t("Claim")}
          value={z.merkmal}
          onChange={(e) => setZ({ ...z, merkmal: e.currentTarget.value })}
          w={idp.typ === "saml" ? 300 : 120}
        />
        <TextInput
          size="xs"
          label={t("Wert (z. B. Gruppen-ID)")}
          placeholder={t("leer = alle")}
          value={z.wert}
          onChange={(e) => setZ({ ...z, wert: e.currentTarget.value })}
          w={260}
        />
        {dienstleister && (
          <Select
            size="xs"
            label={t("Mandant")}
            data={aktive.map((m) => ({ value: m.id, label: m.name }))}
            value={z.mandant || null}
            onChange={(v) => setZ({ ...z, mandant: v ?? "" })}
            w={180}
            searchable
          />
        )}
        <Select
          size="xs"
          label={t("Rolle")}
          data={Object.keys(ROLLEN_NAMEN).map((r) => ({
            value: r,
            label: t(ROLLEN_NAMEN[r]),
          }))}
          value={z.rolle}
          onChange={(v) => v && setZ({ ...z, rolle: v })}
          allowDeselect={false}
          w={150}
        />
        <Button
          size="xs"
          variant="light"
          loading={anlegen.isPending}
          disabled={
            (dienstleister && !z.mandant) ||
            (!z.wert.trim() &&
              ["grc-admin", "isb", "berater"].includes(z.rolle))
          }
          onClick={() => anlegen.mutate()}
        >
          {t("Zuordnen")}
        </Button>
      </Group>
      <Text size="xs" c="dimmed">
        {t(
          "Die Zuordnung gilt bei jeder Anmeldung neu: Wer beim Anbieter nicht mehr in der Gruppe ist, verliert die Rolle in Grisma. Administration, ISB und Beratung nur über einen Gruppen-Wert, nicht für alle Personen eines Anbieters.",
        )}
      </Text>
    </Stack>
  );
}

/** Sign-in through identity providers (operator): Entra ID, OIDC, SAML. */
export function IdentityProviderKarte({
  dienstleister,
}: {
  dienstleister: boolean;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["identity-provider"],
    queryFn: api.identityProvider,
  });
  const [neu, setNeu] = useState(false);
  const [loeschen, setLoeschen] = useState<string | null>(null);
  const neuLaden = () =>
    void qc.invalidateQueries({ queryKey: ["identity-provider"] });
  const fehler = (e: Error) =>
    notifications.show({ color: "red", message: tServer(e.message) });
  const aktiv = useMutation({
    mutationFn: (x: { a: string; v: boolean }) => api.idpAktiv(x.a, x.v),
    onSuccess: neuLaden,
    onError: fehler,
  });
  const entfernen = useMutation({
    mutationFn: (a: string) => api.idpEntfernen(a),
    onSuccess: () => {
      setLoeschen(null);
      neuLaden();
    },
    onError: fehler,
  });
  return (
    <Card component="section" aria-labelledby="idp-titel">
      <Stack gap="sm">
        <Group justify="space-between">
          <Group gap="xs">
            <IconLogin2 size={20} aria-hidden />
            <Title order={2} size="h4" id="idp-titel">
              {t("Anmeldung über Identity Provider")}
            </Title>
          </Group>
          {q.data?.verfuegbar && (
            <Button
              size="xs"
              leftSection={<IconPlus size={14} />}
              onClick={() => setNeu(true)}
            >
              {t("Identity Provider verbinden")}
            </Button>
          )}
        </Group>
        <Text size="sm" c="dimmed" maw={760}>
          {t(
            "Personen melden sich mit ihrem Firmenkonto an (Microsoft Entra ID, ein anderer OpenID-Connect-Anbieter oder SAML, z. B. ADFS). Keycloak legt ihr Konto bei der ersten Anmeldung an. Rollen kommen aus den Gruppen des Anbieters oder werden unter Personen vergeben. Für Administration, ISB und Beratung fragt Keycloak danach zusätzlich einen zweiten Faktor ab.",
          )}
        </Text>
        {q.error && <Fehler error={q.error} />}
        {q.data && !q.data.verfuegbar && (
          <Alert color="orange" variant="light">
            {t(q.data.hinweis ?? "")}
          </Alert>
        )}
        {q.data?.verfuegbar && q.data.liste.length === 0 && (
          <Text size="sm">
            {t(
              "Noch kein Identity Provider verbunden – angemeldet wird mit Konten aus Keycloak.",
            )}
          </Text>
        )}
        {q.data?.liste.map((idp) => (
          <Card key={idp.alias} withBorder>
            <Stack gap="sm">
              <Group justify="space-between">
                <Group gap="xs">
                  <Text fw={600}>{idp.anzeige}</Text>
                  <Badge size="xs" variant="light">
                    {idp.typ === "saml" ? "SAML" : "OIDC"}
                  </Badge>
                  <Code>{idp.alias}</Code>
                  {!idp.mfaFlow && (
                    <Tooltip
                      multiline
                      maw={320}
                      label={t(
                        "Ohne den Ablauf post-broker-mfa fragt Keycloak nach dieser Anmeldung keinen zweiten Faktor ab; Grisma weist Änderungen von Administration, ISB und Beratung dann ab. Abhilfe: deploy/keycloak/post-broker-mfa.sh und den Anbieter neu verbinden.",
                      )}
                    >
                      <Badge size="xs" color="orange">
                        {t("ohne zweiten Faktor")}
                      </Badge>
                    </Tooltip>
                  )}
                </Group>
                <Group gap="xs">
                  <Switch
                    checked={idp.aktiv}
                    label={idp.aktiv ? t("aktiv") : t("aus")}
                    onChange={(e) =>
                      aktiv.mutate({ a: idp.alias, v: e.currentTarget.checked })
                    }
                  />
                  <ActionIcon
                    variant="subtle"
                    color="red"
                    aria-label={t("{{a}} trennen", { a: idp.alias })}
                    onClick={() => setLoeschen(idp.alias)}
                  >
                    <IconTrash size={16} />
                  </ActionIcon>
                </Group>
              </Group>
              {idp.aussteller && (
                <Text size="xs" c="dimmed" style={{ wordBreak: "break-all" }}>
                  {idp.aussteller}
                </Text>
              )}
              <Kopierbar
                label={
                  idp.typ === "saml"
                    ? t("Antwort-URL (ACS)")
                    : t("Umleitungs-URI")
                }
                wert={brokerURL(idp.alias)}
              />
              {idp.typ !== "saml" && (
                <Kopierbar
                  label={t("Abmelde-URI (Post-Logout Redirect URI)")}
                  wert={`${brokerURL(idp.alias)}/logout_response`}
                />
              )}
              <Zuordnungen idp={idp} dienstleister={dienstleister} />
            </Stack>
          </Card>
        ))}
      </Stack>
      <Modal
        opened={neu}
        onClose={() => setNeu(false)}
        title={t("Identity Provider verbinden")}
        size="lg"
      >
        <NeuerIdP
          onDone={() => {
            setNeu(false);
            neuLaden();
            notifications.show({
              color: "green",
              message: t(
                "Identity Provider verbunden – auf der Anmeldeseite steht jetzt sein Knopf",
              ),
            });
          }}
        />
      </Modal>
      <Modal
        opened={!!loeschen}
        onClose={() => setLoeschen(null)}
        title={t("Identity Provider trennen")}
      >
        <Stack>
          <Text size="sm">
            {t(
              "Danach können sich Personen nicht mehr über {{a}} anmelden. Ihre Konten in Keycloak bleiben bestehen (ohne Kennwort); löschen oder neu verbinden geht in Keycloak.",
              { a: loeschen ?? "" },
            )}
          </Text>
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setLoeschen(null)}>
              {t("Abbrechen")}
            </Button>
            <Button
              color="red"
              loading={entfernen.isPending}
              onClick={() => loeschen && entfernen.mutate(loeschen)}
            >
              {t("Trennen")}
            </Button>
          </Group>
        </Stack>
      </Modal>
    </Card>
  );
}
