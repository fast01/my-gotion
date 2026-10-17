import React, { useEffect } from "react";
import { Sun, Moon, Laptop } from "lucide-react";

export type ThemeMode = "light" | "dark" | "system";

const ORDER: ThemeMode[] = ["light", "dark", "system"];

const LABEL: Record<ThemeMode, string> = {
  light: "Light",
  dark: "Dark",
  system: "System",
};

export function ThemeToggle() {
  const [theme, setTheme] = React.useState<ThemeMode>(() => {
    return (localStorage.getItem("mygotion_theme") as ThemeMode) || "system";
  });

  useEffect(() => {
    const root = document.documentElement;
    const media = window.matchMedia("(prefers-color-scheme: dark)");

    const applyTheme = (t: ThemeMode) => {
      const isDark = t === "dark" || (t === "system" && media.matches);
      root.classList.toggle("dark", isDark);
    };

    applyTheme(theme);
    localStorage.setItem("mygotion_theme", theme);

    const onMediaChange = () => {
      if (theme === "system") applyTheme("system");
    };

    media.addEventListener("change", onMediaChange);
    return () => media.removeEventListener("change", onMediaChange);
  }, [theme]);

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
