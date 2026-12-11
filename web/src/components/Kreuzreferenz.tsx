import { useTranslation } from "react-i18next";
import { useMemo } from "react";
import {
  Badge,
  Button,
  Group,
  ScrollArea,
  Table,
  Text,
  Tooltip,
} from "@mantine/core";
import { IconDownload } from "@tabler/icons-react";
import type { CheckAnforderung, RisikoObjekt, UmsetzungsStatus } from "../api";
import { statusInfo } from "../lib/check";

/** Neutralises spreadsheet formulas in exported cells (CSV injection). */
const zelle = (s: string) => {
  const v = /^[=+\-@\t\r]/.test(s) ? `'${s}` : s;
  return /[;"\n]/.test(v) ? `"${v.replace(/"/g, '""')}"` : v;
};

/**
 * Kreuzreferenztabelle of a target object: modelled requirements × threats,
 * coloured by implementation status. Threats without an implemented
 * requirement are highlighted – they need attention in the risk analysis.
 */
export function Kreuzreferenz({
  o,
  anforderungen,
  titel,
  dateiname,
}: {
  o: RisikoObjekt;
  anforderungen: Record<string, CheckAnforderung>;
  titel: Record<string, string>;
  dateiname: string;
}) {
  const { t } = useTranslation();
  const { zeilen, spalten, x, abgedeckt } = useMemo(() => {
    const spalten = o.gefaehrdungen
      .filter((g) => g.massnahmen.length > 0)
      .map((g) => g.kennung);
    const x = new Map<string, UmsetzungsStatus>();
    const status = new Map<string, UmsetzungsStatus>();
    const abgedeckt = new Map<string, boolean>();
    for (const g of o.gefaehrdungen) {
      for (const m of g.massnahmen) {
        x.set(`${m.anforderungId}|${g.kennung}`, m.status);
        status.set(m.anforderungId, m.status);
        if (m.status === "ja" || m.status === "entbehrlich")
          abgedeckt.set(g.kennung, true);
      }
    }
    const zeilen = [...status.keys()].sort((a, b) =>
      (anforderungen[a]?.kennung ?? "").localeCompare(
        anforderungen[b]?.kennung ?? "",
        "de",
        { numeric: true },
      ),
    );
    return { zeilen, spalten, x, abgedeckt };
  }, [o, anforderungen]);

  const exportCSV = () => {
    const kopf = ["Anforderung", "Titel", ...spalten].map(zelle).join(";");
    const body = zeilen.map((a) =>
      [
        anforderungen[a]?.kennung ?? "",
        anforderungen[a]?.titel ?? "",
        ...spalten.map((g) => (x.has(`${a}|${g}`) ? "X" : "")),
      ]
        .map(zelle)
        .join(";"),
    );
    const blob = new Blob(["﻿" + [kopf, ...body].join("\r\n")], {
      type: "text/csv;charset=utf-8",
    });
    const url = URL.createObjectURL(blob);
    const el = document.createElement("a");
    el.href = url;
    el.download = `Kreuzreferenz_${dateiname.replace(/[^\p{L}\p{N}_-]+/gu, "_")}.csv`;
    el.click();
    setTimeout(() => URL.revokeObjectURL(url), 10_000);
  };

  if (spalten.length === 0) {
    return (
      <Text p="md" size="sm" c="dimmed">
        {t(
          "Für die modellierten Anforderungen dieses Zielobjekts liegen keine Gefährdungsbezüge vor.",
        )}
      </Text>
    );
  }
  const offen = spalten.filter((g) => !abgedeckt.get(g));
  return (
    <>
      <Group justify="space-between" p="sm">
        <Text size="sm">
          {zeilen.length} {t("Anforderungen ×")} {spalten.length}{" "}
          {t("Gefährdungen ·")}{" "}
          <Text span c={offen.length ? "red" : "green"} fw={600}>
            {offen.length} {t("Gefährdungen ohne umgesetzte Anforderung")}
          </Text>
        </Text>
        <Button
          size="xs"
          variant="light"
          leftSection={<IconDownload size={14} />}
          onClick={exportCSV}
        >
          CSV
        </Button>
      </Group>
      <ScrollArea type="auto" offsetScrollbars>
        <Table
          withColumnBorders
          fz="xs"
          stickyHeader
          verticalSpacing={2}
          horizontalSpacing={4}
        >
          <Table.Thead>
            <Table.Tr>
              <Table.Th miw={110}>{t("Anforderung")}</Table.Th>
              {spalten.map((g) => (
                <Table.Th
                  key={g}
                  p={2}
                  style={{ textAlign: "center", verticalAlign: "bottom" }}
                >
                  <Tooltip
                    label={`${g} ${titel[g] ?? ""}${abgedeckt.get(g) ? "" : " – keine umgesetzte Anforderung"}`}
                  >
                    <div
                      style={{
                        writingMode: "vertical-rl",
                        transform: "rotate(180deg)",
                        whiteSpace: "nowrap",
                        margin: "auto",
                      }}
                    >
                      <Text
                        size="xs"
                        c={abgedeckt.get(g) ? undefined : "red"}
                        fw={abgedeckt.get(g) ? 400 : 700}
                      >
                        {g}
                      </Text>
                    </div>
                  </Tooltip>
                </Table.Th>
              ))}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {zeilen.map((a) => (
              <Table.Tr key={a}>
                <Table.Td>
                  <Tooltip label={anforderungen[a]?.titel} openDelay={300}>
                    <Text size="xs" ff="monospace">
                      {anforderungen[a]?.kennung}
                    </Text>
                  </Tooltip>
                </Table.Td>
                {spalten.map((g) => {
                  const s = x.get(`${a}|${g}`);
                  return (
                    <Table.Td
                      key={g}
                      p={0}
                      style={{ textAlign: "center", width: 22 }}
                    >
                      {s && (
                        <Tooltip
                          label={`${anforderungen[a]?.kennung} → ${g}: ${statusInfo(s).label}`}
                        >
                          <Badge
                            size="xs"
                            radius="sm"
                            color={statusInfo(s).color}
                            variant={s === "ja" ? "filled" : "light"}
                            px={4}
                          >
                            X
                          </Badge>
                        </Tooltip>
                      )}
                    </Table.Td>
                  );
                })}
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </ScrollArea>
    </>
  );
}
