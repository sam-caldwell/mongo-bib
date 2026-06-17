// Mirrors the API contract (POST /api/v1/query, /api/v1/mutate). Everything is
// in the JSON body — no query strings (README §API).

/** Collections addressable via the API. `entry_authors`/`entry_editors` are
 *  the person<->entry junction tables. */
export type Resource =
  | "entries"
  | "people"
  | "journals"
  | "publishers"
  | "institutions"
  | "series"
  | "addresses"
  | "entry_authors"
  | "entry_editors";

/** Read operations carried in a {@link QueryRequest}. */
export type QueryOperation = "list" | "get" | "count" | "search";
/** Write operations carried in a {@link MutateRequest}. */
export type MutateOperation = "create" | "update" | "delete";

/** Body of POST /api/v1/query. `id` is for `get`; `search` is the free-text
 *  term required by `search`; paging/sort for `list`/`search`. */
export interface QueryRequest {
  resource: Resource;
  operation: QueryOperation;
  id?: string;
  /** Free-text term; required when operation is `search`. */
  search?: string;
  filter?: Record<string, unknown>;
  sort?: Record<string, 1 | -1>;
  page?: number;
  page_size?: number;
}

/** Body of POST /api/v1/query responses. `get` returns a single-element `data`. */
export interface QueryResponse<T = Record<string, unknown>> {
  data: T[];
  total?: number;
  page?: number;
  page_size?: number;
}

/** Body of POST /api/v1/mutate. `id` required for update/delete, omitted for create. */
export interface MutateRequest {
  resource: Resource;
  operation: MutateOperation;
  id?: string;
  data?: Record<string, unknown>;
}

/** Body of POST /api/v1/mutate responses. `id` is the affected document's id. */
export interface MutateResponse<T = Record<string, unknown>> {
  id: string;
  data?: T;
}

/** The 13 BibTeX entry types the schema accepts; drives the dynamic form. */
export const ENTRY_TYPES = [
  "article",
  "book",
  "booklet",
  "inbook",
  "incollection",
  "inproceedings",
  "manual",
  "mastersthesis",
  "misc",
  "phdthesis",
  "proceedings",
  "techreport",
  "unpublished",
] as const;

/** Union of the {@link ENTRY_TYPES} literals. */
export type EntryType = (typeof ENTRY_TYPES)[number];

/** A bibliography record. FK fields end in `_id`; the index signature allows
 *  the form to read/write arbitrary BibTeX scalars without per-field props. */
export interface Entry {
  _id: string;
  citekey: string;
  entry_type: EntryType;
  title?: string;
  booktitle?: string;
  year?: number;
  month?: string;
  chapter?: string;
  pages?: string;
  volume?: string;
  number?: string;
  edition?: string;
  type?: string;
  note?: string;
  annote?: string;
  howpublished?: string;
  key?: string;
  crossref_id?: string;
  journal_id?: string;
  publisher_id?: string;
  series_id?: string;
  school_id?: string;
  institution_id?: string;
  organization_id?: string;
  address_id?: string;
  doi?: string;
  isbn?: string;
  url?: string;
  keywords?: string[];
  [key: string]: unknown;
}

/** An author/editor. `normalized_key` is the de-dup key. */
export interface Person {
  _id: string;
  family_name: string;
  given_names?: string;
  suffix?: string;
  normalized_key: string;
}

/** A junction row linking a person to an entry; `position` orders the byline. */
export interface EntryRole {
  _id: string;
  entry_id: string;
  person_id: string;
  position: number;
}

/** A name-only lookup record (journal/publisher/institution/series). `kind`
 *  sub-classifies the shared `institutions` collection. */
export interface NamedRecord {
  _id: string;
  name: string;
  kind?: string;
}

/** An address lookup record (the only lookup keyed on `text`, not `name`). */
export interface AddressRecord {
  _id: string;
  text: string;
}
