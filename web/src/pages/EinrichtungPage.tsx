import { useTranslation } from "react-i18next";
import { useState } from "react";
import {
  Alert,
  Button,
  Card,
  Code,
  Group,
  List,
  PasswordInput,
  Radio,
  SimpleGrid,
  Stack,
  Stepper,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import { IconBuilding, IconBuildingCommunity } from "@tabler/icons-react";
import { useMutation } from "@tanstack/react-query";
import { ApiError, type Betriebsmodus } from "../api";
import { useApi, useMe } from "../lib/context";
import { Fehler } from "../components/Fehler";

/** Proposes a tenant id from a name: "Muster GmbH" → "muster-gmbh". */
export function kennungAus(name: string): string {
  return name
    .toLowerCase()
    .replace(/ä/g, "ae")
    .replace(/ö/g, "oe")
    .replace(/ü/g, "ue")
    .replace(/ß/g, "ss")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 63);
}

export const KENNUNG_RE = /^[a-z0-9][a-z0-9_-]{0,62}$/;

/** Initial setup: who runs this instance? Shown until the operator has
 * chosen the deployment model. */
export function EinrichtungPage() {
  const { t } = useTranslation();
  const { data: me } = useMe();
  if (!me?.betreiber)
    return (
      <Stack maw={640}>
        <Title order={1}>{t("Ersteinrichtung ausstehend")}</Title>
        <Text>
          {t(
            "Grisma ist noch nicht eingerichtet. Der Betreiber der Instanz (Realm-Rolle grc-admin) legt beim ersten Anmelden fest, ob eine Organisation Grisma selbst betreibt oder ein Dienstleister es für mehrere Kunden betreibt.",
          )}
        </Text>
      </Stack>
    );
  return <Assistent />;
}

function Assistent() {
  const { t } = useTranslation();
  const api = useApi();
  const [schritt, setSchritt] = useState(0);
  const [betrieb, setBetrieb] = useState<Betriebsmodus | null>(null);
  const [organisation, setOrganisation] = useState("");
  const [mandantName, setMandantName] = useState("");
  const [kennung, setKennung] = useState("");
  const [kennungSelbst, setKennungSelbst] = useState(false);
  const [code, setCode] = useState("");
  const eigen = betrieb === "eigenbetrieb";
  // Own operation: the tenant is the organisation itself.
  const nameDesMandanten = eigen ? organisation : mandantName;
  const id = kennungSelbst ? kennung : kennungAus(nameDesMandanten);
  const mitMandant = eigen || mandantName.trim() !== "";
  const kennungOk = !mitMandant || KENNUNG_RE.test(id);

  const einrichten = useMutation({
    mutationFn: () =>
      api.einrichten({
        code: code.trim(),
        betrieb: betrieb!,
        organisation: organisation.trim(),
        mandant: mitMandant ? { id, name: nameDesMandanten.trim() } : null,
      }),
    onSuccess: () => window.location.assign("/"),
  });
  const codeFalsch =
    einrichten.error instanceof ApiError && einrichten.error.status === 403;

  return (
    <Stack maw={860}>
      <div>
        <Title order={1}>{t("Grisma einrichten")}</Title>
        <Text c="dimmed" size="sm">
          {t(
            "Einmalig: Wer betreibt diese Instanz? Davon hängt ab, wie Personen ihrem Mandanten zugeordnet werden.",
          )}
        </Text>
      </div>
      <Stepper active={schritt} onStepClick={setSchritt} size="sm">
        <Stepper.Step label={t("Betriebsmodell")}>
          <Radio.Group
            value={betrieb}
            onChange={(v) => setBetrieb(v as Betriebsmodus)}
            label={t("Wer betreibt Grisma?")}
          >
            <SimpleGrid cols={{ base: 1, sm: 2 }} mt="xs">
              <Radio.Card value="eigenbetrieb" p="md" radius="md">
                <Group wrap="nowrap" align="flex-start">
                  <Radio.Indicator />
                  <Stack gap={6}>
                    <Group gap="xs">
                      <IconBuilding size={20} aria-hidden />
                      <Text fw={700}>{t("Eigenbetrieb")}</Text>
                    </Group>
                    <Text size="sm">
                      {t(
                        "Unsere Organisation betreibt Grisma für sich selbst (eigener Server oder eigene Cloud).",
                      )}
                    </Text>
                    <List size="sm" spacing={2}>
                      <List.Item>
                        {t("genau ein Mandant: die eigene Organisation")}
                      </List.Item>
                      <List.Item>
                        {t(
                          "alle Personen des Identity Providers gehören dazu; Rollen als Realm-Rollen",
                        )}
                      </List.Item>
                      <List.Item>
                        {t(
                          "externe Berater bekommen ein Konto bei uns, z. B. mit der Rolle Berater",
                        )}
                      </List.Item>
                    </List>
                  </Stack>
                </Group>
              </Radio.Card>
              <Radio.Card value="dienstleister" p="md" radius="md">
                <Group wrap="nowrap" align="flex-start">
                  <Radio.Indicator />
                  <Stack gap={6}>
                    <Group gap="xs">
                      <IconBuildingCommunity size={20} aria-hidden />
                      <Text fw={700}>{t("Dienstleister")}</Text>
                    </Group>
                    <Text size="sm">
                      {t(
                        "Eine Beratung oder ein IT-Dienstleister betreibt Grisma für mehrere Kunden.",
                      )}
                    </Text>
                    <List size="sm" spacing={2}>
                      <List.Item>
                        {t(
                          "jeder Kunde ist ein eigener Mandant, in der Datenbank strikt getrennt",
                        )}
                      </List.Item>
                      <List.Item>
                        {t(
                          "Zugehörigkeit über Gruppen /tenants/<kunde> und Rollen-Untergruppen",
                        )}
                      </List.Item>
                      <List.Item>
                        {t(
                          "Berater wechseln zwischen ihren Kunden; Kundenmitarbeiter sehen nur ihren Mandanten",
                        )}
                      </List.Item>
                    </List>
                  </Stack>
                </Group>
              </Radio.Card>
            </SimpleGrid>
          </Radio.Group>
          <Text size="xs" c="dimmed" mt="sm">
            {t(
              "Später umstellbar: Übernimmt ein Dienstleister den Betrieb, bleibt der Mandant mit allen Daten erhalten.",
            )}
          </Text>
          <Group justify="flex-end" mt="md">
            <Button disabled={!betrieb} onClick={() => setSchritt(1)}>
              {t("Weiter")}
            </Button>
          </Group>
        </Stepper.Step>

        <Stepper.Step
          label={
            betrieb === "dienstleister"
              ? t("Dienstleister und erster Kunde")
              : t("Organisation")
          }
        >
          <Stack>
            <TextInput
              label={
                eigen
                  ? t("Name der Organisation")
                  : t("Name des Dienstleisters")
              }
              description={
                eigen
                  ? t("Erscheint in Berichten und im Kopf der Anwendung.")
                  : t("Deine Beratung bzw. dein Unternehmen als Betreiber.")
              }
              required
              maxLength={200}
              value={organisation}
              onChange={(e) => setOrganisation(e.currentTarget.value)}
            />
            {!eigen && (
              <TextInput
                label={t("Erster Kunde (optional)")}
                description={t(
                  "Weitere Kunden legst du danach unter Betrieb an.",
                )}
                maxLength={200}
                value={mandantName}
                onChange={(e) => setMandantName(e.currentTarget.value)}
              />
            )}
            {mitMandant && (
              <TextInput
                label={t("Kennung des Mandanten")}
                description={t(
                  "Technischer Name, nicht änderbar: Kleinbuchstaben, Ziffern, - und _. Er steht in der Gruppe des Identity Providers ({{g}}).",
                  { g: `/tenants/${id || "…"}` },
                )}
                required
                value={id}
                error={id && !kennungOk ? t("Ungültige Kennung") : undefined}
                onChange={(e) => {
                  setKennungSelbst(true);
                  setKennung(e.currentTarget.value);
                }}
              />
            )}
            <Group justify="space-between">
              <Button variant="default" onClick={() => setSchritt(0)}>
                {t("Zurück")}
              </Button>
              <Button
                disabled={!organisation.trim() || !kennungOk}
                onClick={() => setSchritt(2)}
              >
                {t("Weiter")}
              </Button>
            </Group>
          </Stack>
        </Stepper.Step>

        <Stepper.Step label={t("Bestätigen")}>
          <Stack>
            <Card withBorder>
              <Stack gap={4}>
                <Text size="sm">
                  <b>{t("Betriebsmodell")}:</b>{" "}
                  {eigen ? t("Eigenbetrieb") : t("Dienstleister")}
                </Text>
                <Text size="sm">
                  <b>{eigen ? t("Organisation") : t("Dienstleister")}:</b>{" "}
                  {organisation}
                </Text>
                {mitMandant && (
                  <Text size="sm">
                    <b>{t("Mandant")}:</b> {nameDesMandanten} ({id})
                  </Text>
                )}
              </Stack>
            </Card>
            <Alert color="blue" title={t("Im Identity Provider (Keycloak)")}>
              {eigen ? (
                <Text size="sm">
                  {t(
                    "Rollen als Realm-Rollen vergeben (isb, editor, berater, auditor, reader, grc-admin). Gruppen /tenants/… sind nicht nötig.",
                  )}
                </Text>
              ) : (
                <Text size="sm">
                  {t(
                    "Je Kunde die Gruppe /tenants/<kennung> mit Rollen-Untergruppen anlegen, z. B. /tenants/{{id}}/isb. Berater bekommen keine Realm-Rollen, sonst gelten diese bei allen Kunden.",
                    { id: id || "kunde" },
                  )}
                </Text>
              )}
            </Alert>
            <PasswordInput
              label={t("Einrichtungscode")}
              description={
                <>
                  {t(
                    "Steht im Log des API-Servers (Ereignis einrichtung_code) oder im Secret der Installation:",
                  )}{" "}
                  <Code>GRC_EINRICHTUNGSCODE</Code>
                </>
              }
              required
              value={code}
              error={codeFalsch ? t("Der Code stimmt nicht.") : undefined}
              onChange={(e) => setCode(e.currentTarget.value)}
              autoComplete="off"
            />
            {einrichten.error && !codeFalsch && (
              <Fehler kompakt error={einrichten.error} />
            )}
            <Group justify="space-between">
              <Button variant="default" onClick={() => setSchritt(1)}>
                {t("Zurück")}
              </Button>
              <Button
                disabled={!code.trim()}
                loading={einrichten.isPending}
                onClick={() => einrichten.mutate()}
              >
                {t("Einrichtung abschließen")}
              </Button>
            </Group>
          </Stack>
        </Stepper.Step>
      </Stepper>
    </Stack>
  );
}
