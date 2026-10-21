import React, { memo, useMemo, useState } from "react";
import {
  DndContext,
  DragOverlay,
  KeyboardSensor,
  PointerSensor,
  pointerWithin,
  rectIntersection,
  useDroppable,
  useSensor,
  useSensors,
  type CollisionDetection,
  type DragEndEvent,
  type DragStartEvent,
  type UniqueIdentifier,
} from "@dnd-kit/core";
import {
  SortableContext,
  arrayMove,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { GripVertical, Kanban } from "lucide-react";
import type { ColumnDef, DatabaseRow } from "../../../lib/api";
import {
  OPTION_DOT_COLORS,
  fractionalSortOrder,
  parseRowProperties,
  propertyText,
  selectOptionFor,
  badgeColumns,
  type ViewRendererProps,
} from "./viewUtils";

interface KanbanGroup {
  key: string;
  optionId: string | null;
  name: string;
  color: string;
  rows: DatabaseRow[];
}

const NO_STATUS_KEY = "__no_status__";
const COLUMN_PREFIX = "kanban-column:";

/**
 * boardCollisionDetection prefers the card under the pointer and falls back to
 * the column body, so both cross-column drops and within-column sorting land.
 */
const boardCollisionDetection: CollisionDetection = (args) => {
  const pointerCollisions = pointerWithin(args);
  if (pointerCollisions.length > 0) {
    const card = pointerCollisions.find(
      (collision) => !String(collision.id).startsWith(COLUMN_PREFIX),
    );
    return card ? [card] : pointerCollisions;
  }
  return rectIntersection(args);
};

/** KanbanView groups the view's rows by a select property and writes drag drops. */
export function KanbanView({
  view,
  rows,
  columns,
  totalRowCount,
  onOpenRow,
  onUpdateView,
  onMoveRow,
  onReorderRow,
}: ViewRendererProps) {
  const selectColumns = useMemo(
    () => columns.filter((column) => column.type === "select"),
    [columns],
  );
  const groupColumn = useMemo(
    () =>
      columns.find(
        (column) => column.id === view.groupByColumnId && column.type === "select",
      ),
    [columns, view.groupByColumnId],
  );
  const badges = useMemo(
    () =>
      badgeColumns(view, columns).filter(
        (column) => column.id !== groupColumn?.id && column.type !== "text",
      ),
    [view, columns, groupColumn?.id],
  );

  const groups = useMemo<KanbanGroup[]>(() => {
    if (!groupColumn) return [];
    const optionGroups: KanbanGroup[] = (groupColumn.options ?? []).map((option) => ({
      key: option.id,
      optionId: option.id,
      name: option.name,
      color: option.color,
      rows: [],
    }));
    const byOptionId = new Map(optionGroups.map((group) => [group.optionId!, group]));
    const noStatus: KanbanGroup = {
      key: NO_STATUS_KEY,
      optionId: null,
      name: "No status",
      color: "default",
      rows: [],
    };
    for (const row of rows) {
      const raw = parseRowProperties(row)[groupColumn.id];
      const option = selectOptionFor(groupColumn, raw);
      const target = option ? byOptionId.get(option.id) : undefined;
      (target ?? noStatus).rows.push(row);
    }
    return [...optionGroups, noStatus];
  }, [groupColumn, rows]);

  const rowGroupKeys = useMemo(() => {
    const map = new Map<string, string>();
    for (const group of groups) {
      for (const row of group.rows) map.set(row.id, group.key);
    }
    return map;
  }, [groups]);

  const rowById = useMemo(() => {
    const map = new Map<string, DatabaseRow>();
    for (const row of rows) map.set(row.id, row);
    return map;
  }, [rows]);

  const [activeId, setActiveId] = useState<UniqueIdentifier | null>(null);
  const activeRow = activeId ? rowById.get(String(activeId)) : undefined;

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const resolveGroupKey = (overId: string): string | undefined => {
    if (overId.startsWith(COLUMN_PREFIX)) return overId.slice(COLUMN_PREFIX.length);
    return rowGroupKeys.get(overId);
  };

  const handleDragStart = (event: DragStartEvent) => setActiveId(event.active.id);
  const handleDragCancel = () => setActiveId(null);

  const handleDragEnd = (event: DragEndEvent) => {
    setActiveId(null);
    const { active, over } = event;
    if (!over || !groupColumn) return;
    const activeRowId = String(active.id);
    const overId = String(over.id);
    const sourceKey = rowGroupKeys.get(activeRowId);
    const targetKey = resolveGroupKey(overId);
    if (!sourceKey || !targetKey) return;
    const dragged = rowById.get(activeRowId);
    if (!dragged) return;

    if (sourceKey !== targetKey) {
      const target = groups.find((group) => group.key === targetKey);
      if (!target) return;
      onMoveRow(dragged, groupColumn.id, target.optionId ?? "");
      return;
    }

    if (overId.startsWith(COLUMN_PREFIX)) return;
    const group = groups.find((item) => item.key === sourceKey);
    if (!group) return;
    const oldIndex = group.rows.findIndex((row) => row.id === activeRowId);
    const newIndex = group.rows.findIndex((row) => row.id === overId);
    if (oldIndex < 0 || newIndex < 0 || oldIndex === newIndex) return;
    const reordered = arrayMove(group.rows, oldIndex, newIndex);
    const previous = reordered[newIndex - 1]?.sortOrder;
    const next = reordered[newIndex + 1]?.sortOrder;
    onReorderRow(activeRowId, fractionalSortOrder(previous, next));
  };

  if (!groupColumn) {
    return (
      <div className="rounded-[var(--radius-lg)] border border-dashed border-[var(--border-strong)] bg-[var(--background-subtle)] px-6 py-12 text-center">
        <Kanban className="mx-auto h-6 w-6 text-[var(--muted-faint)]" />
        <div className="mt-3 text-[13px] font-medium text-[var(--foreground)]">
          {selectColumns.length > 0
            ? "Group this board by a select property"
            : "Add a Select property to group cards"}
        </div>
        <div className="mx-auto mt-1 max-w-sm text-[11.5px] leading-relaxed text-[var(--muted)]">
          {selectColumns.length > 0
            ? "Pick the property whose options become the board's columns."
            : "Use the Property menu above to create a Select property, then choose it here."}
        </div>
        {selectColumns.length > 0 && (
          <div className="mx-auto mt-4 w-64">
            <select
              value=""
              onChange={(event) => {
                const value = event.target.value;
                if (value) onUpdateView({ groupByColumnId: value });
              }}
              className="w-full cursor-pointer rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1.5 text-[12px] outline-none focus:border-[var(--accent)]"
            >
              <option value="">Choose a property…</option>
              {selectColumns.map((column) => (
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

  return (
    <div>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-[11.5px] text-[var(--muted)]">
          <Kanban className="h-3.5 w-3.5" />
          <span>{rows.length} cards</span>
        </div>
        <label className="flex items-center gap-1.5 text-[11.5px] text-[var(--muted)]">
          <span>Group by</span>
          <select
            value={groupColumn.id}
            onChange={(event) => onUpdateView({ groupByColumnId: event.target.value })}
            className="cursor-pointer rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1.5 py-1 text-[11.5px] text-[var(--foreground-soft)] outline-none focus:border-[var(--accent)]"
          >
            {selectColumns.map((column) => (
              <option key={column.id} value={column.id}>
                {column.name}
              </option>
            ))}
          </select>
        </label>
      </div>

      {rows.length === 0 && (
        <div className="mb-2 rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--background-subtle)] px-2.5 py-1.5 text-[11.5px] text-[var(--muted)]">
          {totalRowCount === 0
            ? "No records yet. Add a record to see it on the board."
            : "No records match the current filters."}
        </div>
      )}

      <DndContext
        sensors={sensors}
        collisionDetection={boardCollisionDetection}
        onDragStart={handleDragStart}
        onDragCancel={handleDragCancel}
        onDragEnd={handleDragEnd}
      >
        <div className="flex items-start gap-3 overflow-x-auto pb-2">
          {groups.map((group) => (
            <KanbanColumn
              key={group.key}
              group={group}
              badges={badges}
              onOpenRow={onOpenRow}
            />
          ))}
        </div>

        <DragOverlay dropAnimation={null}>
          {activeRow ? (
            <div className="w-64 rounded-[var(--radius-md)] border border-[var(--border-strong)] bg-[var(--elevated)] px-2.5 py-2 text-[12.5px] font-medium text-[var(--foreground)] shadow-[var(--shadow-lg)]">
              <span className="line-clamp-2">{activeRow.title || "Untitled"}</span>
            </div>
          ) : null}
        </DragOverlay>
      </DndContext>
    </div>
  );
}

function KanbanColumn({
  group,
  badges,
  onOpenRow,
}: {
  group: KanbanGroup;
  badges: ColumnDef[];
  onOpenRow: (rowId: string) => void;
}) {
  const { setNodeRef, isOver } = useDroppable({
    id: `${COLUMN_PREFIX}${group.key}`,
  });

  return (
    <div className="flex w-[272px] shrink-0 flex-col rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--background-subtle)]">
      <div className="flex items-center gap-1.5 px-2.5 py-2">
        <span
          className="h-2 w-2 shrink-0 rounded-full"
          style={{ backgroundColor: OPTION_DOT_COLORS[group.color] ?? OPTION_DOT_COLORS.default! }}
        />
        <span className="min-w-0 flex-1 truncate text-[12px] font-medium text-[var(--foreground)]">
          {group.name}
        </span>
        <span className="shrink-0 rounded-full bg-[var(--background)] px-1.5 py-px text-[10px] tabular-nums text-[var(--muted)]">
          {group.rows.length}
        </span>
      </div>

      <div
        ref={setNodeRef}
        className={`flex min-h-[110px] flex-1 flex-col gap-2 rounded-b-[var(--radius-lg)] p-1.5 transition-colors ${
          isOver ? "bg-[var(--accent-soft)]" : ""
        }`}
      >
        <SortableContext
          items={group.rows.map((row) => row.id)}
          strategy={verticalListSortingStrategy}
        >
          {group.rows.map((row) => (
            <KanbanCard key={row.id} row={row} badges={badges} onOpenRow={onOpenRow} />
          ))}
        </SortableContext>
        {group.rows.length === 0 && (
          <div className="flex flex-1 items-center justify-center rounded-[var(--radius-md)] border border-dashed border-[var(--border)] px-2 py-5 text-center text-[11px] text-[var(--muted-faint)]">
            Drop a card here
          </div>
        )}
      </div>
    </div>
  );
}

const KanbanCard = memo(function KanbanCard({
  row,
  badges,
  onOpenRow,
}: {
  row: DatabaseRow;
  badges: ColumnDef[];
  onOpenRow: (rowId: string) => void;
}) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: row.id,
  });
  const properties = parseRowProperties(row);
  const badgeValues = badges
    .map((column) => ({ column, text: propertyText(column, properties[column.id]) }))
    .filter((badge) => badge.text !== "")
    .slice(0, 2);

  return (
    <div
      ref={setNodeRef}
      style={{
        transform: transform
          ? `translate3d(${Math.round(transform.x)}px, ${Math.round(transform.y)}px, 0)`
          : undefined,
        transition,
      }}
      className={`group/card relative rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--background)] shadow-[var(--shadow-sm)] ${
        isDragging ? "opacity-40" : ""
      }`}
    >
      <button
        type="button"
        onClick={() => onOpenRow(row.id)}
        className="block w-full px-2.5 pb-1.5 pt-2 text-left"
      >
        <span className="line-clamp-3 text-[12.5px] font-medium leading-snug text-[var(--foreground)]">
          {row.title || "Untitled"}
        </span>
      </button>
      {badgeValues.length > 0 && (
        <div className="flex flex-wrap gap-1 px-2.5 pb-2">
          {badgeValues.map(({ column, text }) => (
            <span
              key={column.id}
              title={`${column.name}: ${text}`}
              className="max-w-full truncate rounded-full bg-[var(--background-subtle)] px-1.5 py-px text-[10px] text-[var(--foreground-soft)]"
            >
              {text}
            </span>
          ))}
        </div>
      )}
      <button
        type="button"
        {...attributes}
        {...listeners}
        aria-label={`Drag ${row.title || "Untitled"}`}
        className="absolute right-1 top-1 cursor-grab touch-none rounded-[3px] p-0.5 text-[var(--muted-faint)] opacity-0 transition-opacity hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)] focus-visible:opacity-100 active:cursor-grabbing group-hover/card:opacity-100"
      >
        <GripVertical className="h-3.5 w-3.5" />
      </button>
    </div>
  );
});
