import React, { memo, useEffect, useMemo, useRef, useState } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { Check, Image as ImageIcon, LayoutGrid } from "lucide-react";
import type { ColumnDef, DatabaseRow } from "../../../lib/api";
import {
  OPTION_DOT_COLORS,
  badgeColumns,
  coverGradient,
  coverImageUrl,
  parseRowProperties,
  propertyText,
  selectOptionFor,
  type ViewRendererProps,
} from "./viewUtils";

const CARD_HEIGHT = 188;
const CARD_GAP = 12;
const MIN_CARD_WIDTH = 220;

/** GalleryView renders the view's rows as cover cards in a virtualized grid. */
export function GalleryView({
  view,
  rows,
  totalRowCount,
  columns,
  onOpenRow,
  onUpdateView,
}: ViewRendererProps) {
  const textColumns = useMemo(
    () => columns.filter((column) => column.type === "text"),
    [columns],
  );
  const coverColumn = useMemo(
    () => columns.find((column) => column.id === view.coverColumnId && column.type === "text"),
    [columns, view.coverColumnId],
  );
  const badges = useMemo(() => badgeColumns(view, columns), [view, columns]);
  const selectedBadgeIds = useMemo(() => {
    if (view.visibleColumns && view.visibleColumns.length > 0) {
      return view.visibleColumns
        .filter((columnId) => columns.some((column) => column.id === columnId))
        .slice(0, 3);
    }
    return badges.map((column) => column.id);
  }, [view.visibleColumns, badges, columns]);

  const [propertiesOpen, setPropertiesOpen] = useState(false);
  const scrollRef = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);
  const hasRows = rows.length > 0;
  useEffect(() => {
    const element = scrollRef.current;
    if (!element) return;
    const observer = new ResizeObserver((entries) => {
      const entry = entries[0];
      if (entry) setWidth(entry.contentRect.width);
    });
    observer.observe(element);
    setWidth(element.getBoundingClientRect().width);
    return () => observer.disconnect();
  }, [hasRows]);

  const columnCount = Math.max(
    1,
    Math.floor((width + CARD_GAP) / (MIN_CARD_WIDTH + CARD_GAP)),
  );
  const rowCount = Math.ceil(rows.length / columnCount);
  const virtualizer = useVirtualizer({
    count: rowCount,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => CARD_HEIGHT + CARD_GAP,
    overscan: 3,
  });

  const toggleBadge = (columnId: string) => {
    const selected = new Set(selectedBadgeIds);
    if (selected.has(columnId)) {
      selected.delete(columnId);
    } else {
      if (selected.size >= 3) return;
      selected.add(columnId);
    }
    const next = columns
      .map((column) => column.id)
      .filter((id) => selected.has(id));
    onUpdateView({ visibleColumns: next.length > 0 ? next : undefined });
  };

  const emptyMessage =
    totalRowCount === 0
      ? { title: "No records yet", detail: "Add your first row to fill this gallery." }
      : rows.length === 0
        ? { title: "No records match", detail: "Adjust the search or the filters above." }
        : null;

  return (
    <div>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-[11.5px] text-[var(--muted)]">
          <LayoutGrid className="h-3.5 w-3.5" />
          <span>{rows.length} cards</span>
        </div>
        <div className="flex items-center gap-2">
          <label className="flex items-center gap-1.5 text-[11.5px] text-[var(--muted)]">
            <span>Cover</span>
            <select
              value={coverColumn?.id ?? ""}
              onChange={(event) =>
                onUpdateView({ coverColumnId: event.target.value || undefined })
              }
              className="cursor-pointer rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1.5 py-1 text-[11.5px] text-[var(--foreground-soft)] outline-none focus:border-[var(--accent)]"
            >
              <option value="">None</option>
              {textColumns.map((column) => (
                <option key={column.id} value={column.id}>
                  {column.name}
                </option>
              ))}
            </select>
          </label>

          <div className="relative">
            <button
              type="button"
              onClick={() => setPropertiesOpen((open) => !open)}
              className="rounded-[var(--radius-sm)] border border-[var(--border)] px-2 py-1 text-[11.5px] font-medium text-[var(--foreground-soft)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--foreground)]"
            >
              Properties · {badges.length}
            </button>
            {propertiesOpen && (
              <>
                <div className="fixed inset-0 z-20" onClick={() => setPropertiesOpen(false)} />
                <div className="absolute right-0 top-8 z-30 w-56 rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--elevated)] p-1 text-[12px] shadow-[var(--shadow-lg)]">
                  <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-[0.05em] text-[var(--muted-faint)]">
                    Card properties · max 3
                  </div>
                  {columns.map((column) => {
                    const checked = selectedBadgeIds.includes(column.id);
                    const disabled = !checked && selectedBadgeIds.length >= 3;
                    return (
                      <button
                        key={column.id}
                        type="button"
                        disabled={disabled}
                        onClick={() => toggleBadge(column.id)}
                        className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1 text-left text-[11.5px] text-[var(--foreground-soft)] enabled:hover:bg-[var(--sidebar-hover)] enabled:hover:text-[var(--foreground)] disabled:cursor-default disabled:opacity-40"
                      >
                        <span className="flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-[3px] border border-[var(--border-strong)]">
                          {checked && <Check className="h-2.5 w-2.5 text-[var(--accent)]" />}
                        </span>
                        <span className="truncate">{column.name}</span>
                      </button>
                    );
                  })}
                </div>
              </>
            )}
          </div>
        </div>
      </div>

      {emptyMessage ? (
        <div className="rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--background)] px-3 py-12 text-center">
          <div className="text-[12.5px] font-medium text-[var(--foreground-soft)]">
            {emptyMessage.title}
          </div>
          <div className="mt-1 text-[11.5px] text-[var(--muted)]">{emptyMessage.detail}</div>
        </div>
      ) : (
        <div ref={scrollRef} className="max-h-[70vh] overflow-y-auto pr-1">
          <div
            style={{ height: virtualizer.getTotalSize(), position: "relative" }}
          >
            {virtualizer.getVirtualItems().map((virtualRow) => {
              const start = virtualRow.index * columnCount;
              const cardRows = rows.slice(start, start + columnCount);
              return (
                <div
                  key={virtualRow.key}
                  style={{
                    position: "absolute",
                    top: 0,
                    left: 0,
                    width: "100%",
                    transform: `translateY(${virtualRow.start}px)`,
                  }}
                >
                  <div
                    className="grid gap-3"
                    style={{
                      gridTemplateColumns: `repeat(${columnCount}, minmax(0, 1fr))`,
                      height: CARD_HEIGHT,
                    }}
                  >
                    {cardRows.map((row) => (
                      <GalleryCard
                        key={row.id}
                        row={row}
                        coverColumn={coverColumn}
                        badges={badges}
                        onOpenRow={onOpenRow}
                      />
                    ))}
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}
    </div>
  );
}

const GalleryCard = memo(function GalleryCard({
  row,
  coverColumn,
  badges,
  onOpenRow,
}: {
  row: DatabaseRow;
  coverColumn: ColumnDef | undefined;
  badges: ColumnDef[];
  onOpenRow: (rowId: string) => void;
}) {
  const properties = parseRowProperties(row);
  const cover = coverColumn ? coverImageUrl(properties[coverColumn.id]) : null;
  const [imageFailed, setImageFailed] = useState(false);

  useEffect(() => {
    setImageFailed(false);
  }, [cover]);

  const showImage = Boolean(cover) && !imageFailed;

  return (
    <article
      className="group/gallery flex flex-col overflow-hidden rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--background)] transition-shadow hover:shadow-[var(--shadow-md)]"
      style={{ height: CARD_HEIGHT }}
    >
      <button
        type="button"
        onClick={() => onOpenRow(row.id)}
        aria-label={`Open ${row.title || "Untitled"}`}
        className="relative block h-[92px] w-full shrink-0 overflow-hidden text-left"
        style={showImage ? undefined : { background: coverGradient(row.id) }}
      >
        {showImage && cover ? (
          <img
            src={cover}
            alt=""
            loading="lazy"
            onError={() => setImageFailed(true)}
            className="h-full w-full object-cover"
          />
        ) : (
          <span className="flex h-full w-full items-center justify-center">
            <ImageIcon className="h-4 w-4 text-[var(--foreground)] opacity-25" />
          </span>
        )}
      </button>

      <button
        type="button"
        onClick={() => onOpenRow(row.id)}
        className="block w-full px-2.5 pb-1 pt-1.5 text-left"
      >
        <span className="line-clamp-2 text-[12.5px] font-medium leading-snug text-[var(--foreground)]">
          {row.title || "Untitled"}
        </span>
      </button>

      <div className="mt-0.5 flex min-h-0 flex-wrap content-start gap-1 overflow-hidden px-2.5 pb-2">
        {badges.map((column) => {
          const value = properties[column.id];
          const text = propertyText(column, value);
          if (text === "") return null;
          const option =
            column.type === "select" ? selectOptionFor(column, value) : undefined;
          return (
            <span
              key={column.id}
              title={`${column.name}: ${text}`}
              className="flex max-w-full items-center gap-1 truncate rounded-full bg-[var(--background-subtle)] px-1.5 py-px text-[10px] text-[var(--foreground-soft)]"
            >
              {option && (
                <span
                  className="h-1.5 w-1.5 shrink-0 rounded-full"
                  style={{
                    backgroundColor:
                      OPTION_DOT_COLORS[option.color] ?? OPTION_DOT_COLORS.default!,
                  }}
                />
              )}
              <span className="truncate">{text}</span>
            </span>
          );
        })}
      </div>
    </article>
  );
});
