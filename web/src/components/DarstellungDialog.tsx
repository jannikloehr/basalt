import {
  Button,
  Group,
  Modal,
  Radio,
  SegmentedControl,
  Stack,
  Switch,
  Text,
  useMantineColorScheme,
} from "@mantine/core";
import { useTranslation } from "react-i18next";
import { notifications } from "@mantine/notifications";
import {
  GROESSEN,
  SCHRIFTEN,
  STANDARD,
  setzeDarstellung,
  useDarstellung,
} from "../lib/darstellung";
import { SPRACHEN, spracheWechseln, type Sprache } from "../i18n";

/** Personal display and accessibility settings (stored in this browser). */
export function DarstellungDialog({
  opened,
  onClose,
}: {
  opened: boolean;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const d = useDarstellung();
  const { colorScheme, setColorScheme } = useMantineColorScheme();
  return (
    <Modal
      opened={opened}
      onClose={onClose}
      title={t("Darstellung & Barrierefreiheit")}
      size="lg"
    >
      <Stack gap="lg">
        <Text size="sm" c="dimmed">
          {t(
            "Die Einstellungen gelten für dich in diesem Browser und wirken sofort.",
          )}
        </Text>

        <Stack gap={6}>
          <Text fw={600} id="dg-sprache">
            {t("Sprache")}
          </Text>
          <SegmentedControl
            aria-labelledby="dg-sprache"
            value={i18n.language}
            onChange={(l) =>
              spracheWechseln(l as Sprache).catch(() =>
                notifications.show({
                  color: "red",
                  message: t(
                    "Die Sprache konnte nicht geladen werden. Bitte die Seite neu laden.",
                  ),
                }),
              )
            }
            data={SPRACHEN.map((s) => ({ value: s.code, label: s.label }))}
          />
        </Stack>

        <Stack gap={6}>
          <Text fw={600} id="dg-modus">
            {t("Farbmodus")}
          </Text>
          <SegmentedControl
            aria-labelledby="dg-modus"
            value={colorScheme}
            onChange={(v) => setColorScheme(v as "light" | "dark" | "auto")}
            data={[
              { value: "light", label: t("Hell") },
              { value: "dark", label: t("Dunkel") },
              { value: "auto", label: t("Wie System") },
            ]}
          />
        </Stack>

        <Stack gap={6}>
          <Text fw={600} id="dg-groesse">
            {t("Schriftgröße")}
          </Text>
          <SegmentedControl
            aria-labelledby="dg-groesse"
            value={String(d.groesse)}
            onChange={(v) => setzeDarstellung({ groesse: Number(v) })}
            data={GROESSEN.map((g) => ({ value: String(g), label: `${g} %` }))}
          />
        </Stack>

        <Radio.Group
          label={t("Schriftart")}
          value={d.schrift}
          onChange={(v) => setzeDarstellung({ schrift: v as typeof d.schrift })}
        >
          <Stack gap="xs" mt={6}>
            {SCHRIFTEN.map((s) => (
              <Radio
                key={s.value}
                value={s.value}
                label={
                  <span data-schrift-vorschau={s.value}>{t(s.label)}</span>
                }
                description={t(s.hinweis)}
              />
            ))}
          </Stack>
        </Radio.Group>

        <Stack gap="sm">
          <Switch
            checked={d.kontrast}
            onChange={(e) =>
              setzeDarstellung({ kontrast: e.currentTarget.checked })
            }
            label={t("Kontrast erhöhen")}
            description={t(
              "Kräftigere Texte und Rahmen, unterstrichene Links, deutlicher Fokusrahmen",
            )}
          />
          <Switch
            checked={d.abstand}
            onChange={(e) =>
              setzeDarstellung({ abstand: e.currentTarget.checked })
            }
            label={t("Mehr Zeilen- und Zeichenabstand")}
            description={t("Erleichtert das Lesen längerer Texte")}
          />
          <Switch
            checked={d.links}
            onChange={(e) =>
              setzeDarstellung({ links: e.currentTarget.checked })
            }
            label={t("Links immer unterstreichen")}
          />
          <Switch
            checked={d.bewegung}
            onChange={(e) =>
              setzeDarstellung({ bewegung: e.currentTarget.checked })
            }
            label={t("Bewegungen reduzieren")}
            description={t("Keine Animationen und Übergänge")}
          />
        </Stack>

        <Group justify="space-between">
          <Button
            variant="subtle"
            color="gray"
            onClick={() => setzeDarstellung(STANDARD)}
          >
            {t("Auf Standard zurücksetzen")}
          </Button>
          <Button onClick={onClose}>{t("Fertig")}</Button>
        </Group>
      </Stack>
    </Modal>
  );
}
