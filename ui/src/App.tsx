// App shell: persistent header (nav + theme toggle + current user) plus the
// hash-routed view outlet. Mounted once at the root by main.tsx.
import { Router, Route, Link } from "@asymmetric-effort/specifyjs";
import { ListView } from "./views/ListView";
import { CreateView } from "./views/CreateView";
import { DetailView } from "./views/DetailView";
import { GraphView } from "./views/GraphView";
import { useAuth } from "./api/useAuth";
import { ThemeToggle } from "./components/ThemeToggle";
import "./theme/theme.css";

/**
 * Root component. Renders the chrome shared by every route and the SpecifyJS
 * hash <Router>. Routes are ordered most-specific-first; the unparameterised
 * paths use `exact` so they don't shadow `/entries/:id`.
 */
export function App() {
  const { user } = useAuth();
  return (
    <div style={{ maxWidth: "960px", margin: "0 auto", padding: "1rem", fontFamily: "system-ui, sans-serif" }}>
      <header style={{ display: "flex", justifyContent: "space-between", alignItems: "center", borderBottom: "1px solid var(--app-header-border)", marginBottom: "1rem" }}>
        <h1 style={{ margin: 0 }}>
          <Link to="/">mongo-bib</Link>
        </h1>
        <div style={{ display: "flex", gap: "0.75rem", alignItems: "center" }}>
          <Link to="/">List</Link>
          <Link to="/graph">Graph</Link>
          <ThemeToggle />
          <span data-testid="current-user">{user}</span>
        </div>
      </header>
      <Router>
        <Route path="/" exact component={ListView} />
        <Route path="/entries" exact component={ListView} />
        <Route path="/entries/new" exact component={CreateView} />
        <Route path="/graph" exact component={GraphView} />
        <Route path="/entries/:id" component={DetailView} />
      </Router>
    </div>
  );
}
