// Browser entry point: mounts <App> into #root using SpecifyJS's DOM renderer.
import { createRoot } from "@asymmetric-effort/specifyjs/dom";
import { App } from "./App";

const container = document.getElementById("root");
if (!container) throw new Error("#root not found");
createRoot(container).render(<App />);
