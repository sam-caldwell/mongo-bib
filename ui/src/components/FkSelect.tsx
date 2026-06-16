import { useEffect, useMemo, useState } from "@asymmetric-effort/specifyjs";
import { Select, TextField, Button } from "@asymmetric-effort/specifyjs/components";
import type { SelectOption } from "@asymmetric-effort/specifyjs/components";
import { query, mutate } from "../api/client";
import type { FkSpec } from "../api/entryFields";
import type { AddressRecord, NamedRecord } from "../api/types";

interface FkSelectProps {
  /** Which FK field this control edits and where its options come from. */
  spec: FkSpec;
  /** Currently selected target `_id` (empty string when unset). */
  value: string;
  /** Whether the field is required for the current entry type. */
  required: boolean;
  /** Reports the chosen (or newly created) target `_id`. */
  onChange: (value: string) => void;
}

/**
 * A FK <Select> populated by a list query of the target resource. Supports an
 * inline "create new" so the user isn't blocked when the lookup table is empty.
 */
export function FkSelect({ spec, value, required, onChange }: FkSelectProps) {
  const [records, setRecords] = useState<(NamedRecord | AddressRecord)[]>([]);
  const [adding, setAdding] = useState(false);
  const [newName, setNewName] = useState("");
  const [error, setError] = useState<string | null>(null);

  async function load() {
    try {
      const res = await query<NamedRecord | AddressRecord>({
        resource: spec.resource,
        operation: "list",
        page: 1,
        page_size: 200,
      });
      let rows = res.data;
      // Stopgap kind-filter: the shared `institutions` collection is fetched
      // whole and narrowed to the spec's kind client-side, since `list`
      // ignores `filter` server-side today.
      if (spec.kind) {
        rows = rows.filter((r) => (r as NamedRecord).kind === spec.kind);
      }
      setRecords(rows);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }

  useEffect(() => {
    void load();
  }, [spec.resource]);

  const options: SelectOption[] = useMemo(() => {
    const opts: SelectOption[] = records.map((r) => ({
      value: r._id,
      label: spec.resource === "addresses"
        ? (r as AddressRecord).text
        : (r as NamedRecord).name,
    }));
    return opts;
  }, [records, spec.resource]);

  // Create a lookup record from the typed name, reload options, and auto-select
  // it. Addresses key on `text`; all other lookups on `name` (+ `kind` if set).
  async function createInline() {
    if (!newName.trim()) return;
    try {
      const data: Record<string, unknown> =
        spec.resource === "addresses"
          ? { text: newName.trim() }
          : { name: newName.trim() };
      if (spec.kind) data.kind = spec.kind;
      const res = await mutate({ resource: spec.resource, operation: "create", data });
      setNewName("");
      setAdding(false);
      await load();
      onChange(res.id);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }

  return (
    <div>
      <Select
        label={spec.label + (required ? " *" : "")}
        options={options}
        value={value}
        clearable={!required}
        placeholder={`Select ${spec.label.toLowerCase()}…`}
        onChange={(v) => onChange(Array.isArray(v) ? (v[0] ?? "") : v)}
      />
      {adding ? (
        <div>
          <TextField
            value={newName}
            placeholder={`New ${spec.label.toLowerCase()} name`}
            onInput={setNewName}
            onEnter={() => void createInline()}
          />
          <Button size="sm" onClick={() => void createInline()}>Save</Button>
          <Button size="sm" variant="ghost" onClick={() => setAdding(false)}>Cancel</Button>
        </div>
      ) : (
        <Button size="sm" variant="ghost" onClick={() => setAdding(true)}>
          + Add {spec.label.toLowerCase()}
        </Button>
      )}
      {error ? <div style={{ color: "crimson" }}>{error}</div> : null}
    </div>
  );
}
