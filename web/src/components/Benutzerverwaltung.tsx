import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  ActionIcon,
  Alert,
  Badge,
  Button,
  Checkbox,
  Code,
  CopyButton,
  Group,
  Menu,
  Modal,
  Select,
  Stack,
  Table,
  Text,
  TextInput,
  Tooltip,
} from "@mantine/core";
import {
  IconDots,
  IconKey,
  IconLock,
  IconLockOpen,
  IconSearch,
  IconShieldOff,
  IconUserMinus,
  IconUserPlus,
} from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import type { NeuePersonErgebnis, VerwaltetePerson } from "../api";
import { tServer } from "../i18n";
import { useApi } from "../lib/context";
import { Fehler } from "./Fehler";
import { Blaettern, useSeiten } from "./Blaettern";
import { ROLLEN_NAMEN } from "./rollen";

/** One-time password with copy button and the instruction what to do. */
function Startkennwort({ wer, kennwort }: { wer: string; kennwort: string }) {
  const { t } = useTranslation();
  return (
    <Alert
      color="green"
      variant="light"
      title={t("Startkennwort für {{w}}", { w: wer })}
    >
      <Stack gap="xs">
        <Group gap="xs" wrap="nowrap">
          <Code style={{ fontSize: 15, flex: 1 }}>{kennwort}</Code>
          <CopyButton value={kennwort}>
            {({ copied, copy }) => (
              <Button size="xs" variant="light" onClick={copy}>
                {copied ? t("Kopiert") : t("Kopieren")}
              </Button>
            )}
          </CopyButton>
        </Group>
        <Text size="sm">
          {t(
            "Es wird nur jetzt angezeigt. Gib es der Person auf einem sicheren Weg weiter (nicht in derselben E-Mail wie den Benutzernamen). Bei der ersten Anmeldung legt sie ein eigenes Kennwort fest und – für Administration, ISB und Beratung – einen zweiten Faktor (TOTP-App).",
          )}
        </Text>
      </Stack>
    </Alert>
  );
}

function PersonAnlegen({
  rollen,
  mail,
  onDone,
}: {
  rollen: string[];
  mail: boolean;
  onDone: (e: NeuePersonErgebnis) => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const [f, setF] = useState({
    username: "",
    email: "",
    vorname: "",
    nachname: "",
    rolle: rollen.includes("editor") ? "editor" : (rollen[0] ?? ""),
    einladen: mail,
  });
  const set = (k: keyof typeof f, v: string | boolean) =>
    setF((x) => ({ ...x, [k]: v }));
  const anlegen = useMutation({
    mutationFn: () => api.personAnlegen(f),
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
        <Text size="sm" c="dimmed">
          {t(
            "Gibt es schon ein Konto mit diesem Benutzernamen oder dieser E-Mail (etwa eine Beraterin aus einem anderen Mandanten), ordnet es der Betrieb diesem Mandanten zu.",
          )}
        </Text>
        <Group grow>
          <TextInput
            label={t("Vorname")}
            value={f.vorname}
            onChange={(e) => set("vorname", e.currentTarget.value)}
            maxLength={100}
          />
          <TextInput
            label={t("Nachname")}
            value={f.nachname}
            onChange={(e) => set("nachname", e.currentTarget.value)}
            maxLength={100}
          />
        </Group>
        <TextInput
          label={t("E-Mail")}
          type="email"
          value={f.email}
          onChange={(e) => set("email", e.currentTarget.value)}
          maxLength={200}
          required
        />
        <TextInput
          label={t("Benutzername")}
          description={t("Leer: die E-Mail-Adresse")}
          value={f.username}
          onChange={(e) => set("username", e.currentTarget.value)}
          maxLength={100}
        />
        <Select
          label={t("Rolle in diesem Mandanten")}
          data={rollen.map((r) => ({
            value: r,
            label: t(ROLLEN_NAMEN[r] ?? r),
          }))}
          value={f.rolle}
          onChange={(v) => v && set("rolle", v)}
          allowDeselect={false}
        />
        {mail ? (
          <Checkbox
            label={t(
              "Einladung per E-Mail (sonst zeigt Basalt ein Startkennwort)",
            )}
            checked={f.einladen}
            onChange={(e) => set("einladen", e.currentTarget.checked)}
          />
        ) : (
          <Text size="xs" c="dimmed">
            {t(
              "Keycloak verschickt keine E-Mails (kein SMTP eingerichtet) – Basalt zeigt nach dem Anlegen ein Startkennwort.",
            )}
          </Text>
        )}
        {anlegen.error && <Fehler kompakt error={anlegen.error} />}
        <Group justify="flex-end">
          <Button
            type="submit"
            loading={anlegen.isPending}
            disabled={!f.email.trim() && !f.username.trim()}
            leftSection={<IconUserPlus size={16} />}
          >
            {t("Hinzufügen")}
          </Button>
        </Group>
      </Stack>
    </form>
  );
}

type Aktion = "kennwort" | "faktor" | "sperren" | "entsperren" | "entfernen";

/** Person management of the tenant: create accounts in Keycloak, roles,
 * password, second factor, blocking (Administration and ISB). */
export function Benutzerverwaltung() {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["benutzerverwaltung"],
    queryFn: api.benutzerverwaltung,
  });
  const [suche, setSuche] = useState("");
  const [neu, setNeu] = useState(false);
  const [kennwort, setKennwort] = useState<{
    wer: string;
    kennwort: string;
  } | null>(null);
  const [frage, setFrage] = useState<{ p: VerwaltetePerson; a: Aktion } | null>(
    null,
  );
  const neuLaden = () => {
    void qc.invalidateQueries({ queryKey: ["benutzerverwaltung"] });
    void qc.invalidateQueries({ queryKey: ["personen"] });
  };
  const fehler = (e: Error) =>
    notifications.show({ color: "red", message: tServer(e.message) });
  const rolle = useMutation({
    mutationFn: (x: { u: string; r: string }) => api.personRolle(x.u, x.r),
    onSuccess: (p) => {
      neuLaden();
      notifications.show({
        color: "green",
        message: t(
          "Rolle von {{p}} geändert – gilt ab der nächsten Anmeldung",
          { p: p.username },
        ),
      });
    },
    onError: fehler,
  });
  const ausfuehren = useMutation({
    mutationFn: async ({ p, a }: { p: VerwaltetePerson; a: Aktion }) => {
      switch (a) {
        case "kennwort": {
          const r = await api.personKennwort(p.username);
          setKennwort({ wer: p.username, kennwort: r.startkennwort });
          return;
        }
        case "faktor":
          await api.personZweiterFaktor(p.username);
          return;
        case "sperren":
        case "entsperren":
          await api.personAktiv(p.username, a === "entsperren");
          return;
        case "entfernen":
          await api.personEntfernen(p.username);
      }
    },
    onSuccess: () => {
      setFrage(null);
      neuLaden();
    },
    onError: (e: Error) => {
      setFrage(null);
      fehler(e);
    },
  });
  const liste = useMemo(() => {
    const s = suche.trim().toLowerCase();
    return (q.data?.personen ?? []).filter(
      (p) =>
        !s ||
        p.username.toLowerCase().includes(s) ||
        p.name.toLowerCase().includes(s) ||
        (p.email ?? "").toLowerCase().includes(s),
    );
  }, [q.data, suche]);
  const seiten = useSeiten(liste, [suche]);
  if (q.error) return <Fehler error={q.error} />;
  const d = q.data;
  if (!d) return null;
  if (!d.verfuegbar) {
    return (
      <Alert color="orange" variant="light">
        {t(d.hinweis ?? "")}
      </Alert>
    );
  }
  const rollenName = (r: string) => t(ROLLEN_NAMEN[r] ?? r);
  // Why an action is not possible for this person ("" = possible).
  const grund = (p: VerwaltetePerson, kontoweit: boolean) => {
    if (p.dienstkonto) return t("Dienstkonten ändert Basalt nicht");
    if (p.ich) return t("Das eigene Konto änderst du hier nicht");
    if (p.privilegiert && !d.ichBetreiber)
      return t(
        "Konto mit Verwaltungsrechten in Keycloak – ändert nur der Betrieb",
      );
    if (p.betreiber && !d.ichBetreiber)
      return t("Konto des Betriebs – ändert nur der Betrieb");
    if (p.rollen.includes("grc-admin") && !d.rollen.includes("grc-admin"))
      return t("Die Rolle Administration ändert nur die Administration");
    if (kontoweit && !d.ichBetreiber && !p.nurHier)
      return t("Gehört auch zu anderen Mandanten – das ändert der Betrieb");
    if (kontoweit && !d.ichBetreiber && !p.eigen)
      return t(
        "Nicht hier angelegt – Kennwort, zweiten Faktor und Sperre ändert der Betrieb",
      );
    return "";
  };
  const frageText = (a: Aktion, p: string) =>
    ({
      kennwort: t(
        "Neues Startkennwort für {{p}} erzeugen? Das bisherige Kennwort gilt dann nicht mehr, laufende Sitzungen enden.",
        { p },
      ),
      faktor: t(
        "Zweiten Faktor von {{p}} zurücksetzen? Bei der nächsten Anmeldung richtet die Person ihn neu ein.",
        { p },
      ),
      sperren: t(
        "Konto {{p}} sperren? Die Person kann sich nirgends mehr anmelden, laufende Sitzungen enden.",
        { p },
      ),
      entsperren: t("Konto {{p}} wieder freigeben?", { p }),
      entfernen: t(
        "{{p}} aus diesem Mandanten entfernen? Das Konto bleibt bestehen, Rechte in anderen Mandanten auch.",
        { p },
      ),
    })[a];
  return (
    <Stack>
      <Text size="sm" c="dimmed" maw={820}>
        {t(
          "Hier legst du Personen für diesen Mandanten an und vergibst ihre Rolle. Basalt schreibt das direkt in Keycloak; neue Rechte gelten ab der nächsten Anmeldung der Person. Wer über einen Identity Provider (z. B. Entra ID) kommt, erhält die Rolle meist über dessen Gruppen – siehe Betrieb → Anmeldung.",
        )}
      </Text>
      {kennwort && (
        <Stack gap={4}>
          <Startkennwort wer={kennwort.wer} kennwort={kennwort.kennwort} />
          <Group justify="flex-end">
            <Button
              size="xs"
              variant="subtle"
              onClick={() => setKennwort(null)}
            >
              {t("Erledigt – Kennwort ausblenden")}
            </Button>
          </Group>
        </Stack>
      )}
      <Group justify="space-between">
        <TextInput
          leftSection={<IconSearch size={16} />}
          placeholder={t("Person suchen")}
          aria-label={t("Person suchen")}
          value={suche}
          onChange={(e) => setSuche(e.currentTarget.value)}
          maw={320}
        />
        <Button
          leftSection={<IconUserPlus size={16} />}
          onClick={() => setNeu(true)}
        >
          {t("Person hinzufügen")}
        </Button>
      </Group>
      <Table.ScrollContainer minWidth={760}>
        <Table verticalSpacing={6}>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t("Person")}</Table.Th>
              <Table.Th w={200}>{t("Rolle")}</Table.Th>
              <Table.Th>{t("Status")}</Table.Th>
              <Table.Th w={48} />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {seiten.eintraege.map((p) => {
              const sperre = grund(p, false);
              const kontoweit = grund(p, true);
              const foederiert = p.foederiert.length > 0;
              return (
                <Table.Tr key={p.username}>
                  <Table.Td>
                    <Text size="sm" fw={600}>
                      {p.name || p.username}
                    </Text>
                    <Text size="xs" c="dimmed">
                      {p.username}
                      {p.email && p.email !== p.username ? ` · ${p.email}` : ""}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    {sperre ? (
                      <Tooltip label={sperre}>
                        <Text size="sm">
                          {p.rollen.map(rollenName).join(", ") || "–"}
                        </Text>
                      </Tooltip>
                    ) : (
                      <Select
                        size="xs"
                        aria-label={t("Rolle von {{p}}", { p: p.username })}
                        data={d.rollen.map((r) => ({
                          value: r,
                          label: rollenName(r),
                        }))}
                        value={p.rollen.length === 1 ? p.rollen[0] : null}
                        placeholder={
                          p.rollen.map(rollenName).join(", ") || t("keine")
                        }
                        onChange={(v) =>
                          v && rolle.mutate({ u: p.username, r: v })
                        }
                        allowDeselect={false}
                        disabled={rolle.isPending}
                      />
                    )}
                  </Table.Td>
                  <Table.Td>
                    <Group gap={4}>
                      {!p.aktiv && (
                        <Badge size="xs" color="red">
                          {t("gesperrt")}
                        </Badge>
                      )}
                      {foederiert ? (
                        <Badge size="xs" variant="light" color="grape">
                          {t("über {{i}}", { i: p.foederiert.join(", ") })}
                        </Badge>
                      ) : p.zweiterFaktor ? (
                        <Badge size="xs" variant="light" color="teal">
                          {t("zweiter Faktor")}
                        </Badge>
                      ) : (
                        <Badge size="xs" variant="light" color="gray">
                          {t("ohne zweiten Faktor")}
                        </Badge>
                      )}
                      {p.wartetAuf.length > 0 && (
                        <Badge size="xs" variant="light" color="orange">
                          {t("erste Anmeldung ausstehend")}
                        </Badge>
                      )}
                      {!p.nurHier && (
                        <Badge size="xs" variant="outline" color="gray">
                          {t("auch in anderen Mandanten")}
                        </Badge>
                      )}
                    </Group>
                  </Table.Td>
                  <Table.Td>
                    <Menu position="bottom-end" withinPortal>
                      <Menu.Target>
                        <ActionIcon
                          variant="subtle"
                          aria-label={t("Aktionen für {{p}}", {
                            p: p.username,
                          })}
                        >
                          <IconDots size={16} />
                        </ActionIcon>
                      </Menu.Target>
                      <Menu.Dropdown>
                        <Menu.Item
                          leftSection={<IconKey size={14} />}
                          disabled={!!kontoweit || foederiert || !p.aktiv}
                          onClick={() => setFrage({ p, a: "kennwort" })}
                        >
                          {t("Neues Startkennwort")}
                        </Menu.Item>
                        <Menu.Item
                          leftSection={<IconShieldOff size={14} />}
                          disabled={
                            !!kontoweit || foederiert || !p.zweiterFaktor
                          }
                          onClick={() => setFrage({ p, a: "faktor" })}
                        >
                          {t("Zweiten Faktor zurücksetzen")}
                        </Menu.Item>
                        <Menu.Item
                          leftSection={
                            p.aktiv ? (
                              <IconLock size={14} />
                            ) : (
                              <IconLockOpen size={14} />
                            )
                          }
                          disabled={!!kontoweit}
                          onClick={() =>
                            setFrage({
                              p,
                              a: p.aktiv ? "sperren" : "entsperren",
                            })
                          }
                        >
                          {p.aktiv ? t("Konto sperren") : t("Konto freigeben")}
                        </Menu.Item>
                        <Menu.Divider />
                        <Menu.Item
                          color="red"
                          leftSection={<IconUserMinus size={14} />}
                          disabled={!!sperre}
                          onClick={() => setFrage({ p, a: "entfernen" })}
                        >
                          {t("Aus diesem Mandanten entfernen")}
                        </Menu.Item>
                        {(kontoweit || sperre) && (
                          <>
                            <Menu.Divider />
                            <Menu.Label
                              maw={260}
                              style={{ whiteSpace: "normal" }}
                            >
                              {kontoweit || sperre}
                            </Menu.Label>
                          </>
                        )}
                      </Menu.Dropdown>
                    </Menu>
                  </Table.Td>
                </Table.Tr>
              );
            })}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      <Blaettern {...seiten.leiste} />
      {d.hinweis && (
        <Text size="xs" c="dimmed">
          {t(d.hinweis)}
        </Text>
      )}
      <Modal
        opened={neu}
        onClose={() => setNeu(false)}
        title={t("Person hinzufügen")}
        size="lg"
      >
        <PersonAnlegen
          rollen={d.rollen}
          mail={d.mail}
          onDone={(e) => {
            setNeu(false);
            neuLaden();
            if (e.startkennwort)
              setKennwort({
                wer: e.person.username,
                kennwort: e.startkennwort,
              });
            notifications.show({
              color: "green",
              message: e.neu
                ? e.eingeladen
                  ? t("{{p}} angelegt und per E-Mail eingeladen", {
                      p: e.person.username,
                    })
                  : t("{{p}} angelegt", { p: e.person.username })
                : t("Bestehendes Konto {{p}} diesem Mandanten hinzugefügt", {
                    p: e.person.username,
                  }),
            });
          }}
        />
      </Modal>
      <Modal
        opened={!!frage}
        onClose={() => setFrage(null)}
        title={t("Bitte bestätigen")}
      >
        {frage && (
          <Stack>
            <Text size="sm">{frageText(frage.a, frage.p.username)}</Text>
            <Group justify="flex-end">
              <Button variant="default" onClick={() => setFrage(null)}>
                {t("Abbrechen")}
              </Button>
              <Button
                color={frage.a === "entsperren" ? undefined : "red"}
                loading={ausfuehren.isPending}
                onClick={() => ausfuehren.mutate(frage)}
              >
                {t("Ausführen")}
              </Button>
            </Group>
          </Stack>
        )}
      </Modal>
    </Stack>
  );
}
