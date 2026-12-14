import { useTranslation } from "react-i18next";
import { MailKarte } from "../components/MailKarte";
import { KalenderAboKarte } from "../components/KalenderAboKarte";
import { BrandingBibliothek } from "../components/BrandingBibliothek";
import { useEffect, useState } from "react";
import {
  Alert,
  Box,
  Button,
  Card,
  ColorInput,
  FileButton,
  Grid,
  Group,
  Image,
  Select,
  Stack,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import { IconPhotoUp, IconTrash } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import { canDelete, canVerwalten, type Branding } from "../api";
import { useApi, useMe } from "../lib/context";
import { RisikomatrixEditor } from "../components/RisikomatrixEditor";

const MAX_LOGO = 512 * 1024;

export function EinstellungenPage() {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const { data: me } = useMe();
  const editable = canVerwalten(me); // isb / grc-admin / berater
  const liste = useQuery({ queryKey: ["brandings"], queryFn: api.brandings });
  const [gewaehlt, setGewaehlt] = useState<string | null>(null);
  const [b, setB] = useState<Branding | null>(null);
  const [fehler, setFehler] = useState<string | null>(null);
  const NEU = "__neu";
  useEffect(() => {
    const l = liste.data;
    if (!l) return;
    if (gewaehlt === NEU) return;
    const x = l.find((y) => y.id === gewaehlt) ?? l[0];
    if (x) {
      setGewaehlt(x.id ?? null);
      setB(x);
    } else {
      setGewaehlt(NEU);
      setB({
        name: t("Standard"),
        organisation: "",
        primaerfarbe: "#2B6787",
        fusszeile: "",
        einstufung: "Intern",
        logo: null,
      });
    }
  }, [liste.data, gewaehlt, t]);
  const neu = () => {
    setGewaehlt(NEU);
    setB({
      name: "",
      organisation: "",
      primaerfarbe: "#2B6787",
      fusszeile: "",
      einstufung: "Intern",
      logo: null,
    });
  };
  const fertig = (saved?: Branding) => {
    // Put the saved branding into the list first, so the selection does not
    // fall back to the default until the list is reloaded.
    if (saved?.id) {
      qc.setQueryData<Branding[]>(["brandings"], (l) =>
        l?.some((x) => x.id === saved.id)
          ? l.map((x) => (x.id === saved.id ? saved : x))
          : [...(l ?? []), saved],
      );
      setGewaehlt(saved.id);
    }
    qc.invalidateQueries({ queryKey: ["brandings"] });
    qc.invalidateQueries({ queryKey: ["branding"] });
  };

  const save = useMutation({
    mutationFn: () => (b!.id ? api.updateBranding(b!) : api.createBranding(b!)),
    onSuccess: (saved) => {
      fertig(saved);
      notifications.show({
        color: "green",
        message: t("Branding gespeichert"),
      });
    },
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });
  const alsStandard = useMutation({
    mutationFn: () => api.standardBranding(b!.id!),
    onSuccess: () => fertig(),
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });
  const loeschen = useMutation({
    mutationFn: () => api.deleteBranding(b!.id!),
    onSuccess: () => {
      setGewaehlt(null);
      fertig();
    },
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });

  const loadLogo = (file: File | null) => {
    setFehler(null);
    if (!file) return;
    if (!["image/png", "image/jpeg"].includes(file.type))
      return setFehler("Bitte PNG oder JPEG verwenden.");
    if (file.size > MAX_LOGO)
      return setFehler("Das Logo darf höchstens 512 KB groß sein.");
    const reader = new FileReader();
    reader.onload = () =>
      setB((x) => (x ? { ...x, logo: String(reader.result) } : x));
    reader.readAsDataURL(file);
  };

  if (!b) return null;
  return (
    <Stack maw={1100}>
      <div>
        <Title order={1} size="h2">
          {t("Einstellungen")}
        </Title>
        <Text size="sm" c="dimmed">
          {t("Corporate Design für alle Reports dieses Mandanten.")}
        </Text>
      </div>
      <MailKarte />
      <KalenderAboKarte />
      {!editable && (
        <Alert color="gray">
          {t("Brandings ändern ISB, Berater und Administration.")}
        </Alert>
      )}
      <Grid gap="lg">
        <Grid.Col span={{ base: 12, md: 6 }}>
          <Card>
            <Group justify="space-between" mb="md">
              <Title order={2} size="h4">
                {t("Branding")}
              </Title>
              {editable && (
                <Button size="compact-sm" variant="light" onClick={neu}>
                  {t("Neues Branding")}
                </Button>
              )}
            </Group>
            <Stack>
              <Select
                label={t("Branding für")}
                description={t(
                  "Mehrere Brandings, z. B. eines je Kunde. Jeder Informationsverbund wählt seins in den Stammdaten; sonst gilt der Standard.",
                )}
                data={[
                  ...(liste.data ?? []).map((x) => ({
                    value: x.id!,
                    label:
                      x.standard && x.name !== "Standard"
                        ? `${x.name} (${t("Standard")})`
                        : x.standard
                          ? t("Standard")
                          : x.name!,
                  })),
                  ...(gewaehlt === NEU
                    ? [{ value: NEU, label: t("Neues Branding") }]
                    : []),
                ]}
                value={gewaehlt}
                onChange={(v) => v && setGewaehlt(v)}
                allowDeselect={false}
              />
              <TextInput
                label={t("Name des Brandings")}
                required
                maxLength={120}
                value={b.name ?? ""}
                onChange={(e) => setB({ ...b, name: e.currentTarget.value })}
                readOnly={!editable}
              />
              <TextInput
                label={t("Organisation")}
                maxLength={200}
                value={b.organisation}
                onChange={(e) =>
                  setB({ ...b, organisation: e.currentTarget.value })
                }
                readOnly={!editable}
              />
              <ColorInput
                label={t("Primärfarbe")}
                format="hex"
                withEyeDropper={false}
                value={b.primaerfarbe}
                onChange={(v) => setB({ ...b, primaerfarbe: v.toUpperCase() })}
                disabled={!editable}
                // Muted colours: the brand colour appears as a rule and in
                // headings, status colours keep their meaning.
                swatches={[
                  "#1F4E5F",
                  "#1D3557",
                  "#2E363E",
                  "#2F5D3A",
                  "#6B2737",
                  "#7A5410",
                  "#4B3F72",
                ]}
              />
              <TextInput
                label={t("Standard-Einstufung")}
                description={t("z. B. Intern, Vertraulich, VS-NfD")}
                maxLength={60}
                value={b.einstufung}
                onChange={(e) =>
                  setB({ ...b, einstufung: e.currentTarget.value })
                }
                readOnly={!editable}
              />
              <TextInput
                label={t("Fußzeile")}
                maxLength={300}
                value={b.fusszeile}
                onChange={(e) =>
                  setB({ ...b, fusszeile: e.currentTarget.value })
                }
                readOnly={!editable}
              />
              <div>
                <Text size="sm" fw={500} mb={4}>
                  {t("Logo")}
                </Text>
                <Group>
                  {b.logo ? (
                    <Box
                      p="xs"
                      style={{
                        border: "1px solid var(--mantine-color-default-border)",
                        borderRadius: 8,
                        background: "white",
                      }}
                    >
                      <Image
                        src={b.logo}
                        h={48}
                        w="auto"
                        fit="contain"
                        alt="Logo"
                      />
                    </Box>
                  ) : (
                    <Text size="sm" c="dimmed">
                      {t("Kein Logo")}
                    </Text>
                  )}
                  {editable && (
                    <>
                      <FileButton
                        onChange={loadLogo}
                        accept="image/png,image/jpeg"
                      >
                        {(props) => (
                          <Button
                            {...props}
                            size="xs"
                            variant="light"
                            leftSection={<IconPhotoUp size={14} />}
                          >
                            {t("Hochladen")}
                          </Button>
                        )}
                      </FileButton>
                      {b.logo && (
                        <Button
                          size="xs"
                          variant="subtle"
                          color="red"
                          leftSection={<IconTrash size={14} />}
                          onClick={() => setB({ ...b, logo: null })}
                        >
                          {t("Entfernen")}
                        </Button>
                      )}
                    </>
                  )}
                </Group>
                <Text size="xs" c="dimmed" mt={4}>
                  {t(
                    "PNG oder JPEG, max. 512 KB. Wird im Kopf von PDF, Word und Excel verwendet.",
                  )}
                </Text>
                {fehler && (
                  <Text size="xs" c="red">
                    {fehler}
                  </Text>
                )}
              </div>
              {editable && (
                <Group justify="space-between">
                  <Group gap="xs">
                    {b.id && !b.standard && (
                      <Button
                        variant="subtle"
                        loading={alsStandard.isPending}
                        onClick={() => alsStandard.mutate()}
                      >
                        {t("Als Standard setzen")}
                      </Button>
                    )}
                    {b.id && !b.standard && (
                      <Button
                        variant="subtle"
                        color="red"
                        loading={loeschen.isPending}
                        onClick={() => loeschen.mutate()}
                      >
                        {t("Löschen")}
                      </Button>
                    )}
                  </Group>
                  <Button
                    loading={save.isPending}
                    disabled={!b.name?.trim()}
                    onClick={() => save.mutate()}
                  >
                    {t("Speichern")}
                  </Button>
                </Group>
              )}
            </Stack>
            {editable && <BrandingBibliothek />}
          </Card>
        </Grid.Col>
        <Grid.Col span={{ base: 12, md: 6 }}>
          <Card>
            <Title order={2} size="h4" mb="md">
              {t("Vorschau")}
            </Title>
            <Box
              p="lg"
              style={{
                background: "white",
                color: "#212529",
                borderRadius: 8,
                border: "1px solid #dee2e6",
                fontFamily: "Arial, sans-serif",
              }}
            >
              <Group justify="space-between" mb={8}>
                <Text size="xs" c="#55616c">
                  {b.organisation}
                </Text>
                <Text size="xs" fw={700} c="#c92a2a">
                  {b.einstufung && `Einstufung: ${b.einstufung}`}
                </Text>
              </Group>
              <Group
                justify="space-between"
                align="flex-end"
                pb={8}
                style={{ borderBottom: `3px solid ${b.primaerfarbe}` }}
              >
                <div>
                  <Text fz={22} fw={700} c={b.primaerfarbe}>
                    {t("A.4 IT-Grundschutz-Check")}
                  </Text>
                  <Text size="xs" c="#6c757d">
                    {b.organisation && `${b.organisation} · `}
                    {t("Informationsverbund Beispiel")}
                  </Text>
                </div>
                {b.logo && (
                  <Image src={b.logo} h={40} w="auto" fit="contain" alt="" />
                )}
              </Group>
              <Text fw={700} c={b.primaerfarbe} mt="md" size="sm">
                {t("Zusammenfassung")}
              </Text>
              <Box
                mt={6}
                style={{
                  display: "grid",
                  gridTemplateColumns: "1fr 1fr",
                  gap: 6,
                }}
              >
                <Box
                  p={6}
                  style={{
                    background: b.primaerfarbe,
                    color: "white",
                    fontSize: 11,
                    fontWeight: 600,
                  }}
                >
                  {t("Kennung")}
                </Box>
                <Box
                  p={6}
                  style={{
                    background: b.primaerfarbe,
                    color: "white",
                    fontSize: 11,
                    fontWeight: 600,
                  }}
                >
                  {t("Status")}
                </Box>
                <Box p={6} style={{ fontSize: 11 }}>
                  ARCH.1.1
                </Box>
                <Box
                  p={6}
                  style={{
                    fontSize: 11,
                    background: "#E6F4EA",
                    color: "#1E7B34",
                    fontWeight: 600,
                  }}
                >
                  umgesetzt
                </Box>
              </Box>
              <Group justify="space-between" mt="lg">
                <Text size="xs" c="#55616c">
                  {b.fusszeile || "A.4 IT-Grundschutz-Check – Beispiel"}
                </Text>
                <Text size="xs" c="#55616c">
                  {t("Seite 1 von 3")}
                </Text>
              </Group>
            </Box>
          </Card>
        </Grid.Col>
      </Grid>
      <RisikomatrixEditor schreibbar={canDelete(me)} />
    </Stack>
  );
}
