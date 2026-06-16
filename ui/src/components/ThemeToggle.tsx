import { Button } from "@asymmetric-effort/specifyjs/components";
import { useTheme } from "../theme/useTheme";
import type { ThemeMode } from "../theme/useTheme";

// Cycles light -> dark -> system. Lives in the App-shell header so it is
// reachable from every route. The label shows the current mode; the wrapping
// span carries data-mode/data-testid (the Button does not forward data-*).
const NEXT: Record<ThemeMode, ThemeMode> = {
  light: "dark",
  dark: "system",
  system: "light",
};

const ICON: Record<ThemeMode, string> = {
  light: "☀",
  dark: "🌙",
  system: "🖥",
};

/** Header control that cycles the theme mode (light -> dark -> system). */
export function ThemeToggle() {
  const { mode, setMode } = useTheme();
  return (
    <span data-testid="theme-toggle" data-mode={mode}>
      <Button
        variant="ghost"
        size="sm"
        ariaLabel={`Theme: ${mode}. Switch to ${NEXT[mode]}.`}
        onClick={() => setMode(NEXT[mode])}
      >
        {`${ICON[mode]} ${mode}`}
      </Button>
    </span>
  );
}
