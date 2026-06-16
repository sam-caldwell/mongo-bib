// PDV: HTTP-level checks against the live local API container. Covers the health
// probe, the two-endpoint contract (/query reads, /mutate writes — params in the
// JSON body, never query strings), input validation (bad JSON / unknown resource
// -> 4xx), the not-yet-implemented search stub (-> 5xx), a full entries CRUD
// lifecycle with count assertions, and per-entry-type validation enforcement.
import { test, expect, request as requestFixture } from "@playwright/test";

const API_BASE = process.env.API_BASE ?? "http://api:8080";

test("GET /healthz returns 200 ok", async () => {
  const ctx = await requestFixture.newContext({ baseURL: API_BASE });
  const res = await ctx.get("/healthz");
  expect(res.status()).toBe(200);
  expect((await res.text()).trim()).toBe("ok");
  await ctx.dispose();
});

test("POST /api/v1/query count entries returns 200 with {data,total}", async () => {
  const ctx = await requestFixture.newContext({ baseURL: API_BASE });
  const res = await ctx.post("/api/v1/query", {
    data: { resource: "entries", operation: "count" },
  });
  expect(res.status()).toBe(200);
  const body = await res.json();
  expect(Array.isArray(body.data)).toBe(true);
  expect(typeof body.total).toBe("number");
  await ctx.dispose();
});

test("POST /api/v1/query with invalid JSON returns 400", async () => {
  const ctx = await requestFixture.newContext({ baseURL: API_BASE });
  const res = await ctx.post("/api/v1/query", {
    headers: { "content-type": "application/json" },
    data: "{not valid json",
  });
  expect(res.status()).toBe(400);
  await ctx.dispose();
});

test("POST /api/v1/query with unknown resource returns 400", async () => {
  const ctx = await requestFixture.newContext({ baseURL: API_BASE });
  const res = await ctx.post("/api/v1/query", {
    data: { resource: "nope", operation: "list" },
  });
  expect(res.status()).toBe(400);
  await ctx.dispose();
});

test("POST /api/v1/query search returns 5xx (stub)", async () => {
  const ctx = await requestFixture.newContext({ baseURL: API_BASE });
  const res = await ctx.post("/api/v1/query", {
    data: { resource: "entries", operation: "search" },
  });
  expect(res.status()).toBeGreaterThanOrEqual(500);
  expect(res.status()).toBeLessThan(600);
  await ctx.dispose();
});

test("entries lifecycle: create -> get -> count -> update -> delete -> count", async () => {
  const ctx = await requestFixture.newContext({ baseURL: API_BASE });
  // Timestamped citekey keeps reruns from colliding on the uniq_citekey index.
  const citekey = `pdv-${Date.now()}`;
  // Tracked so the finally block can clean up if an assertion aborts mid-flight.
  let createdId: string | null = null;

  // entry_type `misc` is used throughout: it has no FK-required fields, so the
  // lifecycle exercises CRUD without first seeding journals/publishers/etc.
  try {
    const countBefore = await (await ctx.post("/api/v1/query", {
      data: { resource: "entries", operation: "count" },
    })).json();
    const before: number = countBefore.total;

    const createRes = await ctx.post("/api/v1/mutate", {
      data: {
        resource: "entries",
        operation: "create",
        data: { citekey, entry_type: "misc", title: "PDV smoke" },
      },
    });
    expect(createRes.status(), await createRes.text()).toBe(200);
    const created = await createRes.json();
    expect(typeof created.id).toBe("string");
    createdId = created.id;

    const getRes = await ctx.post("/api/v1/query", {
      data: { resource: "entries", operation: "get", id: createdId },
    });
    expect(getRes.status()).toBe(200);
    const got = await getRes.json();
    expect(got.data?.[0]?.citekey).toBe(citekey);

    const countAfterCreate = await (await ctx.post("/api/v1/query", {
      data: { resource: "entries", operation: "count" },
    })).json();
    expect(countAfterCreate.total).toBe(before + 1);

    const updateRes = await ctx.post("/api/v1/mutate", {
      data: {
        resource: "entries",
        operation: "update",
        id: createdId,
        data: { title: "PDV smoke (updated)" },
      },
    });
    expect(updateRes.status(), await updateRes.text()).toBe(200);

    const deleteRes = await ctx.post("/api/v1/mutate", {
      data: { resource: "entries", operation: "delete", id: createdId },
    });
    expect(deleteRes.status(), await deleteRes.text()).toBe(200);
    createdId = null;

    const countAfterDelete = await (await ctx.post("/api/v1/query", {
      data: { resource: "entries", operation: "count" },
    })).json();
    expect(countAfterDelete.total).toBe(before);
  } finally {
    if (createdId) {
      await ctx.post("/api/v1/mutate", {
        data: { resource: "entries", operation: "delete", id: createdId },
      });
    }
    await ctx.dispose();
  }
});

// `article` requires journal_id (see setup.js oneOf): omitting it must be a
// client error, asserting the schema validator rejects the write rather than
// the request 500ing or silently succeeding.
test("create article missing journal_id is rejected (>=400, <500)", async () => {
  const ctx = await requestFixture.newContext({ baseURL: API_BASE });
  const res = await ctx.post("/api/v1/mutate", {
    data: {
      resource: "entries",
      operation: "create",
      data: {
        citekey: "pdv-dup",
        entry_type: "article",
        title: "x",
        year: 2020,
      },
    },
  });
  expect(res.status()).toBeGreaterThanOrEqual(400);
  expect(res.status()).toBeLessThan(500);
  await ctx.dispose();
});
