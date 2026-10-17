import React, { useState, useMemo, useEffect, useRef } from "react";
import {
  useReactTable,
  getCoreRowModel,
  getSortedRowModel,
  getFilteredRowModel,
  flexRender,
  type SortingState,
  type ColumnFiltersState,
  type ColumnDef as TanStackColumnDef,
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
} from "lucide-react";
import {
  WorkspaceService,
  type DatabaseDoc,
  type DatabaseRow,
  type ColumnDef as MyGoColumnDef,
  type ColumnType,
} from "../../mygo";
import { PropertyCell } from "./PropertyCell";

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

/** parseProps reads a row's property map, tolerating both the string and object shapes. */
function parseProps(row: DatabaseRow): Record<string, unknown> {
  try {
    if (typeof row.properties === "string") {
      return JSON.parse(row.properties) as Record<string, unknown>;
    }
    if (row.properties && typeof row.properties === "object") {
      return row.properties as Record<string, unknown>;
    }
  } catch {
    // A malformed row must not take the whole table down.
  }
  return {};
}

export function DatabaseView({
  database,
  rows,
  onOpenRow,
  onRefresh,
  onRenameDatabase,
  onDeleteDatabase,
}: DatabaseViewProps) {
  const [sorting, setSorting] = useState<SortingState>([]);
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([]);
  const [globalFilter, setGlobalFilter] = useState("");
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [newColOpen, setNewColOpen] = useState(false);
  const [newColName, setNewColName] = useState("");
  const [newColType, setNewColType] = useState<ColumnType>("text");
  const [editingColumn, setEditingColumn] = useState<string | null>(null);
  const [title, setTitle] = useState(database.title);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const titleTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    setTitle(database.title);
  }, [database.title]);

  useEffect(
    () => () => {
      if (titleTimer.current) clearTimeout(titleTimer.current);
    },
    [],
  );

  const commitTitle = (next: string) => {
    setTitle(next);
    if (!onRenameDatabase) return;
    if (titleTimer.current) clearTimeout(titleTimer.current);
    titleTimer.current = setTimeout(() => {
      const trimmed = next.trim();
      if (trimmed && trimmed !== database.title) onRenameDatabase(trimmed);
    }, 400);
  };

  const handleUpdateRowProperty = async (row: DatabaseRow, columnId: string, val: unknown) => {
    const currentProps = { ...parseProps(row), [columnId]: val };
    await WorkspaceService.updateDatabaseRowProperty(database.id, row.id, row.title, currentProps);
    onRefresh();
  };

  const handleUpdateRowTitle = async (row: DatabaseRow, newTitle: string) => {
    await WorkspaceService.updateDatabaseRowProperty(
      database.id,
      row.id,
      newTitle,
      parseProps(row),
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

  const patchColumn = async (colId: string, patch: Partial<MyGoColumnDef>) => {
    const updatedCols = database.columns.map((c) => (c.id === colId ? { ...c, ...patch } : c));
    await WorkspaceService.updateDatabaseColumns(database.id, updatedCols);
    onRefresh();
  };

  const handleDeleteColumn = async (colId: string) => {
    await WorkspaceService.updateDatabaseColumns(
      database.id,
      database.columns.filter((c) => c.id !== colId),
    );
    setEditingColumn(null);
    onRefresh();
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
    await patchColumn(col.id, { options: (col.options ?? []).filter((o) => o.id !== optionId) });
  };

  // Build TanStack Table column definitions. Every column has an accessor so
  // sorting and filtering see the property values, not just the row title.
  const columns = useMemo<TanStackColumnDef<DatabaseRow>[]>(() => {
    const cols: TanStackColumnDef<DatabaseRow>[] = [
      {
        id: "title",
        accessorFn: (row) => row.title,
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
          accessorFn: (row) => parseProps(row)[col.id] ?? "",
          sortingFn: col.type === "number" ? "basic" : col.type === "checkbox" ? "basic" : "alphanumeric",
          filterFn: col.type === "checkbox" ? "equals" : "includesString",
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
                value={parseProps(r)[col.id]}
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
    });

    return cols;
  }, [database.columns, editingColumn, onOpenRow]);

  const table = useReactTable({
    data: rows,
    columns,
    state: { sorting, columnFilters, globalFilter },
    onSortingChange: setSorting,
    onColumnFiltersChange: setColumnFilters,
    onGlobalFilterChange: setGlobalFilter,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
  });

  const activeFilters = columnFilters.filter((f) => f.value !== "" && f.value != null).length;
  const headerGroup = table.getHeaderGroups()[0];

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
              onClick={() => {
                setFiltersOpen((v) => !v);
                if (filtersOpen) setColumnFilters([]);
              }}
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
                onClick={() => setSorting([])}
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

      <div className="overflow-hidden rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--background)]">
        <div className="overflow-x-auto">
          <table className="w-full table-fixed border-collapse text-left text-[12.5px]">
            <colgroup>
              <col style={{ width: "34%" }} />
              {database.columns
                .filter((c) => c.id !== "title")
                .map((col) => (
                  <col
                    key={col.id}
                    style={{
                      width:
                        col.type === "checkbox" ? "76px" : col.type === "date" ? "148px" : "170px",
                    }}
                  />
                ))}
              <col style={{ width: "44px" }} />
            </colgroup>
            <thead>
              {table.getHeaderGroups().map((headerGroup) => (
                <tr
                  key={headerGroup.id}
                  className="border-b border-[var(--border)] bg-[var(--background-subtle)]"
                >
                  {headerGroup.headers.map((header) => {
                    const canSort = header.column.getCanSort();
                    const isSorted = header.column.getIsSorted();
                    return (
                      <th
                        key={header.id}
                        className="group/th border-r border-[var(--border)] px-2.5 py-2 font-normal last:border-r-0 select-none"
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
                      </th>
                    );
                  })}
                </tr>
              ))}
              {filtersOpen && headerGroup && (
                <tr className="border-b border-[var(--border)] bg-[var(--background)]">
                  {headerGroup.headers.map((header) => {
                    const col = database.columns.find((c) => c.id === header.column.id);
                    const filterValue = (header.column.getFilterValue() as string) ?? "";
                    return (
                      <th
                        key={header.id}
                        className="border-r border-[var(--border)] px-2 py-1.5 font-normal last:border-r-0"
                      >
                        {header.column.id === "actions" ? null : col?.type === "select" ? (
                          <select
                            value={filterValue}
                            onChange={(e) => header.column.setFilterValue(e.target.value)}
                            className="w-full cursor-pointer rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1 py-0.5 text-[11px] outline-none focus:border-[var(--accent)]"
                          >
                            <option value="">Any</option>
                            {(col.options ?? []).map((o) => (
                              <option key={o.id} value={o.id}>
                                {o.name}
                              </option>
                            ))}
                          </select>
                        ) : col?.type === "checkbox" ? (
                          <select
                            value={filterValue}
                            onChange={(e) =>
                              header.column.setFilterValue(
                                e.target.value === "" ? undefined : e.target.value === "true",
                              )
                            }
                            className="w-full cursor-pointer rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1 py-0.5 text-[11px] outline-none focus:border-[var(--accent)]"
                          >
                            <option value="">Any</option>
                            <option value="true">Checked</option>
                            <option value="false">Unchecked</option>
                          </select>
                        ) : (
                          <input
                            type="text"
                            value={filterValue}
                            onChange={(e) => header.column.setFilterValue(e.target.value)}
                            placeholder="Filter…"
                            className="w-full rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1.5 py-0.5 text-[11px] outline-none focus:border-[var(--accent)] placeholder:text-[var(--muted-faint)]"
                          />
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
                  <td colSpan={columns.length} className="px-3 py-12 text-center">
                    <div className="text-[12.5px] font-medium text-[var(--foreground-soft)]">
                      {rows.length === 0 ? "No records yet" : "No records match"}
                    </div>
                    <div className="mt-1 text-[11.5px] text-[var(--muted)]">
                      {rows.length === 0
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
            onClick={() => void handleAddRow()}
            className="flex w-full items-center gap-1.5 px-3 py-2 text-[12px] font-medium text-[var(--muted)] transition-colors hover:bg-[var(--background-subtle)] hover:text-[var(--foreground)]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>New record</span>
          </button>
        </div>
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
