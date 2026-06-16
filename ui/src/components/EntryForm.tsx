// The single publication form, shared by create and edit. The selected
// entry_type morphs which fields are required/shown; on submit it assembles a
// trimmed, type-coerced payload (empty fields omitted) for the API.
import { useMemo, useState } from "@asymmetric-effort/specifyjs";
import {
  Select,
  TextField,
  MultilineField,
  Button,
  Alert,
} from "@asymmetric-effort/specifyjs/components";
import type { SelectOption } from "@asymmetric-effort/specifyjs/components";
import { ENTRY_TYPES } from "../api/types";
import type { Entry, EntryType } from "../api/types";
import {
  FK_FIELDS,
  OPTIONAL_SCALARS,
  REQUIRED_FIELDS,
  fieldLabel,
} from "../api/entryFields";
import { FkSelect } from "./FkSelect";

interface EntryFormProps {
  /** Existing entry to pre-fill (edit mode); omit for a blank create form. */
  initial?: Partial<Entry>;
  /** Text for the submit button (e.g. "Create" / "Save changes"). */
  submitLabel: string;
  /** Server-side error to surface above the form, if any. */
  apiError?: string | null;
  /** Called with the assembled, cleaned payload when the form is submitted. */
  onSubmit: (data: Record<string, unknown>) => void | Promise<void>;
}

// Form values are kept as a flat string-keyed bag so fields can be added/read
// generically; values are strings while editing and coerced on assemble().
type FormState = Record<string, unknown>;

const TYPE_OPTIONS: SelectOption[] = ENTRY_TYPES.map((t) => ({ value: t, label: t }));

/**
 * Entry-type-aware dynamic form, reused for both create and edit. The chosen
 * entry_type drives which required FK/scalar fields render. Keywords are edited
 * as a comma-separated string and split on submit.
 */
export function EntryForm({ initial, submitLabel, apiError, onSubmit }: EntryFormProps) {
  // Seed every possible field to "" up front so they are controlled from the
  // first render regardless of which ones the current entry_type will show.
  const [state, setState] = useState<FormState>(() => ({
    citekey: initial?.citekey ?? "",
    entry_type: (initial?.entry_type ?? "misc") as EntryType,
    title: initial?.title ?? "",
    year: initial?.year ?? "",
    note: initial?.note ?? "",
    keywords: Array.isArray(initial?.keywords) ? initial!.keywords!.join(", ") : "",
    ...Object.fromEntries(
      [...OPTIONAL_SCALARS, ...FK_FIELDS.map((f) => f.field)].map((k) => [
        k,
        (initial as Record<string, unknown> | undefined)?.[k] ?? "",
      ]),
    ),
  }));
  const [submitting, setSubmitting] = useState(false);

  const entryType = state.entry_type as EntryType;
  const required = REQUIRED_FIELDS[entryType];

  function set(field: string, value: unknown) {
    setState((prev) => ({ ...prev, [field]: value }));
  }

  // FK fields shown: those required by the type plus any already populated.
  const visibleFks = useMemo(
    () =>
      FK_FIELDS.filter(
        (f) => required.includes(f.field) || String(state[f.field] ?? "") !== "",
      ),
    [entryType, state],
  );

  // Build the API payload: trim strings, coerce year to a number, split
  // keywords, and drop any empty field so Mongo's validator sees only set keys.
  function assemble(): Record<string, unknown> {
    const out: Record<string, unknown> = {
      citekey: String(state.citekey ?? "").trim(),
      entry_type: entryType,
    };
    const title = String(state.title ?? "").trim();
    if (title) out.title = title;
    if (state.year !== "" && state.year != null) out.year = Number(state.year);
    const note = String(state.note ?? "").trim();
    if (note) out.note = note;

    for (const k of OPTIONAL_SCALARS) {
      const v = String(state[k] ?? "").trim();
      if (v) out[k] = v;
    }
    for (const f of FK_FIELDS) {
      const v = String(state[f.field] ?? "").trim();
      if (v) out[f.field] = v;
    }
    const kw = String(state.keywords ?? "")
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    if (kw.length) out.keywords = kw;
    return out;
  }

  async function handleSubmit(e: Event) {
    e.preventDefault();
    setSubmitting(true);
    try {
      await onSubmit(assemble());
    } finally {
      setSubmitting(false);
    }
  }

  const req = (f: string) => required.includes(f);

  return (
    <form onSubmit={handleSubmit}>
      {apiError ? (
        <Alert type="error" title="Save failed">
          <pre style={{ whiteSpace: "pre-wrap", margin: 0 }}>{apiError}</pre>
        </Alert>
      ) : null}

      <Select
        label="Entry type *"
        options={TYPE_OPTIONS}
        value={entryType}
        onChange={(v) => set("entry_type", Array.isArray(v) ? v[0] : v)}
      />
      <TextField
        label="Citekey *"
        required
        value={String(state.citekey ?? "")}
        onInput={(v) => set("citekey", v)}
      />
      <TextField
        label={"Title" + (req("title") ? " *" : "")}
        required={req("title")}
        value={String(state.title ?? "")}
        onInput={(v) => set("title", v)}
      />
      <TextField
        label={"Year" + (req("year") ? " *" : "")}
        type="number"
        required={req("year")}
        value={String(state.year ?? "")}
        onInput={(v) => set("year", v)}
      />
      <MultilineField
        label={"Note" + (req("note") ? " *" : "")}
        required={req("note")}
        value={String(state.note ?? "")}
        onChange={(v) => set("note", v)}
      />

      {visibleFks.map((f) => (
        <FkSelect
          key={f.field}
          spec={f}
          required={req(f.field)}
          value={String(state[f.field] ?? "")}
          onChange={(v) => set(f.field, v)}
        />
      ))}

      <fieldset>
        <legend>Optional fields</legend>
        {OPTIONAL_SCALARS.map((f) => (
          <TextField
            key={f}
            label={fieldLabel(f)}
            value={String(state[f] ?? "")}
            onInput={(v) => set(f, v)}
          />
        ))}
        <TextField
          label="Keywords (comma-separated)"
          value={String(state.keywords ?? "")}
          onInput={(v) => set("keywords", v)}
        />
      </fieldset>

      <Button type="submit" variant="primary" disabled={submitting}>
        {submitting ? "Saving…" : submitLabel}
      </Button>
    </form>
  );
}
