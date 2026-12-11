import { useState } from "react";
import {
  ActionIcon,
  Alert,
  Button,
  FileButton,
  Group,
  Stack,
  Text,
  TextInput,
  Tooltip,
} from "@mantine/core";
import { IconDownload, IconPaperclip, IconTrash } from "@tabler/icons-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import { useTranslation } from "react-i18next";
import type { Nachweis } from "../api";
import { locale } from "../i18n";
import { useApi } from "../lib/context";

const ERLAUBT = ".pdf,.png,.jpg,.jpeg,.docx,.xlsx,.pptx,.txt,.csv,.md,.log";

const groesse = (b: number) =>
  b < 1024 * 1024
    ? `${Math.max(1, Math.round(b / 1024))} KB`
    : `${(b / 1024 / 1024).toFixed(1)} MB`;

/** Evidence files for one requirement on one target object (or the Verbund). */
export function Nachweise({
  vid,
  anforderungId,
  zielobjektId,
  writable,
}: {
  vid: string;
  anforderungId: string;
  zielobjektId: string | null;
  writable: boolean;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const [beschreibung, setBeschreibung] = useState("");
  const key = ["verbuende", vid, "nachweise", anforderungId];
  const q = useQuery({
    queryKey: key,
    queryFn: () => api.nachweise(vid, anforderungId),
  });
  const liste = (q.data ?? []).filter(
    (n) => (n.zielobjektId ?? null) === zielobjektId,
  );
  const hoch = useMutation({
    mutationFn: (f: File) =>
      api.uploadNachweis(vid, f, { anforderungId, zielobjektId, beschreibung }),
    onSuccess: (n) => {
      setBeschreibung("");
      qc.invalidateQueries({ queryKey: key });
      notifications.show({
        color: "green",
        message: t("Nachweis „{{name}}“ hochgeladen", { name: n.dateiname }),
      });
    },
  });
  const weg = useMutation({
    mutationFn: (n: Nachweis) =>
      api.deleteNachweis(n.id, t("Nachweis entfernt")),
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
    onError: (e) => notifications.show({ color: "red", message: e.message }),
  });
  return (
    <Stack gap="xs">
      <Text fw={600} size="sm">
        {t("Nachweise")}
      </Text>
      {liste.length === 0 && (
        <Text size="sm" c="dimmed">
          {t(
            "Noch keine Nachweise. Belege wie Richtlinien, Konfigurationsauszüge oder Protokolle erleichtern das Audit.",
          )}
        </Text>
      )}
      {liste.map((n) => (
        <Group key={n.id} justify="space-between" wrap="nowrap" gap="xs">
          <div style={{ minWidth: 0 }}>
            <Text size="sm" fw={500} lineClamp={1}>
              {n.dateiname}
            </Text>
            <Text size="xs" c="dimmed" lineClamp={1}>
              {groesse(n.groesse)} ·{" "}
              {new Date(n.createdAt).toLocaleDateString(locale())} ·{" "}
              {n.createdBy}
              {n.beschreibung ? ` · ${n.beschreibung}` : ""}
            </Text>
          </div>
          <Group gap={4} wrap="nowrap">
            <Tooltip label={t("Herunterladen")}>
              <ActionIcon
                variant="subtle"
                aria-label={t("{{name}} herunterladen", { name: n.dateiname })}
                onClick={() => void api.downloadNachweis(n)}
              >
                <IconDownload size={16} />
              </ActionIcon>
            </Tooltip>
            {writable && (
              <Tooltip label={t("Entfernen")}>
                <ActionIcon
                  variant="subtle"
                  color="red"
                  aria-label={t("{{name}} entfernen", { name: n.dateiname })}
                  loading={weg.isPending}
                  onClick={() => weg.mutate(n)}
                >
                  <IconTrash size={16} />
                </ActionIcon>
              </Tooltip>
            )}
          </Group>
        </Group>
      ))}
      {writable && (
        <Group align="flex-end" gap="xs" wrap="nowrap">
          <TextInput
            style={{ flex: 1 }}
            size="sm"
            placeholder={t("Beschreibung (optional)")}
            aria-label={t("Beschreibung des Nachweises")}
            maxLength={2000}
            value={beschreibung}
            onChange={(e) => setBeschreibung(e.currentTarget.value)}
          />
          <FileButton onChange={(f) => f && hoch.mutate(f)} accept={ERLAUBT}>
            {(props) => (
              <Button
                {...props}
                size="sm"
                variant="light"
                leftSection={<IconPaperclip size={16} />}
                loading={hoch.isPending}
              >
                {t("Datei hochladen")}
              </Button>
            )}
          </FileButton>
        </Group>
      )}
      {writable && (
        <Text size="xs" c="dimmed">
          {t(
            "PDF, PNG, JPEG, DOCX, XLSX, PPTX oder Text, höchstens 10 MB. Der Dateityp wird am Inhalt geprüft.",
          )}
        </Text>
      )}
      {hoch.error && <Alert color="red">{hoch.error.message}</Alert>}
    </Stack>
  );
}
