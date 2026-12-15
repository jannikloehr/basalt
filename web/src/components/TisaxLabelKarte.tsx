import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Badge,
  Button,
  Card,
  Group,
  Modal,
  MultiSelect,
  SegmentedControl,
  Stack,
  Text,
  TextInput,
  Textarea,
} from "@mantine/core";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { notifications } from "@mantine/notifications";
import type { TisaxLabel } from "../api";
import { useApi } from "../lib/context";
import { locale, tServer } from "../i18n";

const STATUS: Record<TisaxLabel["status"], { farbe: string; text: string }> = {
  gueltig: { farbe: "green", text: "gültig" },
  laeuft_ab: { farbe: "orange", text: "läuft bald ab" },
  abgelaufen: { farbe: "red", text: "abgelaufen" },
  ohne_datum: { farbe: "gray", text: "ohne Gültigkeit" },
};

const datum = (d: string | null) =>
  d ? new Date(d + "T00:00:00").toLocaleDateString(locale()) : "–";

/** TISAX label of the Verbund: level, objectives, validity (three years
 * from the assessment); Basalt reminds 90 days before it expires. */
export function TisaxLabelKarte({
  vid,
  label,
  zielNamen,
  writable,
}: {
  vid: string;
  label: TisaxLabel | null;
  zielNamen: Record<string, string>;
  writable: boolean;
}) {
  const { t } = useTranslation();
  const [offen, setOffen] = useState(false);
  return (
    <Card>
      <Group justify="space-between" align="flex-start">
        <div>
          <Text fw={700}>{t("TISAX-Label")}</Text>
          {label ? (
            <Stack gap={4} mt={4}>
              <Group gap="xs">
                <Badge variant="light">{label.assessmentLevel}</Badge>
                {label.scopeId && (
                  <Text size="sm" ff="monospace">
                    {label.scopeId}
                  </Text>
                )}
                <Badge color={STATUS[label.status].farbe}>
                  {t(STATUS[label.status].text)}
                </Badge>
              </Group>
              <Text size="sm">
                {t("Assessment")}: {datum(label.assessmentAm)} ·{" "}
                {t("gültig bis")}: {datum(label.gueltigBis)}
              </Text>
              {label.ziele.length > 0 && (
                <Text size="sm" c="dimmed">
                  {label.ziele.map((z) => t(zielNamen[z] ?? z)).join("; ")}
                </Text>
              )}
              {label.bemerkung && (
                <Text size="sm" c="dimmed">
                  {label.bemerkung}
                </Text>
              )}
            </Stack>
          ) : (
            <Text size="sm" c="dimmed" maw={640}>
              {t(
                "Noch kein Label erfasst. Mit Assessment-Datum und Gültigkeit erinnert Basalt 90 Tage vor dem Ablauf an das Re-Assessment (Erinnerungsmail, Kalender, Portfolio).",
              )}
            </Text>
          )}
        </div>
        {writable && (
          <Button size="xs" variant="light" onClick={() => setOffen(true)}>
            {label ? t("Bearbeiten") : t("Label erfassen")}
          </Button>
        )}
      </Group>
      {offen && (
        <LabelDialog
          vid={vid}
          label={label}
          zielNamen={zielNamen}
          onClose={() => setOffen(false)}
        />
      )}
    </Card>
  );
}

function LabelDialog({
  vid,
  label,
  zielNamen,
  onClose,
}: {
  vid: string;
  label: TisaxLabel | null;
  zielNamen: Record<string, string>;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const qc = useQueryClient();
  const [f, setF] = useState({
    scopeId: label?.scopeId ?? "",
    assessmentLevel: label?.assessmentLevel ?? ("AL2" as "AL2" | "AL3"),
    ziele: label?.ziele ?? [],
    assessmentAm: label?.assessmentAm ?? "",
    gueltigBis: label?.gueltigBis ?? "",
    bemerkung: label?.bemerkung ?? "",
  });
  const fertig = () => {
    qc.invalidateQueries({ queryKey: ["verbuende", vid, "tisax"] });
    onClose();
  };
  const fehler = (e: Error) =>
    notifications.show({ color: "red", message: tServer(e.message) });
  const speichern = useMutation({
    mutationFn: () =>
      api.putTisaxLabel(vid, {
        ...f,
        assessmentAm: f.assessmentAm || null,
        gueltigBis: f.gueltigBis || null,
        version: label?.version ?? 0,
      }),
    onSuccess: () => {
      notifications.show({ color: "green", message: t("Label gespeichert") });
      fertig();
    },
    onError: fehler,
  });
  const loeschen = useMutation({
    mutationFn: () => api.deleteTisaxLabel(vid),
    onSuccess: fertig,
    onError: fehler,
  });
  return (
    <Modal opened onClose={onClose} title={t("TISAX-Label")} size="lg">
      <Stack>
        <Group grow align="flex-end">
          <TextInput
            label={t("Scope-ID (ENX)")}
            value={f.scopeId}
            maxLength={50}
            onChange={(e) => setF({ ...f, scopeId: e.currentTarget.value })}
          />
          <div>
            <Text size="sm" fw={500} mb={4}>
              {t("Assessment-Level")}
            </Text>
            <SegmentedControl
              value={f.assessmentLevel}
              onChange={(v) =>
                setF({ ...f, assessmentLevel: v as "AL2" | "AL3" })
              }
              data={["AL2", "AL3"]}
            />
          </div>
        </Group>
        <MultiSelect
          label={t("Assessment-Ziele")}
          data={Object.entries(zielNamen).map(([value, l]) => ({
            value,
            label: t(l),
          }))}
          value={f.ziele}
          onChange={(ziele) => setF({ ...f, ziele })}
        />
        <Group grow>
          <TextInput
            type="date"
            label={t("Assessment am")}
            value={f.assessmentAm}
            onChange={(e) =>
              setF({ ...f, assessmentAm: e.currentTarget.value })
            }
          />
          <TextInput
            type="date"
            label={t("Gültig bis")}
            description={t("leer: drei Jahre nach dem Assessment")}
            value={f.gueltigBis}
            onChange={(e) => setF({ ...f, gueltigBis: e.currentTarget.value })}
          />
        </Group>
        <Textarea
          label={t("Bemerkung")}
          autosize
          minRows={2}
          maxLength={4000}
          value={f.bemerkung}
          onChange={(e) => setF({ ...f, bemerkung: e.currentTarget.value })}
        />
        <Group justify="space-between">
          {label ? (
            <Button
              variant="subtle"
              color="red"
              loading={loeschen.isPending}
              onClick={() => loeschen.mutate()}
            >
              {t("Label entfernen")}
            </Button>
          ) : (
            <span />
          )}
          <Group>
            <Button variant="default" onClick={onClose}>
              {t("Abbrechen")}
            </Button>
            <Button
              loading={speichern.isPending}
              onClick={() => speichern.mutate()}
            >
              {t("Speichern")}
            </Button>
          </Group>
        </Group>
      </Stack>
    </Modal>
  );
}
