import { useState } from "react";
import { Alert, Button, Group, Select, Stack, TextInput, Textarea } from "@mantine/core";
import { VORGEHENSWEISEN, type VerbundInput, type Vorgehensweise } from "../api";

interface Props {
  initial?: VerbundInput;
  submitLabel: string;
  pending: boolean;
  error?: string;
  readOnly?: boolean;
  onSubmit: (v: VerbundInput) => void;
}

export function VerbundForm({ initial, submitLabel, pending, error, readOnly, onSubmit }: Props) {
  const [v, setV] = useState<VerbundInput>(
    initial ?? { name: "", beschreibung: "", vorgehensweise: "standard" },
  );

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit(v);
      }}
    >
      <Stack>
        {error && <Alert color="red">{error}</Alert>}
        <TextInput
          label="Name"
          required
          maxLength={200}
          readOnly={readOnly}
          value={v.name}
          onChange={(e) => setV({ ...v, name: e.currentTarget.value })}
          data-autofocus
        />
        <Select
          label="Vorgehensweise"
          description="Nach BSI-Standard 200-2"
          data={VORGEHENSWEISEN}
          readOnly={readOnly}
          allowDeselect={false}
          value={v.vorgehensweise}
          onChange={(val) => val && setV({ ...v, vorgehensweise: val as Vorgehensweise })}
        />
        <Textarea
          label="Beschreibung / Abgrenzung des Geltungsbereichs"
          autosize
          minRows={4}
          readOnly={readOnly}
          value={v.beschreibung}
          onChange={(e) => setV({ ...v, beschreibung: e.currentTarget.value })}
        />
        {!readOnly && (
          <Group justify="flex-end">
            <Button type="submit" loading={pending}>
              {submitLabel}
            </Button>
          </Group>
        )}
      </Stack>
    </form>
  );
}
