// Relationship graph view: loads the whole (capped) corpus, joins entries to
// people/venues/subjects via the junction tables, runs a small dependency-free
// force-directed layout, and renders draggable cards + colour-coded edges.
import { useEffect, useState } from "@asymmetric-effort/specifyjs";
import { Link } from "@asymmetric-effort/specifyjs";
import { Alert, Spinner } from "@asymmetric-effort/specifyjs/components";
import { query } from "../api/client";
import type {
  Entry,
  EntryRole,
  Person,
  NamedRecord,
} from "../api/types";

// ---------------------------------------------------------------------------
// Graph model
// ---------------------------------------------------------------------------

/** Card categories in the graph; "publication" is the central entry node. */
type NodeKind =
  | "publication"
  | "author"
  | "editor"
  | "subject"
  | "journal"
  | "publisher"
  | "institution"
  | "series";

/** Edge relationship type. Every kind except publication-to-publication
 *  `crossref` connects a publication to a node of the same-named kind. */
type EdgeKind = Exclude<NodeKind, "publication"> | "crossref";

/** A laid-out card. `id` namespaces by kind so the same person/venue id can't
 *  collide across categories. */
interface GraphNode {
  id: string; // unique: `${kind}:${refId}`
  kind: NodeKind;
  title: string; // primary line
  subtitle?: string; // secondary line
  entryId?: string; // for publications: link target
}

/** A relationship line between two {@link GraphNode} ids. */
interface GraphEdge {
  source: string;
  target: string;
  kind: EdgeKind;
}

// All cards are yellow; the relationship edges are colour-coded by kind.
const EDGE_COLORS: Record<EdgeKind, string> = {
  author: "#2563eb",
  editor: "#7c3aed",
  subject: "#16a34a",
  journal: "#ea580c",
  publisher: "#dc2626",
  institution: "#0891b2",
  series: "#9333ea",
  crossref: "#6b7280",
};

// Entry-centric cap: include at most this many publications, then pull in only
// the people/venues/subjects they connect to. Keeps a large corpus usable.
const MAX_PUBLICATIONS = 60;
const CARD_W = 170;
const CARD_H = 64;

// ---------------------------------------------------------------------------
// Data loading
// ---------------------------------------------------------------------------

// `list` ignores `filter` server-side today, so we page through and filter
// client-side. Bounded by a hard page cap to avoid runaway loops.
/** Page through a resource and concatenate all rows (client-side full fetch). */
async function listAll<T>(resource: Parameters<typeof query>[0]["resource"]): Promise<T[]> {
  const PAGE = 500;
  const HARD_CAP = 20;
  const out: T[] = [];
  for (let page = 1; page <= HARD_CAP; page++) {
    const res = await query<T>({ resource, operation: "list", page, page_size: PAGE });
    out.push(...res.data);
    if (res.data.length < PAGE) break;
  }
  return out;
}

/** Map a venue lookup resource name to its {@link NodeKind}. */
function venueKindFor(resource: string): NodeKind {
  switch (resource) {
    case "journals":
      return "journal";
    case "publishers":
      return "publisher";
    case "institutions":
      return "institution";
    default:
      return "series";
  }
}

/** The assembled graph plus the un-capped publication count (for the "showing
 *  N of M" notice). */
interface GraphData {
  nodes: GraphNode[];
  edges: GraphEdge[];
  totalPublications: number;
}

/**
 * Fetch every collection in parallel and join them into nodes + edges. Caps to
 * {@link MAX_PUBLICATIONS} publications, then only pulls in the people/venues/
 * subjects/crossrefs those entries actually reference (in-graph targets only).
 */
async function loadGraph(): Promise<GraphData> {
  const [
    allEntries,
    people,
    journals,
    publishers,
    institutions,
    series,
    authorLinks,
    editorLinks,
  ] = await Promise.all([
    listAll<Entry>("entries"),
    listAll<Person>("people"),
    listAll<NamedRecord>("journals"),
    listAll<NamedRecord>("publishers"),
    listAll<NamedRecord>("institutions"),
    listAll<NamedRecord>("series"),
    listAll<EntryRole>("entry_authors"),
    listAll<EntryRole>("entry_editors"),
  ]);

  const entries = allEntries.slice(0, MAX_PUBLICATIONS);
  const includedEntryIds = new Set(entries.map((e) => e._id));

  const peopleById = new Map(people.map((p) => [p._id, p]));
  const venueIndex = new Map<string, { rec: NamedRecord; kind: NodeKind }>();
  for (const [resource, recs] of [
    ["journals", journals],
    ["publishers", publishers],
    ["institutions", institutions],
    ["series", series],
  ] as const) {
    for (const rec of recs) venueIndex.set(rec._id, { rec, kind: venueKindFor(resource) });
  }

  const nodes = new Map<string, GraphNode>();
  const edges: GraphEdge[] = [];
  const addNode = (n: GraphNode) => {
    if (!nodes.has(n.id)) nodes.set(n.id, n);
  };

  // Publications
  for (const e of entries) {
    addNode({
      id: `publication:${e._id}`,
      kind: "publication",
      title: e.title || e.citekey,
      subtitle: [e.entry_type, e.year].filter(Boolean).join(" · "),
      entryId: e._id,
    });
  }

  // People via junctions (author/editor)
  for (const [links, kind] of [
    [authorLinks, "author"],
    [editorLinks, "editor"],
  ] as const) {
    for (const link of links) {
      if (!includedEntryIds.has(link.entry_id)) continue;
      const p = peopleById.get(link.person_id);
      if (!p) continue;
      const id = `${kind}:${p._id}`;
      addNode({
        id,
        kind,
        title: [p.given_names, p.family_name, p.suffix].filter(Boolean).join(" ") || p.family_name,
      });
      edges.push({ source: `publication:${link.entry_id}`, target: id, kind });
    }
  }

  // Venues (journal/publisher/institution/series) and subjects (keywords)
  for (const e of entries) {
    const pub = `publication:${e._id}`;
    const venueRefs: Array<[string | undefined, EdgeKind]> = [
      [e.journal_id, "journal"],
      [e.publisher_id, "publisher"],
      // school_id / institution_id / organization_id all reference the shared
      // `institutions` collection (distinguished by `kind`).
      [e.institution_id, "institution"],
      [e.school_id, "institution"],
      [e.organization_id, "institution"],
      [e.series_id, "series"],
    ];
    for (const [refId, kind] of venueRefs) {
      if (!refId) continue;
      const v = venueIndex.get(refId);
      if (!v) continue;
      const id = `${kind}:${refId}`;
      addNode({ id, kind: v.kind, title: v.rec.name, subtitle: v.rec.kind });
      edges.push({ source: pub, target: id, kind });
    }
    for (const kw of e.keywords ?? []) {
      const key = kw.trim();
      if (!key) continue;
      const id = `subject:${key.toLowerCase()}`;
      addNode({ id, kind: "subject", title: key });
      edges.push({ source: pub, target: id, kind: "subject" });
    }
    // Publication -> publication (crossref), only when the target is in-graph.
    if (e.crossref_id && includedEntryIds.has(e.crossref_id)) {
      edges.push({ source: pub, target: `publication:${e.crossref_id}`, kind: "crossref" });
    }
  }

  return { nodes: [...nodes.values()], edges, totalPublications: allEntries.length };
}

// ---------------------------------------------------------------------------
// Flow layout (top-left origin, reads left-to-right then wraps down)
// ---------------------------------------------------------------------------

/** A node centre in canvas coordinates. */
interface Pos {
  x: number;
  y: number;
}

/** Result of {@link computeLayout}: node centres plus the canvas size. */
interface Layout {
  positions: Map<string, Pos>;
  width: number;
  height: number;
}

// Padding from the top/left edge so the first card isn't flush against the
// border, and per-cell gaps between cards in the flow grid.
const PAD = 24;
const COL_GAP = 36;
const ROW_GAP = 44;

/**
 * Deterministic flow layout: order cards so each publication is immediately
 * followed by the neighbours it introduces (keeping related cards adjacent),
 * then place them row-major from the upper-left corner — filling rightward and
 * wrapping down. Unlike a force layout this fills the top-left corner exactly
 * and grows predictably toward the right and bottom.
 */
function computeLayout(nodes: GraphNode[], edges: GraphEdge[]): Layout {
  const n = nodes.length;
  if (n === 0) return { positions: new Map(), width: PAD * 2, height: PAD * 2 };

  const byId = new Map(nodes.map((node) => [node.id, node]));

  // Outgoing neighbours per source, in edge order, so a publication's authors/
  // venues/subjects trail right after it in the flow.
  const neighbors = new Map<string, string[]>();
  for (const e of edges) {
    const list = neighbors.get(e.source);
    if (list) list.push(e.target);
    else neighbors.set(e.source, [e.target]);
  }

  const placed = new Set<string>();
  const order: GraphNode[] = [];
  const place = (node: GraphNode) => {
    if (placed.has(node.id)) return;
    placed.add(node.id);
    order.push(node);
  };
  // Publications first (in their existing order), each trailed by its neighbours.
  for (const node of nodes) {
    if (node.kind !== "publication") continue;
    place(node);
    for (const t of neighbors.get(node.id) ?? []) {
      const tn = byId.get(t);
      if (tn) place(tn);
    }
  }
  // Anything not reachable from a publication (defensive) goes at the end.
  for (const node of nodes) place(node);

  // Square-ish grid so the graph grows toward both the right and the bottom.
  const cols = Math.max(1, Math.round(Math.sqrt(order.length)));
  const cellW = CARD_W + COL_GAP;
  const cellH = CARD_H + ROW_GAP;

  const positions = new Map<string, Pos>();
  order.forEach((node, i) => {
    const col = i % cols;
    const row = Math.floor(i / cols);
    positions.set(node.id, {
      x: PAD + CARD_W / 2 + col * cellW,
      y: PAD + CARD_H / 2 + row * cellH,
    });
  });

  const rows = Math.ceil(order.length / cols);
  return {
    positions,
    width: PAD * 2 + cols * cellW,
    height: PAD * 2 + rows * cellH,
  };
}

// ---------------------------------------------------------------------------
// View
// ---------------------------------------------------------------------------

/**
 * Graph route. Loads data once, computes the flow layout whenever the data
 * changes, and lets the user drag individual cards (overriding the laid-out
 * position for that node).
 */
export function GraphView() {
  const [data, setData] = useState<GraphData | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [positions, setPositions] = useState<Map<string, Pos>>(new Map());
  const [dims, setDims] = useState<{ w: number; h: number }>({ w: 1200, h: 800 });
  const [dragId, setDragId] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const g = await loadGraph();
        if (cancelled) return;
        setData(g);
      } catch (e) {
        if (!cancelled) setError(e instanceof Error ? e.message : String(e));
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    if (!data) return;
    const layout = computeLayout(data.nodes, data.edges);
    setPositions(layout.positions);
    setDims({ w: layout.width, h: layout.height });
  }, [data]);

  // While a card is held, translate its stored position by the pointer delta.
  function onPointerMove(e: { movementX: number; movementY: number }) {
    if (!dragId) return;
    setPositions((prev) => {
      const next = new Map(prev);
      const p = next.get(dragId);
      if (p) next.set(dragId, { x: p.x + e.movementX, y: p.y + e.movementY });
      return next;
    });
  }

  if (loading) return <Spinner />;
  if (error) return <Alert type="error" title="Error">{error}</Alert>;
  if (!data || data.nodes.length === 0) {
    return <Alert type="info" title="Nothing to graph">No records yet — add some entries first.</Alert>;
  }

  const truncated = data.totalPublications > MAX_PUBLICATIONS;

  return (
    <div>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: "0.5rem", marginBottom: "0.75rem" }}>
        <div style={{ display: "flex", gap: "0.75rem", flexWrap: "wrap" }}>
          {(Object.keys(EDGE_COLORS) as EdgeKind[]).map((k) => (
            <span key={k} style={{ display: "inline-flex", alignItems: "center", gap: "0.3rem", fontSize: "0.75rem", color: "var(--color-text-muted)" }}>
              <span style={{ width: "14px", height: "3px", background: EDGE_COLORS[k], display: "inline-block", borderRadius: "2px" }} />
              {k}
            </span>
          ))}
        </div>
        <span style={{ fontSize: "0.8rem", color: "var(--color-text-muted)" }}>
          {data.nodes.length} cards · {data.edges.length} edges
          {truncated ? ` · showing ${MAX_PUBLICATIONS} of ${data.totalPublications} publications` : ""}
        </span>
      </div>

      <div
        style={{
          position: "relative",
          height: "72vh",
          overflow: "auto",
          border: "1px solid var(--color-border)",
          borderRadius: "8px",
          background: "var(--color-bg-subtle)",
          touchAction: "none",
        }}
        onPointerMove={onPointerMove}
        onPointerUp={() => setDragId(null)}
        onPointerLeave={() => setDragId(null)}
      >
        <div style={{ position: "relative", width: `${dims.w}px`, height: `${dims.h}px` }}>
          <svg width={dims.w} height={dims.h} style={{ position: "absolute", top: 0, left: 0, pointerEvents: "none" }}>
            {data.edges.map((edge, i) => {
              const s = positions.get(edge.source);
              const t = positions.get(edge.target);
              if (!s || !t) return null;
              return (
                <line
                  key={i}
                  x1={s.x}
                  y1={s.y}
                  x2={t.x}
                  y2={t.y}
                  stroke={EDGE_COLORS[edge.kind]}
                  strokeWidth={1.5}
                  strokeOpacity={0.55}
                />
              );
            })}
          </svg>

          {data.nodes.map((node) => {
            const p = positions.get(node.id);
            if (!p) return null;
            return (
              <div
                key={node.id}
                onPointerDown={(e: { stopPropagation: () => void }) => {
                  e.stopPropagation();
                  setDragId(node.id);
                }}
                style={{
                  position: "absolute",
                  left: `${p.x - CARD_W / 2}px`,
                  top: `${p.y - CARD_H / 2}px`,
                  width: `${CARD_W}px`,
                  minHeight: `${CARD_H}px`,
                  boxSizing: "border-box",
                  background: "#fde68a",
                  color: "#1f2937",
                  border: "1px solid #f59e0b",
                  borderRadius: "8px",
                  boxShadow: "0 1px 3px rgba(0,0,0,0.25)",
                  padding: "0.35rem 0.5rem",
                  cursor: dragId === node.id ? "grabbing" : "grab",
                  userSelect: "none",
                  fontSize: "0.78rem",
                  lineHeight: 1.25,
                }}
              >
                <div style={{ textTransform: "uppercase", fontSize: "0.6rem", letterSpacing: "0.04em", color: "#92400e", fontWeight: 600 }}>
                  {node.kind}
                </div>
                <div style={{ fontWeight: 600, overflow: "hidden", textOverflow: "ellipsis", display: "-webkit-box", WebkitLineClamp: 2, WebkitBoxOrient: "vertical" }}>
                  {node.entryId ? (
                    <Link to={`/entries/${node.entryId}`}>{node.title}</Link>
                  ) : (
                    node.title
                  )}
                </div>
                {node.subtitle ? (
                  <div style={{ color: "#6b7280", fontSize: "0.7rem" }}>{node.subtitle}</div>
                ) : null}
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}
