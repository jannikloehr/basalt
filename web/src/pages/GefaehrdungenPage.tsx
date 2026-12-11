import { useState } from "react";
import { Accordion, Alert, Badge, Group, Loader, SegmentedControl, Stack, Text, TextInput, Title } from "@mantine/core";
import { IconSearch } from "@tabler/icons-react";
import { useQuery } from "@tanstack/react-query";
import { useApi } from "../lib/context";

/** Reference list of threats: elementary threats (G 0.x) and own threats. */
export function GefaehrdungenPage() {
  const api = useApi();
  const [art, setArt] = useState("alle");
  const [suche, setSuche] = useState("");
  const q = useQuery({ queryKey: ["gefaehrdungen"], queryFn: api.gefaehrdungen, staleTime: 60_000 });
  if (q.isLoading) return <Loader />;
  if (q.error) return <Alert color="red">{q.error.message}</Alert>;
  const s = suche.trim().toLowerCase();
  const liste = (q.data ?? [])
    .filter((g) => art === "alle" || (art === "elementar") === g.elementar)
    .filter((g) => !s || `${g.kennung} ${g.titel}`.toLowerCase().includes(s));
  return (
    <Stack maw={1100}>
      <div>
        <Title order={2}>Gefährdungen</Title>
        <Text size="sm" c="dimmed">
          Bezugsliste für Kreuzreferenzen und Risikoanalyse (BSI-Standard 200-3) – kein Anforderungskatalog. Die 47
          elementaren Gefährdungen stammen aus dem IT-Grundschutz-Kompendium; eigene Gefährdungen entstehen aus importierten
          Bausteinen (Spalte „Gefährdungen“) und aus Risikoanalysen.
        </Text>
      </div>
      <Group>
        <SegmentedControl
          value={art}
          onChange={setArt}
          data={[
            { value: "alle", label: "Alle" },
            { value: "elementar", label: "Elementar (G 0)" },
            { value: "eigen", label: "Eigene" },
          ]}
        />
        <TextInput placeholder="Suchen …" leftSection={<IconSearch size={14} />} value={suche} onChange={(e) => setSuche(e.currentTarget.value)} />
      </Group>
      <Accordion variant="separated" chevronPosition="left">
        {liste.map((g) => (
          <Accordion.Item key={g.kennung} value={g.kennung}>
            <Accordion.Control disabled={!g.text}>
              <Group justify="space-between" wrap="nowrap">
                <Group gap="sm" wrap="nowrap">
                  <Badge variant="light" color={g.elementar ? "orange" : "grape"} w={g.elementar ? 70 : undefined}>
                    {g.elementar ? g.kennung : "eigen"}
                  </Badge>
                  <Text fw={500}>{g.elementar ? g.titel : `${g.kennung}${g.titel !== g.kennung ? ` – ${g.titel}` : ""}`}</Text>
                </Group>
                <Group gap="xs" wrap="nowrap">
                  <Badge variant="outline" color="gray">
                    {g.anforderungen} Anforderungen
                  </Badge>
                  {g.risiken > 0 && <Badge variant="outline">{g.risiken} Risiken</Badge>}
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
        ))}
      </Accordion>
    </Stack>
  );
}
