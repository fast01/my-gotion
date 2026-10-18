import { useSyncExternalStore } from "react";

export type EditorFontSize = "small" | "default" | "large";

const FONT_SIZE_KEY = "mygotion_editor_font_size";
const SPELLCHECK_KEY = "mygotion_editor_spellcheck";

const FONT_SIZE_PX: Record<EditorFontSize, string> = {
  small: "14px",
  default: "15.5px",
  large: "17px",
};

export interface EditorPrefs {
  fontSize: EditorFontSize;
  spellcheck: boolean;
}

function readStoredFontSize(): EditorFontSize {
  if (typeof localStorage === "undefined") return "default";
  const stored = localStorage.getItem(FONT_SIZE_KEY);
  return stored === "small" || stored === "default" || stored === "large" ? stored : "default";
}

function readStoredSpellcheck(): boolean {
  if (typeof localStorage === "undefined") return true;
  // Only an explicit "false" disables it: the default is on.
  return localStorage.getItem(SPELLCHECK_KEY) !== "false";
}

function applyFontSize(fontSize: EditorFontSize) {
  if (typeof document === "undefined") return;
  document.documentElement.style.setProperty("--editor-font-size", FONT_SIZE_PX[fontSize]);
}

const listeners = new Set<() => void>();

let current: EditorPrefs = {
  fontSize: readStoredFontSize(),
  spellcheck: readStoredSpellcheck(),
};

function emit() {
  for (const listener of listeners) listener();
}

function setFontSize(fontSize: EditorFontSize) {
  if (fontSize === current.fontSize) return;
  current = { ...current, fontSize };
  try {
    localStorage.setItem(FONT_SIZE_KEY, fontSize);
  } catch {
    // Persisting is best-effort; the live preference still applies.
  }
  applyFontSize(fontSize);
  emit();
}

function setSpellcheck(spellcheck: boolean) {
  if (spellcheck === current.spellcheck) return;
  current = { ...current, spellcheck };
  try {
    localStorage.setItem(SPELLCHECK_KEY, spellcheck ? "true" : "false");
  } catch {
    // Persisting is best-effort; the live preference still applies.
  }
  emit();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function getSnapshot(): EditorPrefs {
  return current;
}

const SERVER_SNAPSHOT: EditorPrefs = { fontSize: "default", spellcheck: true };

function getServerSnapshot(): EditorPrefs {
  return SERVER_SNAPSHOT;
}

// The editor CSS reads the variable, so apply it before any editor mounts.
applyFontSize(current.fontSize);

/** useEditorPrefs exposes the body-font and spell-check preferences. */
export function useEditorPrefs(): {
  fontSize: EditorFontSize;
  setFontSize: (value: EditorFontSize) => void;
  spellcheck: boolean;
  setSpellcheck: (value: boolean) => void;
} {
  const prefs = useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);
  return {
    fontSize: prefs.fontSize,
    setFontSize,
    spellcheck: prefs.spellcheck,
    setSpellcheck,
  };
}
