import type { ColumnFiltersState, SortingState } from "@tanstack/react-table";
import type {
  ColumnDef,
  DatabaseView,
  FilterOperator,
  ViewFilter,
  ViewSort,
  ViewType,
} from "../../lib/api";

/** The per-database localStorage key. UI state under this key never reaches Go. */
export const DATABASE_UI_STORAGE_PREFIX = "mygotion:db-ui:";

export const DEFAULT_TABLE_VIEW_ID = "default-view";

export const SUPPORTED_VIEW_TYPES: readonly ViewType[] = [
  "table",
  "kanban",
  "calendar",
  "gallery",
];

export const VIEW_TYPE_LABELS: Record<string, string> = {
  table: "Table",
  kanban: "Kanban",
  calendar: "Calendar",
  gallery: "Gallery",
};

const FILTER_OPERATORS: readonly FilterOperator[] = [
  "equals",
  "contains",
  "is_empty",
  "is_not_empty",
  "gt",
  "lt",
];

/** DatabaseUIState is device-local state: it is stored in localStorage only. */
export interface DatabaseUIState {
  activeViewId: string | null;
  search: string;
  /** Column widths in pixels, scoped by saved view ID. */
  columnWidths: Record<string, Record<string, number>>;
}

export function emptyDatabaseUIState(): DatabaseUIState {
  return { activeViewId: null, search: "", columnWidths: {} };
}

export function databaseUIStorageKey(databaseId: string): string {
  return `${DATABASE_UI_STORAGE_PREFIX}${databaseId}`;
}

/** defaultTableView returns the view the backend synthesizes before any save. */
export function defaultTableView(): DatabaseView {
  return {
    id: DEFAULT_TABLE_VIEW_ID,
    name: "Table",
    type: "table",
    filters: [],
    sorts: [],
  };
}

/** effectiveViews always exposes at least one view. */
export function effectiveViews(database: { views?: DatabaseView[] }): DatabaseView[] {
  if (database.views && database.views.length > 0) return database.views;
  return [defaultTableView()];
}

/** resolveActiveViewId prefers the stored view, then the default, then the first. */
export function resolveActiveViewId(
  views: DatabaseView[],
  defaultViewId: string | undefined,
  storedActiveViewId: string | null,
): string {
  if (storedActiveViewId && views.some((view) => view.id === storedActiveViewId)) {
    return storedActiveViewId;
  }
  if (defaultViewId && views.some((view) => view.id === defaultViewId)) return defaultViewId;
  return views[0]?.id ?? DEFAULT_TABLE_VIEW_ID;
}

function sanitizeWidths(value: unknown): Record<string, Record<string, number>> {
  if (typeof value !== "object" || value === null) return {};
  const widths: Record<string, Record<string, number>> = {};
  for (const [viewId, viewWidths] of Object.entries(value as Record<string, unknown>)) {
    if (typeof viewWidths !== "object" || viewWidths === null) continue;
    const entry: Record<string, number> = {};
    for (const [columnId, width] of Object.entries(viewWidths as Record<string, unknown>)) {
      if (typeof width === "number" && Number.isFinite(width) && width > 0) {
        entry[columnId] = Math.round(width);
      }
    }
    if (Object.keys(entry).length > 0) widths[viewId] = entry;
  }
  return widths;
}

/** loadDatabaseUIState reads and sanitizes the device-local state. */
export function loadDatabaseUIState(databaseId: string): DatabaseUIState {
  const empty = emptyDatabaseUIState();
  if (typeof window === "undefined") return empty;
  try {
    const raw = window.localStorage.getItem(databaseUIStorageKey(databaseId));
    if (!raw) return empty;
    const parsed = JSON.parse(raw) as unknown;
    if (typeof parsed !== "object" || parsed === null) return empty;
    const record = parsed as Record<string, unknown>;
    return {
      activeViewId: typeof record.activeViewId === "string" ? record.activeViewId : null,
      search: typeof record.search === "string" ? record.search : "",
      columnWidths: sanitizeWidths(record.columnWidths),
    };
  } catch {
    return empty;
  }
}

/** saveDatabaseUIState never lets storage failures break the editor. */
export function saveDatabaseUIState(databaseId: string, state: DatabaseUIState): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(databaseUIStorageKey(databaseId), JSON.stringify(state));
  } catch {
    // Quota or privacy-mode failures are non-fatal: the UI keeps working.
  }
}

export function isFilterOperator(value: unknown): value is FilterOperator {
  return typeof value === "string" && (FILTER_OPERATORS as readonly string[]).includes(value);
}

/** TableFilterValue is the richer filter value kept in TanStack's filter state. */
export interface TableFilterValue {
  operator: FilterOperator;
  value: string;
}

export function isTableFilterValue(value: unknown): value is TableFilterValue {
  if (typeof value !== "object" || value === null) return false;
  const record = value as Record<string, unknown>;
  return isFilterOperator(record.operator) && typeof record.value === "string";
}

/** defaultFilterOperator matches how the toolbar filter inputs behave. */
export function defaultFilterOperator(column: ColumnDef | undefined): FilterOperator {
  if (column && (column.type === "select" || column.type === "checkbox")) return "equals";
  return "contains";
}

export function readTableFilterValue(
  value: unknown,
  column: ColumnDef | undefined,
): TableFilterValue | undefined {
  if (isTableFilterValue(value)) return value;
  if (typeof value === "boolean") return { operator: "equals", value: value ? "true" : "false" };
  if (typeof value === "string" && value !== "") {
    return { operator: defaultFilterOperator(column), value };
  }
  return undefined;
}

export function filterValueIsActive(value: unknown): boolean {
  const filter = isTableFilterValue(value) ? value : undefined;
  if (!filter) return typeof value === "string" ? value.trim() !== "" : typeof value === "boolean";
  if (filter.operator === "is_empty" || filter.operator === "is_not_empty") return true;
  return filter.value.trim() !== "";
}

function isEmptyValue(raw: unknown): boolean {
  if (raw == null) return true;
  if (typeof raw === "string") return raw.trim() === "";
  if (Array.isArray(raw)) return raw.length === 0;
  return false;
}

function comparable(raw: unknown): { number: number | null; text: string } {
  if (typeof raw === "number" && Number.isFinite(raw)) {
    return { number: raw, text: String(raw) };
  }
  const text =
    typeof raw === "boolean"
      ? raw
        ? "true"
        : "false"
      : typeof raw === "object" && raw !== null
        ? JSON.stringify(raw)
        : String(raw ?? "");
  const trimmed = text.trim();
  const number = trimmed === "" ? null : Number(trimmed);
  return { number: Number.isFinite(number) ? number : null, text };
}

/** matchesTableFilter implements every operator the backend accepts. */
export function matchesTableFilter(raw: unknown, filter: TableFilterValue): boolean {
  switch (filter.operator) {
    case "is_empty":
      return isEmptyValue(raw);
    case "is_not_empty":
      return !isEmptyValue(raw);
    case "equals": {
      if (filter.value === "") return true;
      return comparable(raw).text.toLowerCase() === filter.value.toLowerCase();
    }
    case "contains": {
      if (filter.value === "") return true;
      return comparable(raw).text.toLowerCase().includes(filter.value.toLowerCase());
    }
    case "gt":
    case "lt": {
      if (filter.value === "") return true;
      const left = comparable(raw);
      const right = comparable(filter.value);
      const comparison =
        left.number !== null && right.number !== null
          ? left.number - right.number
          : left.text.localeCompare(right.text);
      return filter.operator === "gt" ? comparison > 0 : comparison < 0;
    }
    default:
      return true;
  }
}

export interface NormalizedView {
  view: DatabaseView;
  /** References that were dropped because their column or option is gone. */
  dropped: string[];
}

/** normalizeView drops dangling conditions before the table ever sees them. */
export function normalizeView(view: DatabaseView, columns: ColumnDef[]): NormalizedView {
  const columnIds = new Set(columns.map((column) => column.id));
  const selectOptions = new Map<string, Set<string>>();
  for (const column of columns) {
    if (column.type !== "select") continue;
    selectOptions.set(column.id, new Set((column.options ?? []).map((option) => option.id)));
  }

  const dropped: string[] = [];
  const filters: ViewFilter[] = [];
  const seenFilters = new Set<string>();
  for (const filter of view.filters ?? []) {
    const columnId = typeof filter?.columnId === "string" ? filter.columnId : "";
    if (!columnId || !columnIds.has(columnId)) {
      dropped.push(`filter:${columnId || "?"}`);
      continue;
    }
    if (!isFilterOperator(filter.operator)) {
      dropped.push(`filter:${columnId}:operator`);
      continue;
    }
    const value = typeof filter.value === "string" ? filter.value : "";
    const options = selectOptions.get(columnId);
    const checksOption =
      filter.operator === "equals" ||
      filter.operator === "contains" ||
      filter.operator === "gt" ||
      filter.operator === "lt";
    if (options && checksOption && value !== "" && !options.has(value)) {
      dropped.push(`filter:${columnId}:${value}`);
      continue;
    }
    if (seenFilters.has(columnId)) {
      // TanStack represents one condition per column; keep the first.
      continue;
    }
    seenFilters.add(columnId);
    filters.push({ columnId, operator: filter.operator, value });
  }

  const sorts: ViewSort[] = [];
  const seenSorts = new Set<string>();
  for (const sort of view.sorts ?? []) {
    const columnId = typeof sort?.columnId === "string" ? sort.columnId : "";
    if (!columnId || columnId === "actions" || !columnIds.has(columnId)) {
      dropped.push(`sort:${columnId || "?"}`);
      continue;
    }
    if (seenSorts.has(columnId)) continue;
    seenSorts.add(columnId);
    sorts.push({ columnId, desc: Boolean(sort.desc) });
  }

  let groupByColumnId = view.groupByColumnId;
  if (groupByColumnId && !columnIds.has(groupByColumnId)) {
    dropped.push(`group:${groupByColumnId}`);
    groupByColumnId = undefined;
  }

  let dateColumnId = view.dateColumnId;
  if (dateColumnId && !columnIds.has(dateColumnId)) {
    dropped.push(`date:${dateColumnId}`);
    dateColumnId = undefined;
  }

  let coverColumnId = view.coverColumnId;
  if (coverColumnId && !columnIds.has(coverColumnId)) {
    dropped.push(`cover:${coverColumnId}`);
    coverColumnId = undefined;
  }

  let visibleColumns: string[] | undefined;
  if (view.visibleColumns) {
    const seenVisible = new Set<string>();
    visibleColumns = [];
    for (const columnId of view.visibleColumns) {
      if (!columnIds.has(columnId) || seenVisible.has(columnId)) {
        dropped.push(`visible:${columnId}`);
        continue;
      }
      seenVisible.add(columnId);
      visibleColumns.push(columnId);
    }
    if (visibleColumns.length === 0) visibleColumns = undefined;
  }

  return {
    view: {
      ...view,
      filters,
      sorts,
      groupByColumnId,
      dateColumnId,
      coverColumnId,
      visibleColumns,
    },
    dropped,
  };
}

/** viewReferencesColumn checks every place a view can point at a column. */
export function viewReferencesColumn(view: DatabaseView, columnId: string): boolean {
  return (
    (view.filters ?? []).some((filter) => filter.columnId === columnId) ||
    (view.sorts ?? []).some((sort) => sort.columnId === columnId) ||
    view.groupByColumnId === columnId ||
    view.dateColumnId === columnId ||
    view.coverColumnId === columnId ||
    (view.visibleColumns ?? []).includes(columnId)
  );
}

/** viewToColumnFilters seeds TanStack state from a saved view. */
export function viewToColumnFilters(view: DatabaseView): ColumnFiltersState {
  const seen = new Set<string>();
  const filters: ColumnFiltersState = [];
  for (const filter of view.filters ?? []) {
    if (seen.has(filter.columnId)) continue;
    seen.add(filter.columnId);
    filters.push({
      id: filter.columnId,
      value: { operator: filter.operator, value: filter.value } satisfies TableFilterValue,
    });
  }
  return filters;
}

/** columnFiltersToViewFilters writes the toolbar state back into the view. */
export function columnFiltersToViewFilters(filters: ColumnFiltersState): ViewFilter[] {
  const out: ViewFilter[] = [];
  for (const filter of filters) {
    const value = readTableFilterValue(filter.value, undefined);
    if (!value) continue;
    if (value.operator === "is_empty" || value.operator === "is_not_empty") {
      out.push({ columnId: filter.id, operator: value.operator, value: "" });
      continue;
    }
    if (value.value.trim() === "") continue;
    out.push({ columnId: filter.id, operator: value.operator, value: value.value });
  }
  return out;
}

export function viewToSorting(view: DatabaseView): SortingState {
  const seen = new Set<string>();
  const sorting: SortingState = [];
  for (const sort of view.sorts ?? []) {
    if (seen.has(sort.columnId) || sort.columnId === "actions") continue;
    seen.add(sort.columnId);
    sorting.push({ id: sort.columnId, desc: Boolean(sort.desc) });
  }
  return sorting;
}

export function sortingToViewSorts(sorting: SortingState): ViewSort[] {
  return sorting
    .filter((sort) => sort.id !== "actions")
    .map((sort) => ({ columnId: sort.id, desc: Boolean(sort.desc) }));
}

/** normalizeColumnFilters prunes stale entries after a schema change. */
export function normalizeColumnFilters(
  filters: ColumnFiltersState,
  columns: ColumnDef[],
): ColumnFiltersState {
  const byId = new Map(columns.map((column) => [column.id, column]));
  const seen = new Set<string>();
  const next: ColumnFiltersState = [];
  for (const filter of filters) {
    if (seen.has(filter.id)) continue;
    const column = byId.get(filter.id);
    if (!column) continue;
    const value = readTableFilterValue(filter.value, column);
    if (!value) continue;
    if (
      column.type === "select" &&
      value.value !== "" &&
      (value.operator === "equals" ||
        value.operator === "contains" ||
        value.operator === "gt" ||
        value.operator === "lt") &&
      !(column.options ?? []).some((option) => option.id === value.value)
    ) {
      continue;
    }
    seen.add(filter.id);
    next.push({ id: filter.id, value });
  }
  return next;
}

export function normalizeSorting(sorting: SortingState, columns: ColumnDef[]): SortingState {
  const columnIds = new Set(columns.map((column) => column.id));
  return sorting.filter((sort) => sort.id !== "actions" && columnIds.has(sort.id));
}

export function sameViewConditions(a: DatabaseView, b: DatabaseView): boolean {
  return (
    JSON.stringify(a.filters ?? []) === JSON.stringify(b.filters ?? []) &&
    JSON.stringify(a.sorts ?? []) === JSON.stringify(b.sorts ?? [])
  );
}
