import React, { useMemo, useState } from "react";
import { CalendarDays, ChevronLeft, ChevronRight, Plus } from "lucide-react";
import type { DatabaseRow } from "../../../lib/api";
import {
  dateKeyOf,
  formatDateKey,
  formatMonthLabel,
  localDateKey,
  parseRowProperties,
  type ViewRendererProps,
} from "./viewUtils";

const WEEKDAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
const MAX_VISIBLE_ROWS = 3;

interface CalendarCursor {
  year: number;
  month: number;
}

/** CalendarView lays the view's rows over a Monday-first month grid. */
export function CalendarView({
  view,
  rows,
  columns,
  totalRowCount,
  onOpenRow,
  onUpdateView,
  onCreateRow,
}: ViewRendererProps) {
  const dateColumns = useMemo(
    () => columns.filter((column) => column.type === "date"),
    [columns],
  );
  const dateColumn = useMemo(
    () => columns.find((column) => column.id === view.dateColumnId && column.type === "date"),
    [columns, view.dateColumnId],
  );
  const [cursor, setCursor] = useState<CalendarCursor>(() => {
    const today = new Date();
    return { year: today.getFullYear(), month: today.getMonth() };
  });
  const [expandedDay, setExpandedDay] = useState<string | null>(null);

  const grouped = useMemo(() => {
    const byDate = new Map<string, DatabaseRow[]>();
    const undated: DatabaseRow[] = [];
    if (!dateColumn) return { byDate, undated };
    for (const row of rows) {
      const key = dateKeyOf(parseRowProperties(row)[dateColumn.id]);
      if (!key) {
        undated.push(row);
        continue;
      }
      const bucket = byDate.get(key);
      if (bucket) bucket.push(row);
      else byDate.set(key, [row]);
    }
    return { byDate, undated };
  }, [rows, dateColumn]);

  const cells = useMemo(() => {
    const first = new Date(cursor.year, cursor.month, 1);
    const leading = (first.getDay() + 6) % 7;
    const daysInMonth = new Date(cursor.year, cursor.month + 1, 0).getDate();
    const slots: (number | null)[] = Array.from({ length: leading }, () => null);
    for (let day = 1; day <= daysInMonth; day += 1) slots.push(day);
    while (slots.length % 7 !== 0) slots.push(null);
    const weeks: (number | null)[][] = [];
    for (let index = 0; index < slots.length; index += 7) {
      weeks.push(slots.slice(index, index + 7));
    }
    return weeks;
  }, [cursor]);

  const todayKey = localDateKey(new Date());

  if (!dateColumn) {
    return (
      <div className="rounded-[var(--radius-lg)] border border-dashed border-[var(--border-strong)] bg-[var(--background-subtle)] px-6 py-12 text-center">
        <CalendarDays className="mx-auto h-6 w-6 text-[var(--muted-faint)]" />
        <div className="mt-3 text-[13px] font-medium text-[var(--foreground)]">
          {dateColumns.length > 0
            ? "Choose the date property this calendar shows"
            : "Add a Date property to place records on a calendar"}
        </div>
        <div className="mx-auto mt-1 max-w-sm text-[11.5px] leading-relaxed text-[var(--muted)]">
          {dateColumns.length > 0
            ? "Records are placed by that date; records without one stay in the No date panel."
            : "Use the Property menu above to create a Date property, then choose it here."}
        </div>
        {dateColumns.length > 0 && (
          <div className="mx-auto mt-4 w-64">
            <select
              value=""
              onChange={(event) => {
                const value = event.target.value;
                if (value) onUpdateView({ dateColumnId: value });
              }}
              className="w-full cursor-pointer rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1.5 text-[12px] outline-none focus:border-[var(--accent)]"
            >
              <option value="">Choose a property…</option>
              {dateColumns.map((column) => (
                <option key={column.id} value={column.id}>
                  {column.name}
                </option>
              ))}
            </select>
          </div>
        )}
      </div>
    );
  }

  const moveMonth = (delta: number) => {
    const next = new Date(cursor.year, cursor.month + delta, 1);
    setCursor({ year: next.getFullYear(), month: next.getMonth() });
    setExpandedDay(null);
  };

  const goToToday = () => {
    const today = new Date();
    setCursor({ year: today.getFullYear(), month: today.getMonth() });
    setExpandedDay(null);
  };

  const addRowOn = (dayKey: string) => {
    onCreateRow({ [dateColumn.id]: dayKey });
  };

  const emptyMessage =
    totalRowCount === 0
      ? "No records yet. Click any day to add one."
      : rows.length === 0
        ? "No records match the current filters."
        : null;

  return (
    <div className="flex flex-col gap-3 lg:flex-row">
      <div className="min-w-0 flex-1">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-1">
            <button
              type="button"
              onClick={() => moveMonth(-1)}
              aria-label="Previous month"
              className="rounded-[var(--radius-sm)] border border-[var(--border)] p-1 text-[var(--muted)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--foreground)]"
            >
              <ChevronLeft className="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              onClick={goToToday}
              className="rounded-[var(--radius-sm)] border border-[var(--border)] px-2 py-1 text-[11.5px] font-medium text-[var(--foreground-soft)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--foreground)]"
            >
              Today
            </button>
            <button
              type="button"
              onClick={() => moveMonth(1)}
              aria-label="Next month"
              className="rounded-[var(--radius-sm)] border border-[var(--border)] p-1 text-[var(--muted)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--foreground)]"
            >
              <ChevronRight className="h-3.5 w-3.5" />
            </button>
            <span className="ml-2 text-[13px] font-semibold text-[var(--foreground)]">
              {formatMonthLabel(cursor.year, cursor.month)}
            </span>
          </div>
          <label className="flex items-center gap-1.5 text-[11.5px] text-[var(--muted)]">
            <span>Date property</span>
            <select
              value={dateColumn.id}
              onChange={(event) => onUpdateView({ dateColumnId: event.target.value })}
              className="cursor-pointer rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1.5 py-1 text-[11.5px] text-[var(--foreground-soft)] outline-none focus:border-[var(--accent)]"
            >
              {dateColumns.map((column) => (
                <option key={column.id} value={column.id}>
                  {column.name}
                </option>
              ))}
            </select>
          </label>
        </div>

        {emptyMessage && (
          <div className="mb-2 rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--background-subtle)] px-2.5 py-1.5 text-[11.5px] text-[var(--muted)]">
            {emptyMessage}
          </div>
        )}

        <div className="overflow-hidden rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--background)]">
          <div className="grid grid-cols-7 border-b border-[var(--border)] bg-[var(--background-subtle)]">
            {WEEKDAYS.map((label) => (
              <div
                key={label}
                className="px-2 py-1.5 text-[10px] font-medium uppercase tracking-[0.05em] text-[var(--muted)]"
              >
                {label}
              </div>
            ))}
          </div>
          {cells.map((week, weekIndex) => (
            <div
              key={weekIndex}
              className="grid grid-cols-7 border-b border-[var(--border)] last:border-b-0"
            >
              {week.map((day, dayIndex) => {
                if (day == null) {
                  return (
                    <div
                      key={`blank-${dayIndex}`}
                      className="min-h-[104px] border-r border-[var(--border)] bg-[var(--background-subtle)]/40 last:border-r-0"
                    />
                  );
                }
                const dayKey = formatDateKey(cursor.year, cursor.month + 1, day);
                const dayRows = grouped.byDate.get(dayKey) ?? [];
                const expanded = expandedDay === dayKey;
                const shown = expanded ? dayRows : dayRows.slice(0, MAX_VISIBLE_ROWS);
                const isToday = dayKey === todayKey;
                return (
                  <div
                    key={dayKey}
                    role="button"
                    tabIndex={0}
                    title={`Add a record on ${dayKey}`}
                    onClick={() => addRowOn(dayKey)}
                    onKeyDown={(event) => {
                      if (event.target !== event.currentTarget) return;
                      if (event.key === "Enter" || event.key === " ") {
                        event.preventDefault();
                        addRowOn(dayKey);
                      }
                    }}
                    className="group/day min-h-[104px] cursor-pointer border-r border-[var(--border)] p-1 text-left align-top transition-colors last:border-r-0 hover:bg-[var(--background-subtle)] focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-[var(--accent)]"
                  >
                    <div className="mb-1 flex items-center justify-between">
                      <span
                        className={`flex h-5 w-5 items-center justify-center rounded-full text-[10.5px] tabular-nums ${
                          isToday
                            ? "bg-[var(--accent)] font-semibold text-[var(--accent-contrast)]"
                            : "text-[var(--muted)]"
                        }`}
                      >
                        {day}
                      </span>
                      <Plus className="h-3 w-3 text-[var(--muted-faint)] opacity-0 transition-opacity group-hover/day:opacity-100" />
                    </div>
                    <div className="space-y-1">
                      {shown.map((row) => (
                        <button
                          key={row.id}
                          type="button"
                          onClick={(event) => {
                            event.stopPropagation();
                            onOpenRow(row.id);
                          }}
                          title={row.title || "Untitled"}
                          className="flex w-full items-center gap-1 truncate rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1.5 py-0.5 text-left text-[10.5px] text-[var(--foreground-soft)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--foreground)]"
                        >
                          <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-[var(--accent)]" />
                          <span className="truncate">{row.title || "Untitled"}</span>
                        </button>
                      ))}
                      {dayRows.length > MAX_VISIBLE_ROWS && (
                        <button
                          type="button"
                          onClick={(event) => {
                            event.stopPropagation();
                            setExpandedDay(expanded ? null : dayKey);
                          }}
                          className="px-1 text-[10px] font-medium text-[var(--muted)] transition-colors hover:text-[var(--foreground)]"
                        >
                          {expanded ? "Show less" : `+${dayRows.length - MAX_VISIBLE_ROWS} more`}
                        </button>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          ))}
        </div>
      </div>

      <aside className="w-full shrink-0 lg:w-60">
        <div className="rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--background)]">
          <div className="flex items-center justify-between border-b border-[var(--border)] px-2.5 py-2">
            <span className="text-[12px] font-medium text-[var(--foreground)]">No date</span>
            <span className="rounded-full bg-[var(--background-subtle)] px-1.5 py-px text-[10px] tabular-nums text-[var(--muted)]">
              {grouped.undated.length}
            </span>
          </div>
          <div className="max-h-[440px] overflow-y-auto p-1.5">
            {grouped.undated.length === 0 ? (
              <div className="px-1.5 py-3 text-[11px] text-[var(--muted-faint)]">
                Every visible record has a date.
              </div>
            ) : (
              grouped.undated.map((row) => (
                <button
                  key={row.id}
                  type="button"
                  onClick={() => onOpenRow(row.id)}
                  title={row.title || "Untitled"}
                  className="block w-full truncate rounded-[var(--radius-sm)] px-1.5 py-1 text-left text-[11.5px] text-[var(--foreground-soft)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
                >
                  {row.title || "Untitled"}
                </button>
              ))
            )}
          </div>
        </div>
      </aside>
    </div>
  );
}
