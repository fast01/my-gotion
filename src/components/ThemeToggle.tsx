import React, { useEffect, useState } from "react";
import { Sun, Moon, Laptop } from "lucide-react";

export type ThemeMode = "light" | "dark" | "system";

export function ThemeToggle() {
  const [theme, setTheme] = useState<ThemeMode>(() => {
    return (localStorage.getItem("mygotion_theme") as ThemeMode) || "system";
  });

  useEffect(() => {
    const root = document.documentElement;
    const media = window.matchMedia("(prefers-color-scheme: dark)");

    function applyTheme(t: ThemeMode) {
      const isDark = t === "dark" || (t === "system" && media.matches);
      if (isDark) {
        root.classList.add("dark");
      } else {
        root.classList.remove("dark");
      }
    }

    applyTheme(theme);
    localStorage.setItem("mygotion_theme", theme);

    function onMediaChange() {
      if (theme === "system") {
        applyTheme("system");
      }
    }

    media.addEventListener("change", onMediaChange);
    return () => media.removeEventListener("change", onMediaChange);
  }, [theme]);

  const cycleTheme = () => {
    if (theme === "system") setTheme("light");
    else if (theme === "light") setTheme("dark");
    else setTheme("system");
  };

  return (
    <button
      onClick={cycleTheme}
      className="p-1.5 rounded-md hover:bg-[var(--sidebar-hover)] text-[var(--muted)] hover:text-[var(--foreground)] transition-colors flex items-center gap-1.5 text-xs cursor-pointer"
      title={`Current theme: ${theme} (Click to switch)`}
      aria-label="Toggle Theme"
    >
      {theme === "light" && <Sun className="w-4 h-4 text-amber-500" />}
      {theme === "dark" && <Moon className="w-4 h-4 text-indigo-400" />}
      {theme === "system" && <Laptop className="w-4 h-4 text-[var(--muted)]" />}
      <span className="capitalize">{theme}</span>
    </button>
  );
}
