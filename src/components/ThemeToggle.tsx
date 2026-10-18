import { Sun, Moon, Laptop } from "lucide-react";
import { useTheme, type ThemeMode } from "../lib/theme";

const ORDER: ThemeMode[] = ["light", "dark", "system"];

const LABEL: Record<ThemeMode, string> = {
  light: "Light",
  dark: "Dark",
  system: "System",
};

export function ThemeToggle() {
  const [theme, setTheme] = useTheme();

  const Icon = theme === "light" ? Sun : theme === "dark" ? Moon : Laptop;
  const next: ThemeMode = ORDER[(ORDER.indexOf(theme) + 1) % ORDER.length] ?? "system";

  return (
    <button
      type="button"
      onClick={() => setTheme(next)}
      className="flex items-center gap-1.5 rounded-md px-1.5 py-1 text-[11px] text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
      title={`Theme: ${LABEL[theme]} — click to change`}
      aria-label={`Theme: ${LABEL[theme]}. Click to change.`}
    >
      <Icon className="h-3.5 w-3.5" />
      <span>{LABEL[theme]}</span>
    </button>
  );
}
