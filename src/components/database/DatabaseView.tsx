import React, { useState, useMemo, useEffect, useRef } from "react";
import {
  useReactTable,
  getCoreRowModel,
  getSortedRowModel,
  getFilteredRowModel,
  flexRender,
  type SortingState,
  type ColumnFiltersState,
  type ColumnSizingState,
  type OnChangeFn,
  type FilterFn,
  type ColumnDef as TanStackColumnDef,
  type Table as TanStackTable,
} from "@tanstack/react-table";
import {
  Type,
  Hash,
  List,
  Calendar,
  CheckSquare,
  Plus,
  ArrowUpDown,
  ArrowUp,
  ArrowDown,
  Trash2,
  ExternalLink,
  Search,
  SlidersHorizontal,
  ChevronDown,
  Pencil,
  X,
  AlertTriangle,
} from "lucide-react";
import {
  WorkspaceService,
  type DatabaseDoc,
  type DatabaseRow,
  type ColumnDef as MyGoColumnDef,
  type ColumnType,
  type DatabaseView as SavedView,
  type ViewType,
} from "../../lib/api";
import { PropertyCell } from "./PropertyCell";
import { KanbanView } from "./views/KanbanView";
import { CalendarView } from "./views/CalendarView";
import { GalleryView } from "./views/GalleryView";
import { parseRowProperties } from "./views/viewUtils";
import { useToast } from "../ui/Toast";
import { ViewTabs } from "./ViewTabs";
import {
  columnFiltersToViewFilters,
  defaultFilterOperator,
  defaultTableView,
  effectiveViews,
  filterValueIsActive,
  isTableFilterValue,
  loadDatabaseUIState,
  matchesTableFilter,
  normalizeColumnFilters,
  normalizeSorting,
  normalizeView,
  readTableFilterValue,
  resolveActiveViewId,
  sameViewConditions,
  saveDatabaseUIState,
  sortingToViewSorts,
  viewReferencesColumn,
  viewToColumnFilters,
  viewToSorting,
} from "./viewState";

interface DatabaseViewProps {
  database: DatabaseDoc;
  rows: DatabaseRow[];
  onOpenRow: (rowId: string) => void;
  onRefresh: () => void;
  onRenameDatabase?: (newTitle: string) => void;
  onDeleteDatabase?: () => void;
}

const TYPE_ICONS: Record<string, React.ComponentType<{ className?: string }>> = {
  text: Type,
  number: Hash,
  select: List,
  date: Calendar,
  checkbox: CheckSquare,
};

const SELECT_PALETTE = ["blue", "green", "amber", "red", "purple"] as const;

/** paletteColor cycles the select colors so a new option always has a tone. */
const paletteColor = (i: number): string => SELECT_PALETTE[i % SELECT_PALETTE.length] ?? "blue";

/** filterByViewValue applies every operator a saved view can carry. */
const filterByViewValue: FilterFn<DatabaseRow> = (row, columnId, filterValue) => {
  if (!isTableFilterValue(filterValue)) return true;
  return matchesTableFilter(row.getValue(columnId), filterValue);
};

export function DatabaseView({
  database,
  rows,
  onOpenRow,
  onRefresh,
  onRenameDatabase,
  onDeleteDatabase,
}: DatabaseViewProps) {
  const toast = useToast();
  const [views, setViews] = useState<SavedView[]>(() => effectiveViews(database));
  const [defaultViewId, setDefaultViewId] = useState<string>(
    () => database.defaultViewId || effectiveViews(database)[0]?.id || "",
  );
  const [activeViewId, setActiveViewId] = useState<string>(() => {
    const initialViews = effectiveViews(database);
    return resolveActiveViewId(
      initialViews,
      database.defaultViewId,
      loadDatabaseUIState(database.id).activeViewId,
    );
  });
  const activeView = views.find((view) => view.id === activeViewId) ?? views[0] ?? defaultTableView();
  const activeNormalized = useMemo(
    () => normalizeView(activeView, database.columns),
    [activeView, database.columns],
  );
  const [sorting, setSorting] = useState<SortingState>(() =>
    viewToSorting(normalizeView(activeView, database.columns).view),
  );
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>(() =>
    viewToColumnFilters(normalizeView(activeView, database.columns).view),
  );
  const [columnSizing, setColumnSizing] = useState<ColumnSizingState>(
    () => loadDatabaseUIState(database.id).columnWidths[activeView.id] ?? {},
  );
  const [globalFilter, setGlobalFilter] = useState(
    () => loadDatabaseUIState(database.id).search,
  );
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [newColOpen, setNewColOpen] = useState(false);
  const [newColName, setNewColName] = useState("");
  const [newColType, setNewColType] = useState<ColumnType>("text");
  const [editingColumn, setEditingColumn] = useState<string | null>(null);
  const [title, setTitle] = useState(database.title);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [dismissedWarning, setDismissedWarning] = useState<string | null>(null);
  const [conditionNotice, setConditionNotice] = useState<{ key: string; message: string } | null>(
    null,
  );
  const titleTimer = useRef<number | null>(null);
  const saveTimer = useRef<number | null>(null);
  const widthTimer = useRef<number | null>(null);
  const pendingSave = useRef<{
    databaseId: string;
    viewId: string;
    filters: ColumnFiltersState;
    sorts: SortingState;
  } | null>(null);

  const databaseRef = useRef(database);
  databaseRef.current = database;
  const viewsRef = useRef(views);
  viewsRef.current = views;
  const activeViewIdRef = useRef(activeViewId);
  activeViewIdRef.current = activeViewId;
  const defaultViewIdRef = useRef(defaultViewId);
  defaultViewIdRef.current = defaultViewId;
  const sortingRef = useRef(sorting);
  sortingRef.current = sorting;
  const columnFiltersRef = useRef(columnFilters);
  columnFiltersRef.current = columnFilters;
  const columnSizingRef = useRef(columnSizing);
  columnSizingRef.current = columnSizing;
  const globalFilterRef = useRef(globalFilter);
  globalFilterRef.current = globalFilter;
  const onRefreshRef = useRef(onRefresh);
  onRefreshRef.current = onRefresh;

  useEffect(() => {
    setTitle(database.title);
  }, [database.title]);

  useEffect(
    () => () => {
      if (titleTimer.current) window.clearTimeout(titleTimer.current);
    },
    [],
  );

  const commitTitle = (next: string) => {
    setTitle(next);
    if (!onRenameDatabase) return;
    if (titleTimer.current) window.clearTimeout(titleTimer.current);
    titleTimer.current = window.setTimeout(() => {
      const trimmed = next.trim();
      if (trimmed && trimmed !== database.title) onRenameDatabase(trimmed);
    }, 400);
  };

  const commitViews = (next: SavedView[]) => {
    viewsRef.current = next;
    setViews(next);
  };

  const persistViewConditions = (
    databaseId: string,
    viewId: string,
    filters: ColumnFiltersState,
    sorts: SortingState,
  ) => {
    const view = viewsRef.current.find((item) => item.id === viewId);
    if (!view) return;
    const next: SavedView = {
      ...view,
      filters: columnFiltersToViewFilters(filters),
      sorts: sortingToViewSorts(sorts),
    };
    if (sameViewConditions(view, next)) return;
    void WorkspaceService.updateView(databaseId, next)
      .then((updated) => {
        commitViews(viewsRef.current.map((item) => (item.id === updated.id ? updated : item)));
        onRefreshRef.current();
      })
      .catch((err) => {
        toast.show("Could not save the view", { tone: "error", detail: String(err) });
      });
  };

  const flushPendingSave = () => {
    if (saveTimer.current) {
      window.clearTimeout(saveTimer.current);
      saveTimer.current = null;
    }
    const pending = pendingSave.current;
    pendingSave.current = null;
    if (pending) {
      persistViewConditions(pending.databaseId, pending.viewId, pending.filters, pending.sorts);
    }
  };

  const cancelPendingSave = () => {
    if (saveTimer.current) {
      window.clearTimeout(saveTimer.current);
      saveTimer.current = null;
    }
    pendingSave.current = null;
  };

  const scheduleViewSave = (filters: ColumnFiltersState, sorts: SortingState) => {
    pendingSave.current = {
      databaseId: databaseRef.current.id,
      viewId: activeViewIdRef.current,
      filters,
      sorts,
    };
    if (saveTimer.current) window.clearTimeout(saveTimer.current);
    saveTimer.current = window.setTimeout(flushPendingSave, 500);
  };

  const applyView = (view: SavedView) => {
    const columns = databaseRef.current.columns;
    const normalized = normalizeView(view, columns).view;
    activeViewIdRef.current = view.id;
    setActiveViewId(view.id);
    const nextSorting = viewToSorting(normalized);
    sortingRef.current = nextSorting;
    setSorting(nextSorting);
    const nextFilters = viewToColumnFilters(normalized);
    columnFiltersRef.current = nextFilters;
    setColumnFilters(nextFilters);
    const ui = loadDatabaseUIState(databaseRef.current.id);
    const nextWidths = ui.columnWidths[view.id] ?? {};
    columnSizingRef.current = nextWidths;
    setColumnSizing(nextWidths);
    saveDatabaseUIState(databaseRef.current.id, { ...ui, activeViewId: view.id });
    setDismissedWarning(null);
  };

  const handleSelectView = (viewId: string) => {
    if (viewId === activeViewIdRef.current) return;
    flushPendingSave();
    const view = viewsRef.current.find((item) => item.id === viewId);
    if (view) applyView(view);
  };

  const handleCreateView = async (name: string, type: ViewType): Promise<boolean> => {
    try {
      const created = await WorkspaceService.createView(databaseRef.current.id, {
        id: "",
        name,
        type,
        filters: [],
        sorts: [],
      });
      commitViews([...viewsRef.current, created]);
      applyView(created);
      onRefreshRef.current();
      return true;
    } catch (err) {
      toast.show("Could not create the view", { tone: "error", detail: String(err) });
      return false;
    }
  };

  const handleRenameView = async (viewId: string, name: string): Promise<boolean> => {
    const view = viewsRef.current.find((item) => item.id === viewId);
    if (!view) return false;
    const trimmed = name.trim();
    if (!trimmed || trimmed === view.name) return true;
    try {
      const updated = await WorkspaceService.updateView(databaseRef.current.id, {
        ...view,
        name: trimmed,
      });
      commitViews(viewsRef.current.map((item) => (item.id === updated.id ? updated : item)));
      onRefreshRef.current();
      return true;
    } catch (err) {
      toast.show("Could not rename the view", { tone: "error", detail: String(err) });
      return false;
    }
  };

  const handleDeleteView = async (viewId: string): Promise<boolean> => {
    if (viewsRef.current.length <= 1) {
      toast.show("At least one view is required", { tone: "error" });
      return false;
    }
    try {
      await WorkspaceService.deleteView(databaseRef.current.id, viewId);
      const nextViews = viewsRef.current.filter((item) => item.id !== viewId);
      commitViews(nextViews);
      let nextDefault =
        defaultViewIdRef.current === viewId ? (nextViews[0]?.id ?? "") : defaultViewIdRef.current;
      if (!nextViews.some((item) => item.id === nextDefault)) nextDefault = nextViews[0]?.id ?? "";
      defaultViewIdRef.current = nextDefault;
      setDefaultViewId(nextDefault);
      if (activeViewIdRef.current === viewId) {
        const fallback = nextViews.find((item) => item.id === nextDefault) ?? nextViews[0];
        if (fallback) applyView(fallback);
      }
      onRefreshRef.current();
      return true;
    } catch (err) {
      toast.show("Could not delete the view", { tone: "error", detail: String(err) });
      return false;
    }
  };

  const handleSetDefaultView = async (viewId: string): Promise<boolean> => {
    try {
      await WorkspaceService.setDefaultView(databaseRef.current.id, viewId);
      defaultViewIdRef.current = viewId;
      setDefaultViewId(viewId);
      onRefreshRef.current();
      return true;
    } catch (err) {
      toast.show("Could not set the default view", { tone: "error", detail: String(err) });
      return false;
    }
  };

  const persistLocalState = () => {
    const databaseId = databaseRef.current.id;
    const ui = loadDatabaseUIState(databaseId);
    saveDatabaseUIState(databaseId, {
      ...ui,
      activeViewId: activeViewIdRef.current,
      search: globalFilterRef.current,
      columnWidths: {
        ...ui.columnWidths,
        [activeViewIdRef.current]: columnSizingRef.current,
      },
    });
  };

  const handleColumnFiltersChange: OnChangeFn<ColumnFiltersState> = (updater) => {
    const next =
      typeof updater === "function" ? updater(columnFiltersRef.current) : updater;
    columnFiltersRef.current = next;
    setColumnFilters(next);
    scheduleViewSave(next, sortingRef.current);
  };

  const handleSortingChange: OnChangeFn<SortingState> = (updater) => {
    const next = typeof updater === "function" ? updater(sortingRef.current) : updater;
    sortingRef.current = next;
    setSorting(next);
    scheduleViewSave(columnFiltersRef.current, next);
  };

  const handleColumnSizingChange: OnChangeFn<ColumnSizingState> = (updater) => {
    const next =
      typeof updater === "function" ? updater(columnSizingRef.current) : updater;
    columnSizingRef.current = next;
    setColumnSizing(next);
    const databaseId = databaseRef.current.id;
    const viewId = activeViewIdRef.current;
    if (widthTimer.current) window.clearTimeout(widthTimer.current);
    widthTimer.current = window.setTimeout(() => {
      const ui = loadDatabaseUIState(databaseId);
      saveDatabaseUIState(databaseId, {
        ...ui,
        columnWidths: { ...ui.columnWidths, [viewId]: next },
      });
    }, 250);
  };

  const danglingWarningKey = activeNormalized.dropped.length
    ? `${database.id}:${activeView.id}:${[...activeNormalized.dropped].sort().join("|")}`
    : null;
  const warningKey = conditionNotice?.key ?? danglingWarningKey;
  const warningMessage =
    conditionNotice?.message ?? "Some view conditions referenced deleted columns.";

  const handleClearWarning = () => {
    const columns = databaseRef.current.columns;
    const originalViews = viewsRef.current;
    const cleanedViews = originalViews.map((view) => normalizeView(view, columns).view);
    commitViews(cleanedViews);
    for (const cleaned of cleanedViews) {
      const original = originalViews.find((view) => view.id === cleaned.id);
      if (original && !sameViewConditions(original, cleaned)) {
        void WorkspaceService.updateView(databaseRef.current.id, cleaned).catch((err) => {
          toast.show("Could not clear the view condition", {
            tone: "error",
            detail: String(err),
          });
        });
      }
    }
    const nextFilters = normalizeColumnFilters(columnFiltersRef.current, columns);
    columnFiltersRef.current = nextFilters;
    setColumnFilters(nextFilters);
    const nextSorting = normalizeSorting(sortingRef.current, columns);
    sortingRef.current = nextSorting;
    setSorting(nextSorting);
    setDismissedWarning(warningKey);
    setConditionNotice(null);
  };

  const flushPendingSaveRef = useRef(flushPendingSave);
  flushPendingSaveRef.current = flushPendingSave;
  const persistLocalStateRef = useRef(persistLocalState);
  persistLocalStateRef.current = persistLocalState;

  useEffect(
    () => () => {
      flushPendingSaveRef.current();
      persistLocalStateRef.current();
      if (widthTimer.current) window.clearTimeout(widthTimer.current);
    },
    [],
  );

  const lastDatabaseId = useRef(database.id);
  useEffect(() => {
    if (lastDatabaseId.current === database.id) return;
    lastDatabaseId.current = database.id;
    cancelPendingSave();
    const nextViews = effectiveViews(database);
    const ui = loadDatabaseUIState(database.id);
    commitViews(nextViews);
    const nextDefault = database.defaultViewId || nextViews[0]?.id || "";
    defaultViewIdRef.current = nextDefault;
    setDefaultViewId(nextDefault);
    const nextActiveId = resolveActiveViewId(nextViews, database.defaultViewId, ui.activeViewId);
    const nextActive = nextViews.find((view) => view.id === nextActiveId) ?? nextViews[0];
    if (nextActive) applyView(nextActive);
    globalFilterRef.current = ui.search;
    setGlobalFilter(ui.search);
    setDismissedWarning(null);
    setConditionNotice(null);
    setFiltersOpen(false);
  }, [database.id]);

  useEffect(() => {
    const nextViews = effectiveViews(database);
    commitViews(nextViews);
    const nextDefault =
      database.defaultViewId && nextViews.some((view) => view.id === database.defaultViewId)
        ? database.defaultViewId
        : (nextViews[0]?.id ?? "");
    defaultViewIdRef.current = nextDefault;
    setDefaultViewId(nextDefault);
    if (!nextViews.some((view) => view.id === activeViewIdRef.current)) {
      const fallback = nextViews.find((view) => view.id === nextDefault) ?? nextViews[0];
      if (fallback) applyView(fallback);
    }
  }, [database.views, database.defaultViewId]);

  useEffect(() => {
    const nextFilters = normalizeColumnFilters(columnFiltersRef.current, database.columns);
    if (JSON.stringify(nextFilters) !== JSON.stringify(columnFiltersRef.current)) {
      columnFiltersRef.current = nextFilters;
      setColumnFilters(nextFilters);
    }
    const nextSorting = normalizeSorting(sortingRef.current, database.columns);
    if (JSON.stringify(nextSorting) !== JSON.stringify(sortingRef.current)) {
      sortingRef.current = nextSorting;
      setSorting(nextSorting);
    }
  }, [database.columns]);

  useEffect(() => {
    const databaseId = database.id;
    const timer = window.setTimeout(() => {
      const ui = loadDatabaseUIState(databaseId);
      saveDatabaseUIState(databaseId, { ...ui, search: globalFilter });
    }, 300);
    return () => window.clearTimeout(timer);
  }, [globalFilter, database.id]);

  const handleUpdateRowProperty = async (row: DatabaseRow, columnId: string, val: unknown) => {
    const currentProps = { ...parseRowProperties(row), [columnId]: val };
    await WorkspaceService.updateDatabaseRowProperty(database.id, row.id, row.title, currentProps);
    onRefresh();
  };

  const handleUpdateRowTitle = async (row: DatabaseRow, newTitle: string) => {
    await WorkspaceService.updateDatabaseRowProperty(
      database.id,
      row.id,
      newTitle,
      parseRowProperties(row),
    );
    onRefresh();
  };

  const handleAddRow = async () => {
    await WorkspaceService.createDatabaseRow(database.id, "Untitled Record", {});
    onRefresh();
  };

  const handleDeleteRow = async (rowId: string) => {
    await WorkspaceService.deleteDatabaseRow(database.id, rowId);
    onRefresh();
  };

  const handleUpdateViewConfig = (patch: Partial<SavedView>) => {
    const current = viewsRef.current.find((view) => view.id === activeViewIdRef.current);
    if (!current) return;
    const next: SavedView = { ...current, ...patch };
    commitViews(viewsRef.current.map((view) => (view.id === next.id ? next : view)));
    void WorkspaceService.updateView(databaseRef.current.id, next)
      .then((updated) => {
        commitViews(viewsRef.current.map((view) => (view.id === updated.id ? updated : view)));
        onRefreshRef.current();
      })
      .catch((err) => {
        commitViews(
          viewsRef.current.map((view) => (view.id === current.id && view === next ? current : view)),
        );
        toast.show("Could not update the view", { tone: "error", detail: String(err) });
      });
  };

  const handleMoveRow = (row: DatabaseRow, columnId: string, value: unknown) => {
    void WorkspaceService.updateDatabaseRowProperty(databaseRef.current.id, row.id, row.title, {
      ...parseRowProperties(row),
      [columnId]: value,
    })
      .then(() => onRefreshRef.current())
      .catch((err) => {
        toast.show("Could not move the record", { tone: "error", detail: String(err) });
      });
  };

  const handleReorderRow = (rowId: string, sortOrder: number) => {
    void WorkspaceService.updateDatabaseRowOrder(databaseRef.current.id, rowId, sortOrder)
      .then(() => onRefreshRef.current())
      .catch((err) => {
        toast.show("Could not reorder the record", { tone: "error", detail: String(err) });
      });
  };

  const handleCreateRowWithProperties = (properties: Record<string, unknown>) => {
    void WorkspaceService.createDatabaseRow(
      databaseRef.current.id,
      "Untitled Record",
      properties,
    )
      .then(() => onRefreshRef.current())
      .catch((err) => {
        toast.show("Could not create the record", { tone: "error", detail: String(err) });
      });
  };

  const handleAddColumn = async () => {
    if (!newColName.trim()) return;
    const colId = `col-${Date.now()}`;
    const newCol: MyGoColumnDef = {
      id: colId,
      name: newColName.trim(),
      type: newColType,
      options:
        newColType === "select" ? [{ id: "opt-1", name: "Option 1", color: paletteColor(0) }] : undefined,
    };

    await WorkspaceService.updateDatabaseColumns(database.id, [...database.columns, newCol]);
    setNewColName("");
    setNewColOpen(false);
    onRefresh();
  };

  const patchColumn = async (
    colId: string,
    patch: Partial<MyGoColumnDef>,
  ): Promise<boolean> => {
    try {
      const updatedCols = databaseRef.current.columns.map((column) =>
        column.id === colId ? { ...column, ...patch } : column,
      );
      await WorkspaceService.updateDatabaseColumns(databaseRef.current.id, updatedCols);
      commitViews(viewsRef.current.map((view) => normalizeView(view, updatedCols).view));
      const nextFilters = normalizeColumnFilters(columnFiltersRef.current, updatedCols);
      if (JSON.stringify(nextFilters) !== JSON.stringify(columnFiltersRef.current)) {
        columnFiltersRef.current = nextFilters;
        setColumnFilters(nextFilters);
      }
      const nextSorting = normalizeSorting(sortingRef.current, updatedCols);
      if (JSON.stringify(nextSorting) !== JSON.stringify(sortingRef.current)) {
        sortingRef.current = nextSorting;
        setSorting(nextSorting);
      }
      onRefreshRef.current();
      return true;
    } catch (err) {
      toast.show("Could not update the property", { tone: "error", detail: String(err) });
      return false;
    }
  };

  const handleDeleteColumn = async (colId: string) => {
    // A pending filter save would resurrect the column reference after cleanup.
    cancelPendingSave();
    const columns = databaseRef.current.columns;
    const nextColumns = columns.filter((column) => column.id !== colId);
    const referenced =
      viewsRef.current.some((view) => viewReferencesColumn(view, colId)) ||
      columnFiltersRef.current.some((filter) => filter.id === colId) ||
      sortingRef.current.some((sort) => sort.id === colId);
    try {
      await WorkspaceService.updateDatabaseColumns(databaseRef.current.id, nextColumns);
    } catch (err) {
      toast.show("Could not delete the property", { tone: "error", detail: String(err) });
      return;
    }
    commitViews(viewsRef.current.map((view) => normalizeView(view, nextColumns).view));
    const nextFilters = normalizeColumnFilters(columnFiltersRef.current, nextColumns);
    columnFiltersRef.current = nextFilters;
    setColumnFilters(nextFilters);
    const nextSorting = normalizeSorting(sortingRef.current, nextColumns);
    sortingRef.current = nextSorting;
    setSorting(nextSorting);
    const nextSizing = { ...columnSizingRef.current };
    delete nextSizing[colId];
    columnSizingRef.current = nextSizing;
    setColumnSizing(nextSizing);
    if (referenced) {
      setConditionNotice({
        key: `column:${colId}:${Date.now()}`,
        message: "Some view conditions referenced deleted columns.",
      });
    }
    setEditingColumn(null);
    onRefreshRef.current();
  };

  const handleRenameColumn = async (colId: string, name: string) => {
    const trimmed = name.trim();
    if (!trimmed) return;
    await patchColumn(colId, { name: trimmed });
    setEditingColumn(null);
  };

  const handleAddOption = async (col: MyGoColumnDef, name: string) => {
    const trimmed = name.trim();
    if (!trimmed) return;
    const options = col.options ?? [];
    if (options.some((o) => o.name.toLowerCase() === trimmed.toLowerCase())) return;
    await patchColumn(col.id, {
      options: [
        ...options,
        {
          id: `opt-${Date.now()}`,
          name: trimmed,
          color: paletteColor(options.length),
        },
      ],
    });
  };

  const handleDeleteOption = async (col: MyGoColumnDef, optionId: string) => {
    // Same race as column deletion: cancel the debounce before pruning.
    cancelPendingSave();
    const referenced =
      columnFiltersRef.current.some(
        (filter) =>
          filter.id === col.id && readTableFilterValue(filter.value, col)?.value === optionId,
      ) ||
      viewsRef.current.some((view) =>
        (view.filters ?? []).some(
          (filter) => filter.columnId === col.id && filter.value === optionId,
        ),
      );
    const updated = await patchColumn(col.id, {
      options: (col.options ?? []).filter((option) => option.id !== optionId),
    });
    if (updated && referenced) {
      setConditionNotice({
        key: `option:${col.id}:${optionId}:${Date.now()}`,
        message: "Some view conditions referenced a deleted option.",
      });
    }
  };

  // Build TanStack Table column definitions. Every column has an accessor so
  // sorting and filtering see the property values, not just the row title.
  const columns = useMemo<TanStackColumnDef<DatabaseRow>[]>(() => {
    const cols: TanStackColumnDef<DatabaseRow>[] = [
      {
        id: "title",
        size: 340,
        accessorFn: (row) => row.title,
        filterFn: filterByViewValue,
        header: () => (
          <div className="flex items-center gap-1.5">
            <Type className="h-3 w-3 shrink-0" />
            <span>Name</span>
          </div>
        ),
        cell: ({ row }) => {
          const r = row.original;
          return (
            <div className="group/title flex items-center gap-1">
              <input
                type="text"
                defaultValue={r.title}
                onBlur={(e) => {
                  if (e.target.value !== r.title) void handleUpdateRowTitle(r, e.target.value);
                }}
                onKeyDown={(e) => {
                  if (e.key === "Enter") e.currentTarget.blur();
                }}
                placeholder="Untitled"
                className="min-w-0 flex-1 rounded-[var(--radius-sm)] border border-transparent bg-transparent px-1.5 py-[3px] text-[12.5px] font-medium text-[var(--foreground)] outline-none transition-colors hover:bg-black/[0.04] focus:border-[var(--accent)] focus:bg-[var(--background)] dark:hover:bg-white/[0.06]"
              />
              <button
                type="button"
                onClick={() => onOpenRow(r.id)}
                title="Open as page"
                className="flex shrink-0 items-center gap-1 rounded-[var(--radius-sm)] px-1.5 py-0.5 text-[10.5px] text-[var(--muted)] opacity-0 transition-opacity hover:bg-black/[0.06] hover:text-[var(--foreground)] focus-visible:opacity-100 group-hover/title:opacity-100 dark:hover:bg-white/[0.08]"
              >
                <ExternalLink className="h-3 w-3" />
                <span>Open</span>
              </button>
            </div>
          );
        },
      },
    ];

    database.columns
      .filter((c) => c.id !== "title")
      .forEach((col) => {
        const Icon = TYPE_ICONS[col.type] || Type;
        const editing = editingColumn === col.id;
        cols.push({
          id: col.id,
          size: col.type === "checkbox" ? 88 : col.type === "date" ? 148 : 180,
          // Every column cycles ascending first, like Notion.
          sortDescFirst: false,
          accessorFn: (row) => {
            const value = parseRowProperties(row)[col.id];
            return col.type === "checkbox" ? Boolean(value) : (value ?? "");
          },
          sortingFn: col.type === "number" ? "basic" : col.type === "checkbox" ? "basic" : "alphanumeric",
          filterFn: filterByViewValue,
          header: () => (
            <div className="relative flex items-center gap-1.5">
              <Icon className="h-3 w-3 shrink-0" />
              {editing ? (
                <ColumnEditor
                  column={col}
                  onRename={(name) => void handleRenameColumn(col.id, name)}
                  onDelete={() => void handleDeleteColumn(col.id)}
                  onAddOption={(name) => void handleAddOption(col, name)}
                  onDeleteOption={(id) => void handleDeleteOption(col, id)}
                  onClose={() => setEditingColumn(null)}
                />
              ) : (
                <>
                  <span className="truncate">{col.name}</span>
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      setEditingColumn(col.id);
                    }}
                    title="Edit property"
                    className="ml-auto shrink-0 rounded-[3px] p-0.5 text-[var(--muted-faint)] opacity-0 transition-opacity hover:bg-black/[0.06] hover:text-[var(--foreground)] group-hover/th:opacity-100 dark:hover:bg-white/[0.08]"
                  >
                    <ChevronDown className="h-3 w-3" />
                  </button>
                </>
              )}
            </div>
          ),
          cell: ({ row }) => {
            const r = row.original;
            return (
              <PropertyCell
                column={col}
                value={parseRowProperties(r)[col.id]}
                onChange={(newVal) => void handleUpdateRowProperty(r, col.id, newVal)}
              />
            );
          },
        });
      });

    cols.push({
      id: "actions",
      header: () => null,
      cell: ({ row }) => (
        <div className="flex items-center justify-center">
          <button
            type="button"
            onClick={() => void handleDeleteRow(row.original.id)}
            title="Delete row"
            className="rounded-[var(--radius-sm)] p-1 text-[var(--muted)] opacity-0 transition-all hover:bg-black/[0.06] hover:text-[var(--danger)] focus-visible:opacity-100 group-hover:opacity-100 dark:hover:bg-white/[0.08]"
          >
            <Trash2 className="h-3 w-3" />
          </button>
        </div>
      ),
      size: 40,
      enableResizing: false,
    });

    return cols;
  }, [database.columns, editingColumn, onOpenRow]);

  const table = useReactTable({
    data: rows,
    columns,
    state: { sorting, columnFilters, globalFilter, columnSizing },
    onSortingChange: handleSortingChange,
    onColumnFiltersChange: handleColumnFiltersChange,
    onGlobalFilterChange: setGlobalFilter,
    onColumnSizingChange: handleColumnSizingChange,
    enableColumnResizing: true,
    columnResizeMode: "onChange",
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
  });

  const activeFilters = columnFilters.filter((filter) => filterValueIsActive(filter.value)).length;
  const viewRows = table.getRowModel().rows.map((row) => row.original);

  return (
    <div className="w-full">
      <div className="mb-5 space-y-3">
        <div className="flex items-start justify-between gap-3">
          <input
            type="text"
            value={title}
            onChange={(e) => commitTitle(e.target.value)}
            onBlur={() => {
              const trimmed = title.trim();
              const next = trimmed === "" ? "Untitled Database" : trimmed;
              if (next !== title) commitTitle(next);
            }}
            placeholder="Untitled Database"
            className="w-full border-none bg-transparent text-[32px] font-bold leading-tight tracking-[-0.025em] text-[var(--foreground)] outline-none placeholder:text-[var(--muted-faint)]"
          />
          {onDeleteDatabase &&
            (confirmDelete ? (
              <div className="mt-1.5 flex shrink-0 items-center gap-1">
                <button
                  type="button"
                  onClick={() => {
                    setConfirmDelete(false);
                    onDeleteDatabase();
                  }}
                  className="rounded-[var(--radius-sm)] bg-[var(--danger)] px-2 py-1 text-[11.5px] font-medium text-white"
                >
                  Delete
                </button>
                <button
                  type="button"
                  onClick={() => setConfirmDelete(false)}
                  className="rounded-[var(--radius-sm)] px-2 py-1 text-[11.5px] text-[var(--muted)] hover:bg-[var(--sidebar-hover)]"
                >
                  Cancel
                </button>
              </div>
            ) : (
              <button
                type="button"
                onClick={() => setConfirmDelete(true)}
                title="Delete database"
                className="mt-1.5 shrink-0 rounded-[var(--radius-sm)] p-1.5 text-[var(--muted-faint)] transition-colors hover:bg-black/[0.06] hover:text-[var(--danger)] dark:hover:bg-white/[0.08]"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            ))}
        </div>

        <ViewTabs
          views={views}
          activeViewId={activeView.id}
          defaultViewId={defaultViewId}
          onSelect={handleSelectView}
          onCreate={handleCreateView}
          onRename={handleRenameView}
          onDelete={handleDeleteView}
          onSetDefault={handleSetDefaultView}
        />

        {warningKey && warningKey !== dismissedWarning && (
          <div className="flex items-center gap-2 rounded-[var(--radius-md)] border border-[var(--border-strong)] bg-[var(--background-subtle)] px-2.5 py-1.5 text-[11.5px] text-[var(--foreground-soft)]">
            <AlertTriangle className="h-3.5 w-3.5 shrink-0 text-[var(--danger)]" />
            <span className="min-w-0 flex-1">{warningMessage}</span>
            <button
              type="button"
              onClick={handleClearWarning}
              className="rounded-[var(--radius-sm)] px-1.5 py-0.5 font-medium text-[var(--foreground)] transition-colors hover:bg-[var(--sidebar-hover)]"
            >
              Clear
            </button>
            <button
              type="button"
              onClick={() => setDismissedWarning(warningKey)}
              title="Dismiss"
              className="shrink-0 rounded-[3px] p-0.5 text-[var(--muted-faint)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            >
              <X className="h-3 w-3" />
            </button>
          </div>
        )}

        <div className="flex items-center justify-between gap-3">
          <div className="flex items-center gap-2">
            <div className="flex w-full max-w-[15rem] items-center gap-1.5 rounded-[var(--radius-md)] border border-transparent bg-[var(--background-subtle)] px-2 py-[5px] transition-colors focus-within:border-[var(--border-strong)] focus-within:bg-[var(--background)]">
              <Search className="h-3 w-3 shrink-0 text-[var(--muted-faint)]" />
              <input
                type="text"
                value={globalFilter}
                onChange={(e) => setGlobalFilter(e.target.value)}
                placeholder="Search records…"
                className="min-w-0 flex-1 border-none bg-transparent text-[12px] outline-none placeholder:text-[var(--muted-faint)]"
              />
            </div>
            <button
              type="button"
              onClick={() => setFiltersOpen((open) => !open)}
              className={`flex items-center gap-1 rounded-[var(--radius-md)] border px-2 py-1 text-[12px] font-medium transition-colors ${
                activeFilters > 0 || filtersOpen
                  ? "border-[var(--accent)] text-[var(--foreground)]"
                  : "border-[var(--border)] text-[var(--foreground-soft)] hover:border-[var(--border-strong)] hover:text-[var(--foreground)]"
              }`}
            >
              <SlidersHorizontal className="h-3.5 w-3.5" />
              <span>Filter{activeFilters > 0 ? ` · ${activeFilters}` : ""}</span>
            </button>
            {sorting.length > 0 && (
              <button
                type="button"
                onClick={() => handleSortingChange([])}
                title="Clear sort"
                className="flex items-center gap-1 rounded-[var(--radius-md)] px-1.5 py-1 text-[11px] text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
              >
                <X className="h-3 w-3" />
                <span>Sort</span>
              </button>
            )}
          </div>

          <div className="flex shrink-0 items-center gap-2">
            <span className="hidden text-[11px] tabular-nums text-[var(--muted-faint)] sm:inline">
              {table.getRowModel().rows.length} of {rows.length}
            </span>
            <div className="relative">
              <button
                type="button"
                onClick={() => setNewColOpen(!newColOpen)}
                className="flex items-center gap-1 rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--background)] px-2 py-1 text-[12px] font-medium text-[var(--foreground-soft)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--foreground)]"
              >
                <Plus className="h-3.5 w-3.5" />
                <span>Property</span>
              </button>

              {newColOpen && (
                <>
                  <div className="fixed inset-0 z-20" onClick={() => setNewColOpen(false)} />
                  <div className="absolute right-0 top-9 z-30 w-56 space-y-2.5 rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--elevated)] p-3 text-[12px] shadow-[var(--shadow-lg)]">
                    <div className="text-[10.5px] font-semibold uppercase tracking-[0.06em] text-[var(--muted)]">
                      New property
                    </div>
                    <input
                      type="text"
                      autoFocus
                      value={newColName}
                      onChange={(e) => setNewColName(e.target.value)}
                      onKeyDown={(e) => {
                        if (e.key === "Enter") void handleAddColumn();
                        if (e.key === "Escape") setNewColOpen(false);
                      }}
                      placeholder="Property name"
                      className="w-full rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1 text-[12px] outline-none focus:border-[var(--accent)]"
                    />
                    <select
                      value={newColType}
                      onChange={(e) => setNewColType(e.target.value as ColumnType)}
                      className="w-full cursor-pointer rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1 text-[12px] outline-none"
                    >
                      <option value="text">Text</option>
                      <option value="number">Number</option>
                      <option value="select">Select</option>
                      <option value="date">Date</option>
                      <option value="checkbox">Checkbox</option>
                    </select>
                    <div className="flex justify-end gap-1.5 pt-0.5">
                      <button
                        type="button"
                        onClick={() => setNewColOpen(false)}
                        className="rounded-[var(--radius-sm)] px-2 py-1 text-[11.5px] text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
                      >
                        Cancel
                      </button>
                      <button
                        type="button"
                        onClick={() => void handleAddColumn()}
                        className="rounded-[var(--radius-sm)] bg-[var(--accent)] px-2.5 py-1 text-[11.5px] font-medium text-[var(--accent-contrast)] transition-opacity hover:opacity-90"
                      >
                        Create
                      </button>
                    </div>
                  </div>
                </>
              )}
            </div>
          </div>
        </div>
      </div>

      {activeView.type === "kanban" ? (
        <KanbanView
          view={activeNormalized.view}
          rows={viewRows}
          totalRowCount={rows.length}
          columns={database.columns}
          onOpenRow={onOpenRow}
          onUpdateView={handleUpdateViewConfig}
          onMoveRow={handleMoveRow}
          onReorderRow={handleReorderRow}
          onCreateRow={handleCreateRowWithProperties}
        />
      ) : activeView.type === "calendar" ? (
        <CalendarView
          view={activeNormalized.view}
          rows={viewRows}
          totalRowCount={rows.length}
          columns={database.columns}
          onOpenRow={onOpenRow}
          onUpdateView={handleUpdateViewConfig}
          onMoveRow={handleMoveRow}
          onReorderRow={handleReorderRow}
          onCreateRow={handleCreateRowWithProperties}
        />
      ) : activeView.type === "gallery" ? (
        <GalleryView
          view={activeNormalized.view}
          rows={viewRows}
          totalRowCount={rows.length}
          columns={database.columns}
          onOpenRow={onOpenRow}
          onUpdateView={handleUpdateViewConfig}
          onMoveRow={handleMoveRow}
          onReorderRow={handleReorderRow}
          onCreateRow={handleCreateRowWithProperties}
        />
      ) : (
        <TableRenderer
          table={table}
          database={database}
          filtersOpen={filtersOpen}
          totalRowCount={rows.length}
          onAddRow={handleAddRow}
        />
      )}
    </div>
  );
}

interface TableRendererProps {
  table: TanStackTable<DatabaseRow>;
  database: DatabaseDoc;
  filtersOpen: boolean;
  totalRowCount: number;
  onAddRow: () => void;
}

/** TableRenderer keeps the original spreadsheet layout for table views. */
function TableRenderer({
  table,
  database,
  filtersOpen,
  totalRowCount,
  onAddRow,
}: TableRendererProps) {
  const headerGroup = table.getHeaderGroups()[0];
  const columnCount = table.getAllLeafColumns().length;

  return (
    <div className="overflow-hidden rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--background)]">
      <div className="overflow-x-auto">
        <table className="w-full table-fixed border-collapse text-left text-[12.5px]">
          <colgroup>
            {table.getVisibleLeafColumns().map((column) => (
              <col key={column.id} style={{ width: column.getSize() }} />
            ))}
          </colgroup>
          <thead>
            {table.getHeaderGroups().map((headerGroupItem) => (
              <tr
                key={headerGroupItem.id}
                className="border-b border-[var(--border)] bg-[var(--background-subtle)]"
              >
                {headerGroupItem.headers.map((header) => {
                  const canSort = header.column.getCanSort();
                  const isSorted = header.column.getIsSorted();
                  return (
                    <th
                      key={header.id}
                      className="group/th relative border-r border-[var(--border)] px-2.5 py-2 font-normal last:border-r-0 select-none"
                    >
                      <div
                        onClick={header.column.getToggleSortingHandler()}
                        className={`flex items-center justify-between gap-1.5 ${
                          canSort
                            ? "cursor-pointer text-[var(--muted)] transition-colors hover:text-[var(--foreground)]"
                            : "text-[var(--muted)]"
                        }`}
                      >
                        {flexRender(header.column.columnDef.header, header.getContext())}
                        {canSort && (
                          <span className="shrink-0">
                            {isSorted === "asc" ? (
                              <ArrowUp className="h-3 w-3 text-[var(--accent)]" />
                            ) : isSorted === "desc" ? (
                              <ArrowDown className="h-3 w-3 text-[var(--accent)]" />
                            ) : (
                              <ArrowUpDown className="h-3 w-3 opacity-0 transition-opacity group-hover/th:opacity-40" />
                            )}
                          </span>
                        )}
                      </div>
                      {header.column.getCanResize() && (
                        <div
                          onMouseDown={header.getResizeHandler()}
                          onTouchStart={header.getResizeHandler()}
                          onClick={(event) => event.stopPropagation()}
                          className={`absolute right-0 top-0 z-10 h-full w-1.5 cursor-col-resize touch-none select-none transition-colors ${
                            header.column.getIsResizing()
                              ? "bg-[var(--accent)]"
                              : "bg-transparent hover:bg-[var(--accent)]/40"
                          }`}
                        />
                      )}
                    </th>
                  );
                })}
              </tr>
            ))}
            {filtersOpen && headerGroup && (
              <tr className="border-b border-[var(--border)] bg-[var(--background)]">
                {headerGroup.headers.map((header) => {
                  const col = database.columns.find((c) => c.id === header.column.id);
                  const filterValue = readTableFilterValue(header.column.getFilterValue(), col);
                  const operator = filterValue?.operator ?? defaultFilterOperator(col);
                  return (
                    <th
                      key={header.id}
                      className="border-r border-[var(--border)] px-2 py-1.5 font-normal last:border-r-0"
                    >
                      {header.column.id === "actions" ? null : col?.type === "select" ? (
                        <select
                          value={filterValue?.value ?? ""}
                          onChange={(event) =>
                            header.column.setFilterValue(
                              event.target.value === ""
                                ? undefined
                                : { operator: "equals", value: event.target.value },
                            )
                          }
                          className="w-full cursor-pointer rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1 py-0.5 text-[11px] outline-none focus:border-[var(--accent)]"
                        >
                          <option value="">Any</option>
                          {(col.options ?? []).map((option) => (
                            <option key={option.id} value={option.id}>
                              {option.name}
                            </option>
                          ))}
                        </select>
                      ) : col?.type === "checkbox" ? (
                        <select
                          value={filterValue?.value ?? ""}
                          onChange={(event) =>
                            header.column.setFilterValue(
                              event.target.value === ""
                                ? undefined
                                : { operator: "equals", value: event.target.value },
                            )
                          }
                          className="w-full cursor-pointer rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1 py-0.5 text-[11px] outline-none focus:border-[var(--accent)]"
                        >
                          <option value="">Any</option>
                          <option value="true">Checked</option>
                          <option value="false">Unchecked</option>
                        </select>
                      ) : operator === "is_empty" || operator === "is_not_empty" ? (
                        <div className="flex items-center justify-between gap-1 rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1.5 py-0.5 text-[11px] text-[var(--foreground-soft)]">
                          <span className="truncate">
                            {operator === "is_empty" ? "Is empty" : "Is not empty"}
                          </span>
                          <button
                            type="button"
                            onClick={() => header.column.setFilterValue(undefined)}
                            title="Clear condition"
                            className="shrink-0 rounded-[2px] p-0.5 text-[var(--muted-faint)] transition-colors hover:text-[var(--foreground)]"
                          >
                            <X className="h-2.5 w-2.5" />
                          </button>
                        </div>
                      ) : (
                        <div className="flex items-center gap-1">
                          {(operator === "gt" || operator === "lt") && (
                            <span className="shrink-0 text-[10px] text-[var(--muted)]">
                              {operator === "gt" ? ">" : "<"}
                            </span>
                          )}
                          <input
                            type="text"
                            value={filterValue?.value ?? ""}
                            onChange={(event) =>
                              header.column.setFilterValue({
                                operator,
                                value: event.target.value,
                              })
                            }
                            placeholder="Filter…"
                            className="w-full min-w-0 rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1.5 py-0.5 text-[11px] outline-none focus:border-[var(--accent)] placeholder:text-[var(--muted-faint)]"
                          />
                        </div>
                      )}
                    </th>
                  );
                })}
              </tr>
            )}
          </thead>

          <tbody>
            {table.getRowModel().rows.length === 0 ? (
              <tr>
                <td colSpan={columnCount} className="px-3 py-12 text-center">
                  <div className="text-[12.5px] font-medium text-[var(--foreground-soft)]">
                    {totalRowCount === 0 ? "No records yet" : "No records match"}
                  </div>
                  <div className="mt-1 text-[11.5px] text-[var(--muted)]">
                    {totalRowCount === 0
                      ? "Add your first row to start filling this table."
                      : "Adjust the search or the filters above."}
                  </div>
                </td>
              </tr>
            ) : (
              table.getRowModel().rows.map((row) => (
                <tr
                  key={row.id}
                  className="group border-b border-[var(--border)] transition-colors last:border-b-0 hover:bg-[var(--background-subtle)]"
                >
                  {row.getVisibleCells().map((cell) => (
                    <td
                      key={cell.id}
                      className="border-r border-[var(--border)] px-2.5 py-1 align-middle last:border-r-0"
                    >
                      {flexRender(cell.column.columnDef.cell, cell.getContext())}
                    </td>
                  ))}
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      <div className="border-t border-[var(--border)]">
        <button
          type="button"
          onClick={onAddRow}
          className="flex w-full items-center gap-1.5 px-3 py-2 text-[12px] font-medium text-[var(--muted)] transition-colors hover:bg-[var(--background-subtle)] hover:text-[var(--foreground)]"
        >
          <Plus className="h-3.5 w-3.5" />
          <span>New record</span>
        </button>
      </div>
    </div>
  );
}

/** ColumnEditor renames or deletes one property and, for selects, manages its options. */
function ColumnEditor({
  column,
  onRename,
  onDelete,
  onAddOption,
  onDeleteOption,
  onClose,
}: {
  column: MyGoColumnDef;
  onRename: (name: string) => void;
  onDelete: () => void;
  onAddOption: (name: string) => void;
  onDeleteOption: (id: string) => void;
  onClose: () => void;
}) {
  const [name, setName] = useState(column.name);
  const [optionName, setOptionName] = useState("");

  useEffect(() => {
    setName(column.name);
  }, [column.name]);

  return (
    <>
      <div className="fixed inset-0 z-20" onClick={onClose} />
      <div className="absolute left-0 top-7 z-30 w-56 space-y-2 rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--elevated)] p-2.5 text-[12px] shadow-[var(--shadow-lg)]">
        <div className="flex items-center gap-1.5">
          <input
            autoFocus
            value={name}
            onChange={(e) => setName(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") onRename(name);
              if (e.key === "Escape") onClose();
            }}
            className="min-w-0 flex-1 rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1.5 py-1 text-[12px] outline-none focus:border-[var(--accent)]"
          />
          <button
            type="button"
            onClick={() => onRename(name)}
            title="Rename"
            className="rounded-[var(--radius-sm)] p-1 text-[var(--muted)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
          >
            <Pencil className="h-3 w-3" />
          </button>
        </div>

        {column.type === "select" && (
          <div className="space-y-1">
            <div className="text-[10.5px] font-medium uppercase tracking-[0.05em] text-[var(--muted-faint)]">
              Options
            </div>
            <div className="max-h-40 space-y-0.5 overflow-y-auto">
              {(column.options ?? []).map((o) => (
                <div
                  key={o.id}
                  className="flex items-center justify-between gap-1 rounded-[var(--radius-sm)] px-1 py-0.5 hover:bg-[var(--sidebar-hover)]"
                >
                  <span className="truncate text-[11.5px] text-[var(--foreground-soft)]">{o.name}</span>
                  <button
                    type="button"
                    onClick={() => onDeleteOption(o.id)}
                    title="Delete option"
                    className="shrink-0 rounded-[3px] p-0.5 text-[var(--muted-faint)] hover:text-[var(--danger)]"
                  >
                    <X className="h-3 w-3" />
                  </button>
                </div>
              ))}
            </div>
            <input
              value={optionName}
              onChange={(e) => setOptionName(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  onAddOption(optionName);
                  setOptionName("");
                }
              }}
              placeholder="New option…"
              className="w-full rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1.5 py-1 text-[11.5px] outline-none focus:border-[var(--accent)]"
            />
          </div>
        )}

        <button
          type="button"
          onClick={onDelete}
          className="flex w-full items-center gap-1.5 rounded-[var(--radius-sm)] px-1.5 py-1 text-[11.5px] text-[var(--danger)] hover:bg-[var(--sidebar-hover)]"
        >
          <Trash2 className="h-3 w-3" />
          Delete property
        </button>
      </div>
    </>
  );
}
