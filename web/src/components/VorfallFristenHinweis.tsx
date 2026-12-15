import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Alert, Anchor, Text } from "@mantine/core";
import { useApi, useMe } from "../lib/context";
import { MELDUNG_ARTEN, zeit } from "../lib/vorfall";

/** Banner while reporting periods are open (ISB, administration, auditors). */
export function VorfallFristenHinweis() {
  const { t } = useTranslation();
  const api = useApi();
  const { data: me } = useMe();
  const sichtbar =
    !!me?.tenantId &&
    !!me.roles?.some((r) => ["grc-admin", "isb", "auditor"].includes(r));
  const q = useQuery({
    queryKey: ["vorfall-fristen"],
    queryFn: api.vorfallFristen,
    enabled: sichtbar,
    refetchInterval: 5 * 60_000,
  });
  const dringend = (q.data ?? []).filter(
    (f) =>
      f.status === "ueberfaellig" ||
      new Date(f.faellig).getTime() - Date.now() < 72 * 3_600_000,
  );
  if (!sichtbar || dringend.length === 0) return null;
  const naechste = [...dringend].sort((a, b) =>
    a.faellig.localeCompare(b.faellig),
  )[0];
  return (
    <Alert
      color={
        dringend.some((f) => f.status === "ueberfaellig") ? "red" : "orange"
      }
      mb="md"
      title={t("Meldefristen laufen")}
    >
      <Text size="sm">
        {t("{{art}} zu „{{titel}}“ bis {{zeit}}", {
          art: t(MELDUNG_ARTEN[naechste.art]),
          titel: naechste.titel,
          zeit: zeit(naechste.faellig),
        })}
        {dringend.length > 1 &&
          ` ${t("und {{n}} weitere", { n: dringend.length - 1 })}`}{" "}
        <Anchor
          component={Link}
          to={`/vorfaelle/${naechste.vorfallId}` as never}
          size="sm"
        >
          {t("Zum Vorfall")}
        </Anchor>
      </Text>
    </Alert>
  );
}
