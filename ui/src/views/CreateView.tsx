// "New entry" route: wraps EntryForm, creates the entry, then navigates to its
// detail page. Surfaces any API error inline rather than navigating away.
import { useState } from "@asymmetric-effort/specifyjs";
import { useNavigate, Link } from "@asymmetric-effort/specifyjs";
import { Card } from "@asymmetric-effort/specifyjs/components";
import { EntryForm } from "../components/EntryForm";
import { mutate } from "../api/client";

/** Create-entry view. On success routes to /entries/:id of the new record. */
export function CreateView() {
  const navigate = useNavigate();
  const [apiError, setApiError] = useState<string | null>(null);

  async function onSubmit(data: Record<string, unknown>) {
    setApiError(null);
    try {
      const res = await mutate({ resource: "entries", operation: "create", data });
      navigate(`/entries/${res.id}`);
    } catch (e) {
      setApiError(e instanceof Error ? e.message : String(e));
    }
  }

  return (
    <Card>
      <h2>New entry</h2>
      <Link to="/">← Back to list</Link>
      <EntryForm submitLabel="Create" apiError={apiError} onSubmit={onSubmit} />
    </Card>
  );
}
