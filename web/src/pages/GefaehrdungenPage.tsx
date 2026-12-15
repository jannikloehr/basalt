import { useTranslation } from "react-i18next";
import { Fragment, useState } from "react";
import { Blaettern, useSeiten } from "../components/Blaettern";
import {
  Accordion,
  Badge,
  Button,
  Group,
  Loader,
  SegmentedControl,
  Stack,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import { IconSearch, IconUpload } from "@tabler/icons-react";
import { useNavigate } from "@tanstack/react-router";
import { canDelete } from "../api";
import { useMe } from "../lib/context";
import { KatalogLoeschen } from "../components/KatalogLoeschen";
import { useQuery } from "@tanstack/react-query";
import { useApi } from "../lib/context";
import { Fehler } from "../components/Fehler";
import i18n from "../i18n";
import { gefTitel } from "../lib/gefaehrdungenEN";

/** Reference list of threats: elementary threats (G 0.x) and own threats. */
const FARBE = { elementar: "orange", ki: "violet", eigen: "grape" } as const;
const ABSCHNITT = {
  elementar: "Elementare Gefährdungen (IT-Grundschutz-Kompendium)",
  ki: "KI-Gefährdungen",
  eigen: "Weitere Gefährdungen",
} as const;

export function GefaehrdungenPage() {
  const { t } = useTranslation();
  const api = useApi();
  const navigate = useNavigate();
  const { data: me } = useMe();
  const [art, setArt] = useState("alle");
  const [suche, setSuche] = useState("");
  const kataloge = useQuery({ queryKey: ["kataloge"], queryFn: api.kataloge });
  const q = useQuery({
    queryKey: ["gefaehrdungen"],
    queryFn: api.gefaehrdungen,
    staleTime: 60_000,
  });
  const s = suche.trim().toLowerCase();
  const liste = (q.data ?? [])
    .filter((g) => art === "alle" || g.art === art)
    .filter(
      (g) =>
        !s ||
        `${g.kennung} ${g.titel} ${gefTitel(g.kennung, g.titel, i18n.language)}`
          .toLowerCase()
          .includes(s),
    );
  const seiten = useSeiten(liste, [art, suche]);
  const anzahlKI = (q.data ?? []).filter((g) => g.art === "ki").length;
  if (q.isLoading) return <Loader />;
  if (q.error) return <Fehler error={q.error} />;
  const listen = (kataloge.data?.kataloge ?? []).filter(
    (k) => k.typ === "gefaehrdungen" && !k.system && k.aktuell,
  );
  const titelVon = new Map(
    (kataloge.data?.kataloge ?? []).map((k) => [k.id, k.titel]),
  );
  return (
    <Stack maw={1100}>
      <div>
        <Title order={1} size="h2">
          {t("Gefährdungen")}
        </Title>
        <Text size="sm" c="dimmed">
          {t(
            "Bezugsliste für Kreuzreferenzen und Risikoanalyse (BSI-Standard 200-3) – kein Anforderungskatalog. Die 47 elementaren Gefährdungen stammen aus dem IT-Grundschutz-Kompendium. Daneben stehen die KI-Gefährdungen (KI-G, z. B. aus A5) und weitere Gefährdungen aus importierten Bausteinen, eigenen Listen und Risikoanalysen.",
          )}
        </Text>
      </div>
      {canDelete(me) && (
        <Group>
          <Button
            variant="light"
            leftSection={<IconUpload size={16} />}
            onClick={() => {
              window.location.hash = "gefaehrdungen";
              navigate({ to: "/import", hash: "gefaehrdungen" });
            }}
          >
            {t("Eigene Gefährdungsliste importieren")}
          </Button>
          <Text size="xs" c="dimmed">
            {t(
              "Excel/CSV mit den Spalten Kennung, Titel, Text – z. B. KI-spezifische Gefährdungen",
            )}
          </Text>
        </Group>
      )}
      {listen.length > 0 && (
        <Stack gap={4}>
          <Text size="sm" fw={600}>
            {t("Eigene Gefährdungslisten")}
          </Text>
          {listen.map((k) => (
            <Group key={k.id} gap="sm">
              <Badge variant="light" color="grape">
                {k.anzahlAnforderungen}
              </Badge>
              <Text size="sm">{k.titel}</Text>
              {k.zuKatalogId ? (
                <Text size="xs" c="dimmed">
                  {t("gehört zum Katalog „")}
                  {titelVon.get(k.zuKatalogId) ?? "?"}
                  {t("“ und wird mit ihm gelöscht")}
                </Text>
              ) : (
                canDelete(me) && <KatalogLoeschen id={k.id} titel={k.titel} />
              )}
            </Group>
          ))}
        </Stack>
      )}
      <Group>
        <SegmentedControl
          value={art}
          onChange={setArt}
          data={[
            { value: "alle", label: t("Alle") },
            { value: "elementar", label: t("Elementar (G 0)") },
            ...(anzahlKI > 0
              ? [{ value: "ki", label: t("KI-Gefährdungen") }]
              : []),
            { value: "eigen", label: t("Eigene") },
          ]}
        />
        <TextInput
          placeholder={t("Suchen …")}
          leftSection={<IconSearch size={14} />}
          value={suche}
          onChange={(e) => setSuche(e.currentTarget.value)}
        />
      </Group>
      <Accordion variant="contained" chevronPosition="left">
        {seiten.eintraege.map((g, i) => (
          <Fragment key={g.kennung}>
            {(i === 0 || seiten.eintraege[i - 1].art !== g.art) && (
              <Text size="sm" fw={600} c="dimmed" px="md" py={6}>
                {t(ABSCHNITT[g.art])}
              </Text>
            )}
            <Accordion.Item value={g.kennung}>
              <Accordion.Control disabled={!g.text}>
                <Group justify="space-between" wrap="nowrap">
                  <Group gap="sm" wrap="nowrap">
                    <Badge
                      variant="light"
                      color={FARBE[g.art]}
                      miw={80}
                      tt="none"
                    >
                      {g.kennung}
                    </Badge>
                    <Text fw={500}>
                      {gefTitel(g.kennung, g.titel, i18n.language)}
                    </Text>
                  </Group>
                  <Group gap="xs" wrap="nowrap">
                    <Badge variant="outline" color="gray">
                      {g.anforderungen} {t("Anforderungen")}
                    </Badge>
                    {g.quelle && !g.elementar && (
                      <Badge
                        variant="outline"
                        color="grape"
                        tt="none"
                        maw={220}
                        title={g.quelle}
                      >
                        {g.quelle}
                      </Badge>
                    )}
                    {g.risiken > 0 && (
                      <Badge variant="outline">
                        {g.risiken} {t("Risiken")}
                      </Badge>
                    )}
                  </Group>
                </Group>
              </Accordion.Control>
              {g.text && (
                <Accordion.Panel>
                  <Text size="sm" style={{ whiteSpace: "pre-line" }}>
                    {g.text}
                  </Text>
                </Accordion.Panel>
              )}
            </Accordion.Item>
          </Fragment>
        ))}
      </Accordion>
      <Blaettern {...seiten.leiste} />
    </Stack>
  );
}
