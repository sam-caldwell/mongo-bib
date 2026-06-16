// Field metadata that drives the entry-type-aware form: which fields each type
// requires, which scalars are always optional, and how FK fields map to their
// lookup resources. Single source of truth shared by EntryForm and FkSelect.
import type { EntryType, Resource } from "./types";

/** Per-entry-type required fields. Mirrors the DB validator `oneOf` in
 *  db/schema/setup.js exactly (the API enforces these too). */
export const REQUIRED_FIELDS: Record<EntryType, string[]> = {
  article: ["title", "year", "journal_id"],
  book: ["title", "year", "publisher_id"],
  booklet: ["title"],
  inbook: ["title", "year", "publisher_id"],
  incollection: ["title", "year", "booktitle", "publisher_id"],
  inproceedings: ["title", "year", "booktitle"],
  manual: ["title"],
  mastersthesis: ["title", "year", "school_id"],
  misc: [],
  phdthesis: ["title", "year", "school_id"],
  proceedings: ["title", "year"],
  techreport: ["title", "year", "institution_id"],
  unpublished: ["title", "note"],
};

/** Optional scalar fields rendered for every entry type (BibTeX extras). */
export const OPTIONAL_SCALARS = [
  "month",
  "chapter",
  "pages",
  "volume",
  "number",
  "edition",
  "type",
  "annote",
  "howpublished",
  "key",
  "booktitle",
  "doi",
  "isbn",
  "url",
] as const;

/** Describes one FK form field: which `_id` it sets, the lookup `resource` its
 *  options come from, an optional `kind` discriminator (for the shared
 *  `institutions` collection), and the display `label`. */
export interface FkSpec {
  field: string;
  resource: Resource;
  kind?: string;
  label: string;
}

/** All FK fields a form may render. school/institution/organization all point
 *  at `institutions`, disambiguated by `kind` (filtered client-side). */
export const FK_FIELDS: FkSpec[] = [
  { field: "journal_id", resource: "journals", label: "Journal" },
  { field: "publisher_id", resource: "publishers", label: "Publisher" },
  { field: "series_id", resource: "series", label: "Series" },
  { field: "school_id", resource: "institutions", kind: "school", label: "School" },
  { field: "institution_id", resource: "institutions", kind: "institution", label: "Institution" },
  { field: "organization_id", resource: "institutions", kind: "organization", label: "Organization" },
  { field: "address_id", resource: "addresses", label: "Address" },
];

/** Human label for a field: the FK's configured label, else the raw field name
 *  title-cased with underscores spaced out. */
export function fieldLabel(field: string): string {
  const found = FK_FIELDS.find((f) => f.field === field);
  if (found) return found.label;
  return field.charAt(0).toUpperCase() + field.slice(1).replace(/_/g, " ");
}
