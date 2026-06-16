// Thin transport over the two-endpoint API (query + mutate). All operations
// POST a JSON body — there are no query strings and no per-resource URLs.
import { secureFetch } from "@asymmetric-effort/specifyjs";
import type {
  MutateRequest,
  MutateResponse,
  QueryRequest,
  QueryResponse,
} from "./types";

// Same-origin relative base. secureFetch permits relative URLs (its
// assertSecureUrl only rejects plaintext http:// hosts), so /api/* sails
// through and Vite's proxy forwards it to the compose `api` service.
const QUERY_URL = "/api/v1/query";
const MUTATE_URL = "/api/v1/mutate";

/** Non-2xx response from the API. `body` carries the server's error detail. */
export class ApiError extends Error {
  status: number;
  body: string;
  constructor(status: number, body: string) {
    super(`API ${status}: ${body}`);
    this.status = status;
    this.body = body;
  }
}

/**
 * POST `payload` as JSON and parse the JSON response. Throws {@link ApiError}
 * on non-2xx, preferring the server's `error` field when the body is JSON.
 */
async function post<T>(url: string, payload: unknown): Promise<T> {
  const res = await secureFetch(url, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(payload),
  });
  const text = await res.text();
  if (!res.ok) {
    // The API may return a raw Mongo validator dump in `error`; surface it.
    let detail = text;
    try {
      const parsed = JSON.parse(text);
      detail = typeof parsed.error === "string" ? parsed.error : text;
    } catch {
      // keep raw text
    }
    throw new ApiError(res.status, detail);
  }
  return text ? (JSON.parse(text) as T) : ({} as T);
}

/** Read path: list/get/count/search a resource. The body discriminates op. */
export function query<T = Record<string, unknown>>(
  req: QueryRequest,
): Promise<QueryResponse<T>> {
  return post<QueryResponse<T>>(QUERY_URL, req);
}

/** Write path: create/update/delete a resource (writer-gated server-side). */
export function mutate<T = Record<string, unknown>>(
  req: MutateRequest,
): Promise<MutateResponse<T>> {
  return post<MutateResponse<T>>(MUTATE_URL, req);
}
