import React, { useState, useRef, useEffect } from "react";
import type { ColumnDef } from "../../lib/api";

interface PropertyCellProps {
  column: ColumnDef;
  value: unknown;
  onChange: (newValue: unknown) => void;
}

interface PillTone {
  backgroundColor: string;
  color: string;
}

const SELECT_COLORS: Record<string, PillTone> = {
  blue: { backgroundColor: "rgba(35,131,226,0.12)", color: "#1a5fa8" },
  green: { backgroundColor: "rgba(26,158,95,0.13)", color: "#0f6b40" },
  amber: { backgroundColor: "rgba(204,139,30,0.16)", color: "#8a5a00" },
  red: { backgroundColor: "rgba(212,67,51,0.12)", color: "#a52c1e" },
  purple: { backgroundColor: "rgba(139,92,246,0.14)", color: "#5b31b8" },
  default: { backgroundColor: "rgba(135,131,120,0.14)", color: "var(--foreground-soft)" },
};

const DARK_PILL_TONE: Record<string, PillTone> = {
  blue: { backgroundColor: "rgba(74,158,255,0.18)", color: "#9dc9ff" },
  green: { backgroundColor: "rgba(61,214,140,0.16)", color: "#7ee7b0" },
  amber: { backgroundColor: "rgba(224,168,60,0.18)", color: "#ecc36a" },
  red: { backgroundColor: "rgba(242,112,92,0.18)", color: "#ff9d8c" },
  purple: { backgroundColor: "rgba(167,139,250,0.2)", color: "#c4b1ff" },
  default: { backgroundColor: "rgba(255,255,255,0.08)", color: "var(--foreground-soft)" },
};
const EMPTY = <span className="text-[var(--muted-faint)]/60">—</span>;

export function PropertyCell({ column, value, onChange }: PropertyCellProps) {
  const [isEditing, setIsEditing] = useState(false);
  const [localText, setLocalText] = useState(() => (value != null ? String(value) : ""));
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (isEditing) inputRef.current?.select();
  }, [isEditing]);

  const beginEdit = () => {
    setLocalText(value != null ? String(value) : "");
    setIsEditing(true);
  };

  const commitNumber = () => {
    setIsEditing(false);
    const num = parseFloat(localText);
    onChange(Number.isNaN(num) ? null : num);
  };

  const commitText = () => {
    setIsEditing(false);
    onChange(localText);
  };

  if (column.type === "checkbox") {
    return (
      <label className="flex h-full cursor-pointer items-center justify-center py-1">
        <input
          type="checkbox"
          checked={Boolean(value)}
          onChange={(e) => onChange(e.target.checked)}
          className="h-3.5 w-3.5 cursor-pointer rounded-[3px] accent-[var(--accent)]"
        />
      </label>
    );
  }

  if (column.type === "date") {
    return (
      <input
        type="date"
        value={value != null ? String(value) : ""}
        onChange={(e) => onChange(e.target.value)}
        className="w-full cursor-pointer border-none bg-transparent text-[12px] text-[var(--foreground)] outline-none"
      />
    );
  }

  if (column.type === "select") {
    const selected = column.options?.find((opt) => opt.id === value || opt.name === value);
    return (
      <SelectPill
        options={column.options ?? []}
        selected={selected}
        onChange={(next) => onChange(next)}
      />
    );
  }

  const numeric = column.type === "number";

  if (isEditing) {
    return (
      <input
        ref={inputRef}
        type={numeric ? "number" : "text"}
        autoFocus
        value={localText}
        onChange={(e) => setLocalText(e.target.value)}
        onBlur={numeric ? commitNumber : commitText}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            if (numeric) commitNumber();
            else commitText();
          }
          if (e.key === "Escape") {
            setLocalText(value != null ? String(value) : "");
            setIsEditing(false);
          }
        }}
        className={`w-full rounded-[var(--radius-sm)] border border-[var(--accent)] bg-[var(--background)] px-1.5 py-[2px] text-[12px] outline-none ${
          numeric ? "font-mono tabular-nums" : ""
        }`}
      />
    );
  }

  const display = value != null ? String(value) : "";

  return (
    <button
      type="button"
      onClick={beginEdit}
      className={`flex h-[22px] w-full min-w-0 items-center truncate rounded-[var(--radius-sm)] px-1.5 text-left text-[12px] transition-colors hover:bg-black/[0.04] dark:hover:bg-white/[0.06] ${
        numeric ? "font-mono tabular-nums" : ""
      }`}
    >
      {display.trim() !== "" ? <span className="truncate">{display}</span> : EMPTY}
    </button>
  );
}

function SelectPill({
  options,
  selected,
  onChange,
}: {
  options: { id: string; name: string; color: string }[];
  selected?: { id: string; name: string; color: string };
  onChange: (next: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const isDark = document.documentElement.classList.contains("dark");
  const palette = isDark ? DARK_PILL_TONE : SELECT_COLORS;
  const tone = (selected && palette[selected.color]) || palette.default;

  return (
    <div className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        style={selected ? tone : undefined}
        className={`flex h-[22px] max-w-full items-center truncate rounded-full px-2 text-[11.5px] font-medium transition-colors ${
          selected ? "" : "text-[var(--muted-faint)] hover:bg-black/[0.04] dark:hover:bg-white/[0.06]"
        }`}
      >
        <span className="truncate">{selected ? selected.name : "—"}</span>
      </button>

      {open && (
        <>
          <div className="fixed inset-0 z-20" onClick={() => setOpen(false)} />
          <div className="absolute left-0 top-6 z-30 w-40 rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--elevated)] p-1 shadow-[var(--shadow-md)]">
            <button
              type="button"
              onClick={() => {
                onChange("");
                setOpen(false);
              }}
              className="flex w-full items-center rounded-[var(--radius-sm)] px-1.5 py-1 text-left text-[11.5px] text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)]"
            >
              Clear
            </button>
            {options.map((opt) => (
              <button
                key={opt.id}
                type="button"
                onClick={() => {
                  onChange(opt.id);
                  setOpen(false);
                }}
                className="flex w-full items-center rounded-[var(--radius-sm)] px-1 py-1 text-left transition-colors hover:bg-[var(--sidebar-hover)]"
              >
                <span
                  style={palette[opt.color] ?? palette.default}
                  className="truncate rounded-full px-2 py-[1px] text-[11.5px] font-medium"
                >
                  {opt.name}
                </span>
              </button>
            ))}
          </div>
        </>
      )}
    </div>
  );
}
