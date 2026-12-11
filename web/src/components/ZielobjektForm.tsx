import { useState } from "react";
import { Alert, Button, Group, NumberInput, Select, SimpleGrid, Stack, TextInput, Textarea } from "@mantine/core";
import type { ZielobjektInput } from "../api";
import { KATEGORIEN, useRegistry } from "../lib/registry";

interface Props {
  initial?: ZielobjektInput & { typ?: string };
  fixedTyp?: boolean;
  submitLabel: string;
  pending: boolean;
  error?: string;
  readOnly?: boolean;
  onSubmit: (v: ZielobjektInput) => void;
}

export function ZielobjektForm({ initial, fixedTyp, submitLabel, pending, error, readOnly, onSubmit }: Props) {
  const reg = useRegistry();
  const [v, setV] = useState<ZielobjektInput>(
    initial ?? { typ: "", kuerzel: "", name: "", beschreibung: "", anzahl: 1, verantwortlich: "" },
  );
  const typ = v.typ ? reg.typ(v.typ) : undefined;
  const typData = KATEGORIEN.map((k) => ({
    group: k.label,
    items: reg.objekttypen.filter((t) => t.kategorie === k.key).map((t) => ({ value: t.key, label: t.label })),
  })).filter((g) => g.items.length > 0);

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit(v);
      }}
    >
      <Stack>
        {error && <Alert color="red">{error}</Alert>}
        <Select
          label="Typ"
          required
          searchable
          data={typData}
          value={v.typ ?? null}
          onChange={(t) => setV({ ...v, typ: t ?? "" })}
          readOnly={readOnly || fixedTyp}
          disabled={fixedTyp}
          data-autofocus={!fixedTyp || undefined}
        />
        <SimpleGrid cols={{ base: 1, sm: 3 }}>
          <TextInput
            label="Kürzel"
            placeholder={typ ? `${typ.prefix}-… (automatisch)` : "automatisch"}
            maxLength={30}
            readOnly={readOnly}
            value={v.kuerzel}
            onChange={(e) => setV({ ...v, kuerzel: e.currentTarget.value })}
          />
          <TextInput
            label="Name"
            required
            maxLength={200}
            readOnly={readOnly}
            value={v.name}
            onChange={(e) => setV({ ...v, name: e.currentTarget.value })}
            style={{ gridColumn: "span 2" }}
            data-autofocus={fixedTyp || undefined}
          />
        </SimpleGrid>
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <NumberInput
            label="Anzahl"
            description="> 1 bei Gruppen gleichartiger Objekte"
            min={1}
            max={1_000_000}
            readOnly={readOnly}
            value={v.anzahl}
            onChange={(n) => setV({ ...v, anzahl: typeof n === "number" ? n : 1 })}
          />
          <TextInput
            label="Verantwortlich"
            description="Person oder Rolle"
            maxLength={200}
            readOnly={readOnly}
            value={v.verantwortlich}
            onChange={(e) => setV({ ...v, verantwortlich: e.currentTarget.value })}
          />
        </SimpleGrid>
        {v.typ === "netz" && (
          <Select
            label="Zone"
            description="Einordnung im bereinigten Netzplan"
            readOnly={readOnly}
            allowDeselect={false}
            value={((v.attribute as Record<string, unknown> | undefined)?.zone as string) ?? "intern"}
            data={[
              { value: "extern", label: "extern / Internet" },
              { value: "dmz", label: "DMZ" },
              { value: "management", label: "Management" },
              { value: "server", label: "Server" },
              { value: "intern", label: "intern" },
              { value: "client", label: "Clients" },
              { value: "ot", label: "OT / ICS" },
            ]}
            onChange={(z) => setV({ ...v, attribute: { ...((v.attribute as Record<string, unknown>) ?? {}), zone: z ?? "intern" } })}
          />
        )}
        <Textarea
          label="Beschreibung"
          autosize
          minRows={3}
          maxLength={10000}
          readOnly={readOnly}
          value={v.beschreibung}
          onChange={(e) => setV({ ...v, beschreibung: e.currentTarget.value })}
        />
        {!readOnly && (
          <Group justify="flex-end">
            <Button type="submit" loading={pending} disabled={!v.typ || !v.name.trim()}>
              {submitLabel}
            </Button>
          </Group>
        )}
      </Stack>
    </form>
  );
}
