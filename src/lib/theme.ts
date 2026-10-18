import { useSyncExternalStore } from "react";

export type ThemeMode = "light" | "dark" | "system";

const STORAGE_KEY = "mygotion_theme";

function readStoredTheme(): ThemeMode {
  if (typeof localStorage === "undefined") return "system";
  const stored = localStorage.getItem(STORAGE_KEY);
  return stored === "light" || stored === "dark" || stored === "system" ? stored : "system";
}

const listeners = new Set<() => void>();
const media =
  typeof window !== "undefined" ? window.matchMedia("(prefers-color-scheme: dark)") : null;

let current: ThemeMode = readStoredTheme();

function applyTheme(mode: ThemeMode) {
  if (typeof document === "undefined") return;
  const isDark = mode === "dark" || (mode === "system" && (media?.matches ?? false));
  document.documentElement.classList.toggle("dark", isDark);
}

function getSnapshot(): ThemeMode {
  return current;
}

function getServerSnapshot(): ThemeMode {
  return "system";
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/** setTheme persists the choice and applies it to the document immediately. */
function setTheme(next: ThemeMode) {
  if (next === current) return;
  current = next;
  try {
    localStorage.setItem(STORAGE_KEY, next);
  } catch {
    // Private mode or a full quota must not break the UI.
  }
  applyTheme(current);
  for (const listener of listeners) listener();
}

// Apply before the first render of any consumer: the module is imported by
// ThemeToggle and the settings panel, both of which run after this.
applyTheme(current);

// Follow the OS only while the user chose "system"; the explicit modes win.
media?.addEventListener("change", () => {
  if (current === "system") applyTheme(current);
});

/** useTheme is the single source of truth shared by the toggle and settings. */
export function useTheme(): readonly [ThemeMode, (next: ThemeMode) => void] {
  const theme = useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);
  return [theme, setTheme] as const;
}
