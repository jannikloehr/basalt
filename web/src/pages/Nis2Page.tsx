import { locale } from "../i18n";
import { tServer } from "../i18n";
import { useTranslation } from "react-i18next";
import { useEffect, useState } from "react";
import {
  Badge,
  Button,
  Card,
  Checkbox,
  Group,
  List,
  Loader,
  NumberInput,
  Select,
  SimpleGrid,
  Stack,
  Text,
  Textarea,
  Title,
} from "@mantine/core";
import { IconScale } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import { canDelete, type Nis2Angaben } from "../api";
import { useApi, useMe } from "../lib/context";
import { Fehler } from "../components/Fehler";

const KATEGORIE = {
  besonders_wichtig: { label: "Besonders wichtige Einrichtung", color: "red" },
  wichtig: { label: "Wichtige Einrichtung", color: "orange" },
  nicht_betroffen: { label: "Voraussichtlich nicht betroffen", color: "green" },
} as const;

const SONDERFALL: Record<string, string> = {
  kritis: "Betreiber kritischer Anlagen (KRITIS)",
  vertrauensdienst: "Qualifizierter Vertrauensdiensteanbieter",
  tld_dns: "TLD-Namenregister oder DNS-Diensteanbieter",
  oeffentliche_tk:
    "Anbieter öffentlicher elektronischer Kommunikationsnetze oder -dienste",
  einziger_anbieter:
    "Einziger Anbieter eines für Gesellschaft/Wirtschaft wesentlichen Dienstes",
};

// Mirrors the server logic for an immediate preview; the server result is authoritative.
function vorschau(a: Nis2Angaben, anhang: number) {
  const gross =
    a.beschaeftigte >= 250 || (a.umsatzMio > 50 && a.bilanzMio > 43);
  const mittel =
    !gross && (a.beschaeftigte >= 50 || (a.umsatzMio > 10 && a.bilanzMio > 10));
  const s = (x: string) => a.sonderfaelle.includes(x);
  if (
    s("kritis") ||
    s("vertrauensdienst") ||
    s("tld_dns") ||
    (s("oeffentliche_tk") && (gross || mittel))
  )
    return "besonders_wichtig";
  if (s("oeffentliche_tk")) return "wichtig";
  if (anhang === 1 && gross) return "besonders_wichtig";
  if (
    (anhang === 1 && mittel) ||
    (anhang === 2 && (gross || mittel)) ||
    s("einziger_anbieter")
  )
    return "wichtig";
  return "nicht_betroffen";
}

export function Nis2Page() {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const { data: me } = useMe();
  const edit = canDelete(me);
  const q = useQuery({ queryKey: ["nis2"], queryFn: api.nis2 });
  const [a, setA] = useState<Nis2Angaben>({
    sektor: "keiner",
    beschaeftigte: 0,
    umsatzMio: 0,
    bilanzMio: 0,
    sonderfaelle: [],
  });
  const [notiz, setNotiz] = useState("");
  useEffect(() => {
    if (q.data?.ergebnis) {
      setA({
        ...q.data.angaben,
        sonderfaelle: q.data.angaben.sonderfaelle ?? [],
      });
      setNotiz(q.data.notiz);
    }
  }, [q.data]);
  const save = useMutation({
    mutationFn: () => api.putNis2(a, notiz, q.data!.version),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["nis2"] });
      notifications.show({
        color: "green",
        message: t("Betroffenheit gespeichert"),
      });
    },
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });
  if (q.isLoading) return <Loader />;
  if (q.error) return <Fehler error={q.error} />;
  const d = q.data!;
  const anhang = d.sektoren.find((x) => x.key === a.sektor)?.anhang ?? 0;
  const k = KATEGORIE[vorschau(a, anhang)];
  return (
    <Stack maw={1000}>
      <div>
        <Title order={1} size="h2">
          {t("NIS2-Betroffenheit")}
        </Title>
        <Text size="sm" c="dimmed">
          {t(
            "Einstufung der Organisation nach Richtlinie (EU) 2022/2555 (Art. 2, 3, Anhang I/II) mit den Größenschwellen der KMU-Empfehlung 2003/361/EG. Die Prüfung ist eine Orientierung und ersetzt keine rechtliche Bewertung; maßgeblich ist das nationale Umsetzungsgesetz.",
          )}
        </Text>
      </div>
      <Card>
        <Stack>
          <Select
            label={t("Sektor")}
            searchable
            allowDeselect={false}
            readOnly={!edit}
            value={a.sektor}
            data={[1, 2, 0].map((n) => ({
              group:
                n === 1
                  ? "Anhang I – hohe Kritikalität"
                  : n === 2
                    ? "Anhang II – sonstige kritische Sektoren"
                    : "Sonstige",
              items: d.sektoren
                .filter((x) => x.anhang === n)
                .map((x) => ({ value: x.key, label: x.label })),
            }))}
            onChange={(v) => setA({ ...a, sektor: v ?? "keiner" })}
          />
          <SimpleGrid cols={{ base: 1, sm: 3 }}>
            <NumberInput
              label={t("Beschäftigte")}
              min={0}
              readOnly={!edit}
              value={a.beschaeftigte}
              onChange={(v) => setA({ ...a, beschaeftigte: Number(v) || 0 })}
            />
            <NumberInput
              label={t("Jahresumsatz (Mio. €)")}
              min={0}
              decimalScale={1}
              readOnly={!edit}
              value={a.umsatzMio}
              onChange={(v) => setA({ ...a, umsatzMio: Number(v) || 0 })}
            />
            <NumberInput
              label={t("Jahresbilanzsumme (Mio. €)")}
              min={0}
              decimalScale={1}
              readOnly={!edit}
              value={a.bilanzMio}
              onChange={(v) => setA({ ...a, bilanzMio: Number(v) || 0 })}
            />
          </SimpleGrid>
          <Checkbox.Group
            label={t("Besondere Merkmale (unabhängig von der Größe)")}
            value={a.sonderfaelle}
            onChange={(v) => setA({ ...a, sonderfaelle: v })}
          >
            <Stack gap={4} mt={4}>
              {d.sonderfaelle.map((s) => (
                <Checkbox
                  key={s}
                  value={s}
                  label={t(SONDERFALL[s] ?? s)}
                  disabled={!edit}
                />
              ))}
            </Stack>
          </Checkbox.Group>
          <Textarea
            label={t("Notiz")}
            description={t(
              "z. B. Konzernzugehörigkeit, Registrierung beim BSI, Ansprechpartner",
            )}
            autosize
            minRows={2}
            maxLength={4000}
            readOnly={!edit}
            value={notiz}
            onChange={(e) => setNotiz(e.currentTarget.value)}
          />
        </Stack>
      </Card>
      <Card
        withBorder
        style={{ borderColor: `var(--mantine-color-${k.color}-6)` }}
      >
        <Group justify="space-between" align="flex-start">
          <Group>
            <IconScale size={28} />
            <div>
              <Text size="sm" c="dimmed">
                {t("Einstufung")} {d.ergebnis ? "" : "(Vorschau)"}
              </Text>
              <Badge size="xl" color={k.color}>
                {t(k.label)}
              </Badge>
            </div>
          </Group>
          {edit && (
            <Button loading={save.isPending} onClick={() => save.mutate()}>
              {t("Speichern")}
            </Button>
          )}
        </Group>
        {d.ergebnis && (
          <List size="sm" mt="md">
            {d.ergebnis.gruende.map((g) => (
              <List.Item key={g}>{tServer(g)}</List.Item>
            ))}
          </List>
        )}
        {d.ergebnis && k.label !== KATEGORIE[d.ergebnis.kategorie].label && (
          <Text size="xs" c="orange" mt="xs">
            {t("Ungespeicherte Änderungen – gespeichert ist „")}
            {t(KATEGORIE[d.ergebnis.kategorie].label)}“.
          </Text>
        )}
        {d.aktualisiert && (
          <Text size="xs" c="dimmed" mt="xs">
            {t("Zuletzt gespeichert am {{zeit}} von {{von}}", {
              zeit: new Date(d.aktualisiert).toLocaleString(locale()),
              von: d.von,
            })}
          </Text>
        )}
        {vorschau(a, anhang) !== "nicht_betroffen" && (
          <Text size="sm" mt="md">
            {t(
              "Daraus folgen insbesondere die Pflichten nach Art. 20 (Leitung), Art. 21 (Risikomanagementmaßnahmen) und Art. 23 (Meldepflichten) – abgebildet im mitgelieferten Katalog „NIS2“, der sich je Informationsverbund unter „Kataloge wählen“ aktivieren lässt.",
            )}
          </Text>
        )}
      </Card>
    </Stack>
  );
}
