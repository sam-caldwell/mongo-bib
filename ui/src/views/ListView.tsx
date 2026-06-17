// Landing view: paginated, searchable grid of entries with delete + "new"
// affordances (write actions gated on canWrite).
import { useEffect, useState } from "@asymmetric-effort/specifyjs";
import { Link, useNavigate } from "@asymmetric-effort/specifyjs";
import {
  DataGrid,
  Pagination,
  Button,
  Modal,
  Alert,
  Spinner,
  TextField,
  EmptyState,
} from "@asymmetric-effort/specifyjs/components";
import type { DataGridColumn } from "@asymmetric-effort/specifyjs/components";
import { query, mutate } from "../api/client";
import type { Entry } from "../api/types";
import { useAuth } from "../api/useAuth";

const PAGE_SIZE = 10;

/** Paginated entries grid. Both listing and search run server-side (search
 *  matches title/booktitle/keywords and resolves authors → entries across the
 *  whole DB). Delete/new are shown only to writers. */
export function ListView() {
  const navigate = useNavigate();
  const { canWrite } = useAuth();
  const [entries, setEntries] = useState<Entry[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [search, setSearch] = useState(""); // raw input value
  const [term, setTerm] = useState(""); // debounced term that drives the query
  const [pendingDelete, setPendingDelete] = useState<Entry | null>(null);

  // Debounce keystrokes into `term` so we don't hit the server on every letter,
  // and reset to page 1 whenever the term changes (the result set is different).
  useEffect(() => {
    const handle = setTimeout(() => {
      setTerm(search.trim());
      setPage(1);
    }, 300);
    return () => clearTimeout(handle);
  }, [search]);

  // Loads one page. An empty term lists everything; a non-empty term runs the
  // server-side `search` op, which queries the whole DB (not just this page).
  async function load() {
    setLoading(true);
    setError(null);
    try {
      const res = await query<Entry>(
        term
          ? { resource: "entries", operation: "search", search: term, page, page_size: PAGE_SIZE }
          : { resource: "entries", operation: "list", page, page_size: PAGE_SIZE, sort: { citekey: 1 } },
      );
      setEntries(res.data);
      setTotal(res.total ?? res.data.length);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void load();
  }, [page, term]);

  async function confirmDelete() {
    if (!pendingDelete) return;
    try {
      await mutate({ resource: "entries", operation: "delete", id: pendingDelete._id });
      setPendingDelete(null);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      setPendingDelete(null);
    }
  }

  const columns: DataGridColumn[] = [
    {
      key: "title",
      header: "Title",
      render: (_v, row) => (
        <Link to={`/entries/${row._id as string}`}>
          {(row.title as string) || (row.citekey as string)}
        </Link>
      ),
    },
    { key: "entry_type", header: "Type", width: "120px" },
    { key: "year", header: "Year", width: "80px" },
    { key: "citekey", header: "Citekey", width: "180px" },
    {
      key: "_actions",
      header: "",
      width: "100px",
      render: (_v, row) =>
        canWrite ? (
          <Button
            variant="danger"
            size="sm"
            onClick={() => setPendingDelete(row as unknown as Entry)}
          >
            Delete
          </Button>
        ) : null,
    },
  ];

  return (
    <div>
      <div style={{ display: "flex", gap: "0.5rem", alignItems: "flex-end", marginBottom: "1rem" }}>
        <TextField
          label="Search"
          type="search"
          placeholder="title, publication, author, keyword…"
          value={search}
          onInput={setSearch}
        />
        {canWrite ? (
          <Button variant="primary" onClick={() => navigate("/entries/new")}>
            New entry
          </Button>
        ) : null}
      </div>

      {error ? (
        <Alert type="error" title="Error" closable onClose={() => setError(null)}>
          {error}
        </Alert>
      ) : null}

      {loading ? (
        <Spinner />
      ) : entries.length === 0 ? (
        term ? (
          <EmptyState title="No matches" description={`Nothing matched "${term}".`} />
        ) : (
          <EmptyState title="No entries" description="Create your first bibliography entry." />
        )
      ) : (
        <DataGrid columns={columns} data={entries as unknown as Record<string, unknown>[]} bordered striped />
      )}

      <Pagination
        total={total}
        pageSize={PAGE_SIZE}
        currentPage={page}
        onChange={setPage}
      />

      <Modal
        open={pendingDelete !== null}
        onClose={() => setPendingDelete(null)}
        title="Delete entry?"
        footer={
          <div style={{ display: "flex", gap: "0.5rem", justifyContent: "flex-end" }}>
            <Button variant="ghost" onClick={() => setPendingDelete(null)}>Cancel</Button>
            <Button variant="danger" onClick={() => void confirmDelete()}>Delete</Button>
          </div>
        }
      >
        <p>
          Permanently delete <strong>{pendingDelete?.title || pendingDelete?.citekey}</strong>?
        </p>
      </Modal>
    </div>
  );
}
