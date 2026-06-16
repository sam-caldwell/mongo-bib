// Bootstraps the mongo-bib bibliography schema into a single-node replica set
// (rs0). Executed by the mongo-init container against the local Mongo container.
//
// Data model: BibTeX entries are normalized. The `entries` collection holds
// scalar fields; relational fields (people, journal/publisher/series/address/
// institution, crossref) are split into lookup tables + junctions and joined by
// ObjectId foreign key. This gives each distinct journal/person/etc. one canonical
// row (deduped via unique indexes) instead of repeating strings across entries.
//
// Validators use Mongo $jsonSchema with additionalProperties:false + strict/error,
// so the schema is the contract: unknown fields and bad types are rejected at write.
//
// Run via: mongosh "$MONGODB_URI" --eval "var DB_NAME='bibliography';" --file db/schema/setup.js
// Idempotent: collMod is used when collections already exist, so re-running just
// re-applies validators/indexes without dropping data.

// DB_NAME is injected by the caller via mongosh --eval (see run command above);
// it falls back to "bibliography" for ad-hoc/manual runs without that flag.
const dbName = (typeof DB_NAME !== "undefined") ? DB_NAME : "bibliography";
db = db.getSiblingDB(dbName);

const ENTRY_TYPES = [
  "article", "book", "booklet", "inbook", "incollection",
  "inproceedings", "manual", "mastersthesis", "misc",
  "phdthesis", "proceedings", "techreport", "unpublished",
];

const INSTITUTION_KINDS = ["school", "institution", "organization"];

const str = { bsonType: "string" };
const oid = { bsonType: "objectId" };
const dt  = { bsonType: "date" };
// JSON has no int/float distinction, so the API ends up shipping ints as BSON
// 'long' (int64). Accept either width here rather than per-field casting.
const intType = ["int", "long"];

// ---------- entries -------------------------------------------------------
// All 24 standard BibTeX fields are represented: scalars live here, the
// relational ones (author, editor, journal, publisher, school, institution,
// organization, series, address, crossref) are foreign keys.
const entriesValidator = {
  $jsonSchema: {
    bsonType: "object",
    required: ["citekey", "entry_type", "created_at"],
    additionalProperties: false,
    properties: {
      _id:             oid,
      citekey:         { bsonType: "string", minLength: 1 },
      entry_type:      { enum: ENTRY_TYPES },
      title:           str,
      booktitle:       str,
      year:            { bsonType: intType, minimum: -3000, maximum: 9999 },
      month:           str,
      chapter:         str,
      pages:           str,
      volume:          str,
      number:          str,
      edition:         str,
      type:            str,
      note:            str,
      annote:          str,
      howpublished:    str,
      key:             str,
      crossref_id:     oid,
      journal_id:      oid,
      publisher_id:    oid,
      series_id:       oid,
      school_id:       oid,
      institution_id:  oid,
      organization_id: oid,
      address_id:      oid,
      // BibLaTeX-style extensions added for legacy-loader compatibility.
      abstract:        str,
      doi:             str,
      isbn:            str,
      url:             str,
      accessed:        dt,
      keywords:        { bsonType: "array", items: { bsonType: "string" } },
      created_at:      dt,
      updated_at:      dt,
    },
    // Per-entry-type required fields per BibTeX spec. Exactly one branch must
    // match: each branch pins entry_type to one value and lists its required
    // fields, so e.g. an `article` row is invalid without title/year/journal_id.
    // `misc` has no extra requirements (its branch lists none). author/editor
    // presence can't be checked here (it lives in junctions); the API enforces those.
    oneOf: [
      { properties: { entry_type: { enum: ["article"] } },       required: ["title", "year", "journal_id"] },
      { properties: { entry_type: { enum: ["book"] } },          required: ["title", "year", "publisher_id"] },
      { properties: { entry_type: { enum: ["booklet"] } },       required: ["title"] },
      { properties: { entry_type: { enum: ["inbook"] } },        required: ["title", "year", "publisher_id"] },
      { properties: { entry_type: { enum: ["incollection"] } },  required: ["title", "year", "booktitle", "publisher_id"] },
      { properties: { entry_type: { enum: ["inproceedings"] } }, required: ["title", "year", "booktitle"] },
      { properties: { entry_type: { enum: ["manual"] } },        required: ["title"] },
      { properties: { entry_type: { enum: ["mastersthesis"] } }, required: ["title", "year", "school_id"] },
      { properties: { entry_type: { enum: ["misc"] } } },
      { properties: { entry_type: { enum: ["phdthesis"] } },     required: ["title", "year", "school_id"] },
      { properties: { entry_type: { enum: ["proceedings"] } },   required: ["title", "year"] },
      { properties: { entry_type: { enum: ["techreport"] } },    required: ["title", "year", "institution_id"] },
      { properties: { entry_type: { enum: ["unpublished"] } },   required: ["title", "note"] },
    ],
  },
};

// ---------- people --------------------------------------------------------
// Unified authors/editors. Role lives in the junction collection.
const peopleValidator = {
  $jsonSchema: {
    bsonType: "object",
    required: ["family_name", "normalized_key", "created_at"],
    additionalProperties: false,
    properties: {
      _id:            oid,
      family_name:    { bsonType: "string", minLength: 1 },
      given_names:    str,
      suffix:         str,
      normalized_key: { bsonType: "string", minLength: 1 },
      created_at:     dt,
    },
  },
};

// ---------- junctions -----------------------------------------------------
// Many-to-many entry<->person link, reused for both entry_authors and
// entry_editors. `position` preserves author/editor ordering (0-based), which is
// significant for citations and must round-trip exactly.
const entryRoleValidator = {
  $jsonSchema: {
    bsonType: "object",
    required: ["entry_id", "person_id", "position"],
    additionalProperties: false,
    properties: {
      _id:       oid,
      entry_id:  oid,
      person_id: oid,
      position:  { bsonType: intType, minimum: 0 },
    },
  },
};

// ---------- lookup tables -------------------------------------------------
// Shared shape for the simple {name} dedup tables (journals/publishers/series).
// institutions reuses it with an extra required `kind` discriminator.
function namedTableValidator(extraProps = {}, extraRequired = []) {
  return {
    $jsonSchema: {
      bsonType: "object",
      required: ["name", "created_at", ...extraRequired],
      additionalProperties: false,
      properties: {
        _id:        oid,
        name:       { bsonType: "string", minLength: 1 },
        created_at: dt,
        ...extraProps,
      },
    },
  };
}

const journalsValidator   = namedTableValidator();
const publishersValidator = namedTableValidator();
const seriesValidator     = namedTableValidator();

const institutionsValidator = namedTableValidator(
  { kind: { enum: INSTITUTION_KINDS } },
  ["kind"]
);

const addressesValidator = {
  $jsonSchema: {
    bsonType: "object",
    required: ["text", "created_at"],
    additionalProperties: false,
    properties: {
      _id:        oid,
      text:       { bsonType: "string", minLength: 1 },
      created_at: dt,
    },
  },
};

// ---------- apply ---------------------------------------------------------
// Create the collection with its validator, or collMod an existing one. collMod
// keeps the bootstrap idempotent and non-destructive across re-runs.
function upsertCollection(name, validator) {
  const exists = db.getCollectionInfos({ name: name }).length > 0;
  const opts = {
    validator: validator,
    validationLevel: "strict",
    validationAction: "error",
  };
  if (exists) {
    db.runCommand(Object.assign({ collMod: name }, opts));
    print(`collMod  : ${dbName}.${name}`);
  } else {
    db.createCollection(name, opts);
    print(`create   : ${dbName}.${name}`);
  }
}

upsertCollection("entries",        entriesValidator);
upsertCollection("people",         peopleValidator);
upsertCollection("entry_authors",  entryRoleValidator);
upsertCollection("entry_editors",  entryRoleValidator);
upsertCollection("journals",       journalsValidator);
upsertCollection("publishers",     publishersValidator);
upsertCollection("institutions",   institutionsValidator);
upsertCollection("series",         seriesValidator);
upsertCollection("addresses",      addressesValidator);

// ---------- indexes -------------------------------------------------------
// Indexes are created idempotently (re-running with the same spec is a no-op).
// uniq_citekey enforces the one-citekey-per-entry invariant the API relies on as
// the stable public handle; the rest back the API's common filters.
db.entries.createIndex({ citekey: 1 },      { unique: true, name: "uniq_citekey" });
db.entries.createIndex({ entry_type: 1 },   { name: "by_entry_type" });
db.entries.createIndex({ year: 1 },         { name: "by_year" });
db.entries.createIndex({ journal_id: 1 },   { name: "by_journal" });
db.entries.createIndex({ publisher_id: 1 }, { name: "by_publisher" });

// normalized_key is the dedup key for people: one row per canonical person, so
// reused authors collapse to a single _id rather than duplicating.
db.people.createIndex({ normalized_key: 1 }, { unique: true, name: "uniq_normalized_key" });

for (const c of ["entry_authors", "entry_editors"]) {
  // uniq_entry_position: no two contributors at the same slot in one entry.
  // uniq_entry_person:   the same person can't be linked to an entry twice.
  // by_person: reverse lookup ("which entries did this person contribute to").
  db[c].createIndex({ entry_id: 1, position: 1 },  { unique: true, name: "uniq_entry_position" });
  db[c].createIndex({ entry_id: 1, person_id: 1 }, { unique: true, name: "uniq_entry_person" });
  db[c].createIndex({ person_id: 1 },              { name: "by_person" });
}

// Unique constraints that make the lookup tables actually dedup on insert.
db.journals.createIndex({ name: 1 },             { unique: true, name: "uniq_name" });
db.publishers.createIndex({ name: 1 },           { unique: true, name: "uniq_name" });
db.series.createIndex({ name: 1 },               { unique: true, name: "uniq_name" });
// Institutions dedup on (name, kind): same name can legitimately exist as a
// different kind (e.g. school vs organization).
db.institutions.createIndex({ name: 1, kind: 1 },{ unique: true, name: "uniq_name_kind" });
db.addresses.createIndex({ text: 1 },            { unique: true, name: "uniq_text" });

print(`done: ${dbName}`);
