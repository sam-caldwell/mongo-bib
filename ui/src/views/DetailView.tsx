// Single-entry view: shows resolved authors/editors (read-only for v1) and,
// for writers, an inline edit form. Loads the entry plus both junction tables.
import { useEffect, useState } from "@asymmetric-effort/specifyjs";
import { useParams, useNavigate, Link } from "@asymmetric-effort/specifyjs";
import {
  Card,
  Alert,
  Spinner,
  Tag,
} from "@asymmetric-effort/specifyjs/components";
import { EntryForm } from "../components/EntryForm";
import { query, mutate } from "../api/client";
import type { Entry, EntryRole, Person } from "../api/types";
import { useAuth } from "../api/useAuth";

/** Render a person's display name from its parts, skipping any missing piece. */
function personName(p: Person): string {
  return [p.given_names, p.family_name, p.suffix].filter(Boolean).join(" ");
}

/** Entry detail/edit view keyed on the `:id` route param. */
export function DetailView() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { canWrite } = useAuth();
  const [entry, setEntry] = useState<Entry | null>(null);
  const [authors, setAuthors] = useState<Person[]>([]);
  const [editors, setEditors] = useState<Person[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [apiError, setApiError] = useState<string | null>(null);

  // Resolve a junction collection (entry_authors/entry_editors) into ordered
  // person records. NOTE: list ignores `filter` server-side today, so we filter
  // the fetched page client-side by entry_id.
  // TODO: use filter once the API honors it on operation:list
  async function resolveRole(resource: "entry_authors" | "entry_editors"): Promise<Person[]> {
    const roleRes = await query<EntryRole>({
      resource,
      operation: "list",
      page: 1,
      page_size: 500,
    });
    const links = roleRes.data
      .filter((r) => r.entry_id === id)
      .sort((a, b) => a.position - b.position);
    const people: Person[] = [];
    for (const link of links) {
      const personRes = await query<Person>({
        resource: "people",
        operation: "get",
        id: link.person_id,
      });
      const p = personRes.data[0];
      if (p) people.push(p);
    }
    return people;
  }

  async function load() {
    setLoading(true);
    setError(null);
    try {
      const res = await query<Entry>({ resource: "entries", operation: "get", id });
      const found = res.data[0] ?? null;
      setEntry(found);
      if (found) {
        const [a, e] = await Promise.all([
          resolveRole("entry_authors"),
          resolveRole("entry_editors"),
        ]);
        setAuthors(a);
        setEditors(e);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void load();
  }, [id]);

  async function onSubmit(data: Record<string, unknown>) {
    setApiError(null);
    try {
      await mutate({ resource: "entries", operation: "update", id, data });
      await load();
    } catch (e) {
      setApiError(e instanceof Error ? e.message : String(e));
    }
  }

  if (loading) return <Spinner />;
  if (error) return <Alert type="error" title="Error">{error}</Alert>;
  if (!entry) {
    return (
      <Card>
        <Alert type="warning" title="Not found">No entry with id {id}.</Alert>
        <Link to="/">← Back to list</Link>
      </Card>
    );
  }

  return (
    <Card>
      <h2>{entry.title || entry.citekey}</h2>
      <Link to="/">← Back to list</Link>

      <section>
        <h3>Authors</h3>
        {authors.length ? (
          authors.map((p) => <Tag key={p._id} label={personName(p)} />)
        ) : (
          <p>None</p>
        )}
        <h3>Editors</h3>
        {editors.length ? (
          editors.map((p) => <Tag key={p._id} label={personName(p)} />)
        ) : (
          <p>None</p>
        )}
        {/* Author/editor EDITING deferred — display only for v1. */}
      </section>

      {canWrite ? (
        <section>
          <h3>Edit</h3>
          <EntryForm
            initial={entry}
            submitLabel="Save changes"
            apiError={apiError}
            onSubmit={onSubmit}
          />
        </section>
      ) : null}

      {!canWrite ? (
        <button type="button" onClick={() => navigate("/")}>Back</button>
      ) : null}
    </Card>
  );
}
