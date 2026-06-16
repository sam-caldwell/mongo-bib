// PDV: schema-level checks against the live local Mongo container. Verifies the
// mongo-init bootstrap (setup.js) actually landed: all expected collections
// exist, each carries a non-empty $jsonSchema validator, and the critical
// uniq_citekey unique index is present. Connects directly via the driver (no
// API) so a broken schema is caught even if the API is down.
import { test, expect } from "@playwright/test";
import { MongoClient } from "mongodb";

// MONGODB_URI points at the local Mongo container (set by docker-compose for
// the pdv-test service). Falls back to the in-compose address for direct runs.
const URI = process.env.MONGODB_URI ?? "mongodb://mongo:27017/?replicaSet=rs0";
const DB_NAME = process.env.DB_NAME ?? "bibliography";

const EXPECTED_COLLECTIONS = [
  "entries",
  "people",
  "journals",
  "publishers",
  "institutions",
  "series",
  "addresses",
  "entry_authors",
  "entry_editors",
] as const;

let client: MongoClient;

test.beforeAll(async () => {
  // Allow time for the replica set to finish initiating on a cold start.
  client = new MongoClient(URI, { serverSelectionTimeoutMS: 10_000 });
  await client.connect();
});

test.afterAll(async () => {
  if (client) await client.close();
});

test("all expected collections exist", async () => {
  const db = client.db(DB_NAME);
  const infos = await db.listCollections().toArray();
  const names = new Set(infos.map((i) => i.name));
  for (const c of EXPECTED_COLLECTIONS) {
    expect(names.has(c), `missing collection: ${c}`).toBe(true);
  }
});

test("every collection has a non-empty $jsonSchema validator", async () => {
  const db = client.db(DB_NAME);
  for (const c of EXPECTED_COLLECTIONS) {
    const infos = await db.listCollections({ name: c }).toArray();
    expect(infos.length, `collInfo missing for ${c}`).toBe(1);
    const validator = infos[0].options?.validator;
    expect(validator, `${c} has no validator`).toBeTruthy();
    expect(
      validator?.$jsonSchema,
      `${c} validator has no $jsonSchema`,
    ).toBeTruthy();
    expect(
      Object.keys(validator?.$jsonSchema ?? {}).length,
      `${c} $jsonSchema is empty`,
    ).toBeGreaterThan(0);
  }
});

test("entries.uniq_citekey index exists", async () => {
  const db = client.db(DB_NAME);
  const indexes = await db.collection("entries").indexes();
  const found = indexes.find((i) => i.name === "uniq_citekey");
  expect(found, "uniq_citekey index missing on entries").toBeTruthy();
  expect(found?.unique).toBe(true);
});
