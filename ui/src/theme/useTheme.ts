import { useEffect, useState } from "@asymmetric-effort/specifyjs";

// SpecifyJS ships no theme provider/hook (its components only read --color-*
// CSS tokens), so the app owns theme state. Three explicit modes; "system"
// follows the OS via prefers-color-scheme.
/** User-selectable theme preference. */
export type ThemeMode = "light" | "dark" | "system";
/** The concrete theme actually applied (system resolved to one of these). */
export type ResolvedTheme = "light" | "dark";

const STORAGE_KEY = "mongo-bib-theme";

function systemPrefersDark(): boolean {
  return typeof window !== "undefined" &&
    window.matchMedia?.("(prefers-color-scheme: dark)").matches === true;
}

function readStored(): ThemeMode {
  try {
    const v = localStorage.getItem(STORAGE_KEY);
    if (v === "light" || v === "dark" || v === "system") return v;
  } catch {
    // localStorage may be unavailable (private mode); fall through to default.
  }
  return "system";
}

function resolve(mode: ThemeMode): ResolvedTheme {
  if (mode === "system") return systemPrefersDark() ? "dark" : "light";
  return mode;
}

function apply(resolved: ResolvedTheme): void {
  document.documentElement.setAttribute("data-theme", resolved);
}

/** What {@link useTheme} returns: current preference, resolved theme, setter. */
export interface ThemeApi {
  mode: ThemeMode;
  resolved: ResolvedTheme;
  setMode: (mode: ThemeMode) => void;
}

/**
 * Theme state hook. Persists the mode to localStorage, reflects the resolved
 * theme onto `<html data-theme>` (which theme.css keys off), and live-tracks the
 * OS preference while in "system" mode.
 */
export function useTheme(): ThemeApi {
  const [mode, setModeState] = useState<ThemeMode>(() => readStored());
  const [resolved, setResolved] = useState<ResolvedTheme>(() => resolve(readStored()));

  // Reflect the resolved theme onto <html> whenever the mode changes.
  useEffect(() => {
    const next = resolve(mode);
    setResolved(next);
    apply(next);
  }, [mode]);

  // In "system" mode, track live OS preference changes.
  useEffect(() => {
    if (mode !== "system") return;
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = () => {
      const next: ResolvedTheme = mq.matches ? "dark" : "light";
      setResolved(next);
      apply(next);
    };
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, [mode]);

  function setMode(next: ThemeMode): void {
    try {
      localStorage.setItem(STORAGE_KEY, next);
    } catch {
      // Persistence is best-effort; the in-memory mode still applies.
    }
    setModeState(next);
  }

  return { mode, resolved, setMode };
}
