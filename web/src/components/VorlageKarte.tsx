import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Alert,
  Anchor,
  Button,
  Card,
  Group,
  Stack,
  Text,
  TextInput,
  Textarea,
  Title,
} from "@mantine/core";
import { IconTemplate } from "@tabler/icons-react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { Herkunft, VorlageMeta } from "../api";
import { useApi } from "../lib/context";

const leer: VorlageMeta = {
  titel: "",
  herausgeber: "",
  version: "",
  quelle: "",
  hinweis: "",
  branche: "",
};

function Quelle({ q }: { q?: string }) {
  if (!q) return null;
  return /^https:\/\//.test(q) ? (
    <Anchor href={q} target="_blank" rel="noopener noreferrer" size="sm">
      {q}
    </Anchor>
  ) : (
    <Text size="sm">{q}</Text>
  );
}

/** Herkunft (built from template X) and marking a Verbund as template. */
export function VorlageKarte({
  vid,
  vorlage,
  herkunft,
  editable,
}: {
  vid: string;
  vorlage?: VorlageMeta;
  herkunft?: Herkunft;
  editable: boolean;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const [form, setForm] = useState<VorlageMeta | null>(null);
  const fertig = () => {
    setForm(null);
    qc.invalidateQueries({ queryKey: ["verbuende", vid] });
    qc.invalidateQueries({ queryKey: ["vorlagen"] });
  };
  const speichern = useMutation({
    mutationFn: (v: VorlageMeta) => api.setVorlage(vid, v),
    onSuccess: fertig,
  });
  const entfernen = useMutation({
    mutationFn: () => api.deleteVorlage(vid),
    onSuccess: fertig,
  });
  if (!herkunft && !vorlage && !editable) return null;
  const feld = (k: keyof VorlageMeta) => ({
    value: form?.[k] ?? "",
    onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
      setForm({ ...(form ?? leer), [k]: e.currentTarget.value }),
  });
  return (
    <Card mt="lg">
      <Group gap="xs" mb="sm">
        <IconTemplate size={18} aria-hidden />
        <Title order={2} size="h4">
          {t("Vorlage & Herkunft")}
        </Title>
      </Group>
      <Stack gap="sm">
        {herkunft && (
          <div>
            <Text size="sm" fw={500}>
              {t("Basiert auf")}: {herkunft.titel}
              {herkunft.version ? ` (${t("Version")} ${herkunft.version})` : ""}
            </Text>
            {herkunft.herausgeber && (
              <Text size="sm" c="dimmed">
                {t("Herausgeber")}: {herkunft.herausgeber}
              </Text>
            )}
            <Quelle q={herkunft.quelle} />
            <Text size="xs" c="dimmed" mt={4}>
              {t(
                "Abweichungen von der Vorlage dokumentierst du in der Modellierung (Ausnahmen, Baustein-Entscheidungen).",
              )}
            </Text>
          </div>
        )}
        {vorlage && !form && (
          <Alert
            variant="light"
            color="teal"
            title={t("Dieser Verbund ist eine Vorlage")}
          >
            <Text size="sm">
              {vorlage.titel}
              {vorlage.version ? ` · ${t("Version")} ${vorlage.version}` : ""}
              {vorlage.herausgeber ? ` · ${vorlage.herausgeber}` : ""}
              {vorlage.branche ? ` · ${vorlage.branche}` : ""}
            </Text>
            <Quelle q={vorlage.quelle} />
            {vorlage.hinweis && (
              <Text size="sm" c="dimmed">
                {vorlage.hinweis}
              </Text>
            )}
          </Alert>
        )}
        {editable && !form && (
          <Group gap="xs">
            <Button
              size="xs"
              variant="light"
              onClick={() => setForm({ ...leer, ...vorlage })}
            >
              {vorlage
                ? t("Angaben bearbeiten")
                : t("Als Vorlage kennzeichnen")}
            </Button>
            {vorlage && (
              <Button
                size="xs"
                variant="subtle"
                color="red"
                loading={entfernen.isPending}
                onClick={() => entfernen.mutate()}
              >
                {t("Kennzeichnung entfernen")}
              </Button>
            )}
          </Group>
        )}
        {form && (
          <Stack gap="xs">
            <Text size="sm" c="dimmed">
              {t(
                "Vorlagen erscheinen bei „Aus Vorlage“ zuerst – auch für dich in anderen Mandanten. Kennzeichne nur Verbünde ohne Kundendaten.",
              )}
            </Text>
            <TextInput
              label={t("Titel der Vorlage")}
              required
              maxLength={200}
              {...feld("titel")}
            />
            <Group grow>
              <TextInput
                label={t("Herausgeber")}
                maxLength={200}
                {...feld("herausgeber")}
              />
              <TextInput
                label={t("Version")}
                maxLength={60}
                {...feld("version")}
              />
              <TextInput
                label={t("Branche")}
                placeholder={t("z. B. Handwerk, Logistik")}
                maxLength={100}
                {...feld("branche")}
              />
            </Group>
            <TextInput
              label={t("Quelle (Link oder Fundstelle)")}
              maxLength={500}
              {...feld("quelle")}
            />
            <Textarea
              label={t("Hinweis zur Anwendung")}
              maxLength={2000}
              autosize
              minRows={2}
              {...feld("hinweis")}
            />
            {speichern.error && (
              <Alert color="red">{speichern.error.message}</Alert>
            )}
            <Group justify="flex-end">
              <Button variant="default" onClick={() => setForm(null)}>
                {t("Abbrechen")}
              </Button>
              <Button
                disabled={!form.titel.trim()}
                loading={speichern.isPending}
                onClick={() => speichern.mutate(form)}
              >
                {t("Speichern")}
              </Button>
            </Group>
          </Stack>
        )}
      </Stack>
    </Card>
  );
}
