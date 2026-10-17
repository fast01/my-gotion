import React, { useState } from "react";
import type { ColumnDef } from "../../mygo";

interface PropertyCellProps {
  column: ColumnDef;
  value: unknown;
  onChange: (newValue: unknown) => void;
}

const SELECT_COLORS: Record<string, string> = {
  blue: "bg-blue-100 text-blue-800 dark:bg-blue-900/40 dark:text-blue-300",
  green: "bg-emerald-100 text-emerald-800 dark:bg-emerald-900/40 dark:text-emerald-300",
  amber: "bg-amber-100 text-amber-800 dark:bg-amber-900/40 dark:text-amber-300",
  red: "bg-rose-100 text-rose-800 dark:bg-rose-900/40 dark:text-rose-300",
  purple: "bg-purple-100 text-purple-800 dark:bg-purple-900/40 dark:text-purple-300",
  default: "bg-gray-100 text-gray-800 dark:bg-gray-800 dark:text-gray-300",
};

export function PropertyCell({ column, value, onChange }: PropertyCellProps) {
  const [isEditing, setIsEditing] = useState(false);
  const [localText, setLocalText] = useState(() => (value != null ? String(value) : ""));

  switch (column.type) {
    case "checkbox":
      return (
        <div className="flex items-center justify-center py-1">
          <input
            type="checkbox"
            checked={Boolean(value)}
            onChange={(e) => onChange(e.target.checked)}
            className="w-4 h-4 rounded border-[var(--border)] accent-[var(--accent)] cursor-pointer"
          />
        </div>
      );

    case "number":
      if (isEditing) {
        return (
          <input
            type="number"
            autoFocus
            value={localText}
            onChange={(e) => setLocalText(e.target.value)}
            onBlur={() => {
              setIsEditing(false);
              const num = parseFloat(localText);
              onChange(Number.isNaN(num) ? null : num);
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                setIsEditing(false);
                const num = parseFloat(localText);
                onChange(Number.isNaN(num) ? null : num);
              }
            }}
            className="w-full bg-[var(--background)] px-1.5 py-0.5 border border-[var(--accent)] rounded text-xs outline-none font-mono"
          />
        );
      }
      return (
        <div
          onClick={() => {
            setLocalText(value != null ? String(value) : "");
            setIsEditing(true);
          }}
          className="w-full h-full min-h-[22px] px-1.5 py-0.5 text-xs font-mono cursor-pointer hover:bg-black/5 dark:hover:bg-white/5 rounded truncate"
        >
          {value != null ? String(value) : <span className="text-[var(--muted)]/40">&mdash;</span>}
        </div>
      );

    case "date":
      return (
        <input
          type="date"
          value={value != null ? String(value) : ""}
          onChange={(e) => onChange(e.target.value)}
          className="bg-transparent border-none text-xs text-[var(--foreground)] outline-none cursor-pointer w-full"
        />
      );

    case "select": {
      const selectedOption = column.options?.find((opt) => opt.id === value || opt.name === value);
      const colorClass = (selectedOption && SELECT_COLORS[selectedOption.color]) || SELECT_COLORS.default;

      return (
        <select
          value={value != null ? String(value) : ""}
          onChange={(e) => onChange(e.target.value)}
          className={`text-xs px-2 py-0.5 rounded-md border-none outline-none cursor-pointer font-medium ${colorClass}`}
        >
          <option value="" className="bg-[var(--card)] text-[var(--foreground)]">
            None
          </option>
          {column.options?.map((opt) => (
            <option key={opt.id} value={opt.id} className="bg-[var(--card)] text-[var(--foreground)]">
              {opt.name}
            </option>
          ))}
        </select>
      );
    }

    case "text":
    default:
      if (isEditing) {
        return (
          <input
            type="text"
            autoFocus
            value={localText}
            onChange={(e) => setLocalText(e.target.value)}
            onBlur={() => {
              setIsEditing(false);
              onChange(localText);
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                setIsEditing(false);
                onChange(localText);
              }
            }}
            className="w-full bg-[var(--background)] px-1.5 py-0.5 border border-[var(--accent)] rounded text-xs outline-none"
          />
        );
      }
      return (
        <div
          onClick={() => {
            setLocalText(value != null ? String(value) : "");
            setIsEditing(true);
          }}
          className="w-full h-full min-h-[22px] px-1.5 py-0.5 text-xs cursor-pointer hover:bg-black/5 dark:hover:bg-white/5 rounded truncate"
        >
          {value != null && String(value).trim() !== "" ? (
            String(value)
          ) : (
            <span className="text-[var(--muted)]/40">&mdash;</span>
          )}
        </div>
      );
  }
}
