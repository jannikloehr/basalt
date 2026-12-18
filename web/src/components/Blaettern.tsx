import { useEffect, useState } from "react";
import { Group, Pagination, Select, Text } from "@mantine/core";
import { useTranslation } from "react-i18next";

const GROESSEN = ["25", "50", "100", "250"];
const SPEICHER = "grisma.seitengroesse";

/** Splits long lists into pages instead of one endless page. `reset`
 * returns to page 1 when filters change. */
export function useSeiten<T>(alle: T[], reset: unknown[] = []) {
  const [seite, setSeite] = useState(1);
  const [groesse, setGroesse] = useState(
    () => Number(localStorage.getItem(SPEICHER)) || 50,
  );
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => setSeite(1), reset);
  const seiten = Math.max(1, Math.ceil(alle.length / groesse));
  const aktuell = Math.min(seite, seiten);
  return {
    eintraege: alle.slice((aktuell - 1) * groesse, aktuell * groesse),
    leiste: {
      seite: aktuell,
      seiten,
      gesamt: alle.length,
      groesse,
      setSeite,
      setGroesse: (g: number) => {
        localStorage.setItem(SPEICHER, String(g));
        setGroesse(g);
        setSeite(1);
      },
    },
  };
}

export function Blaettern({
  seite,
  seiten,
  gesamt,
  groesse,
  setSeite,
  setGroesse,
}: ReturnType<typeof useSeiten>["leiste"]) {
  const { t } = useTranslation();
  if (gesamt <= 25) return null;
  const von = (seite - 1) * groesse + 1;
  const bis = Math.min(seite * groesse, gesamt);
  return (
    <Group justify="space-between" p="sm" gap="sm" wrap="wrap">
      <Text size="sm" c="dimmed">
        {t("{{von}}–{{bis}} von {{gesamt}}", { von, bis, gesamt })}
      </Text>
      <Group gap="sm">
        <Select
          size="xs"
          w={90}
          data={GROESSEN}
          value={String(groesse)}
          onChange={(v) => v && setGroesse(Number(v))}
          aria-label={t("Einträge je Seite")}
          allowDeselect={false}
        />
        {seiten > 1 && (
          <Pagination
            size="sm"
            total={seiten}
            value={seite}
            onChange={setSeite}
            getControlProps={(c) => ({
              "aria-label":
                c === "previous"
                  ? t("Vorherige Seite")
                  : c === "next"
                    ? t("Nächste Seite")
                    : undefined,
            })}
          />
        )}
      </Group>
    </Group>
  );
}
