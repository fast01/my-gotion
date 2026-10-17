import React, { useState, useMemo } from "react";
import {
  useReactTable,
  getCoreRowModel,
  getSortedRowModel,
  getFilteredRowModel,
  flexRender,
  type SortingState,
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
}

const TYPE_ICONS: Record<string, React.ComponentType<{ className?: string }>> = {
  text: Type,
  number: Hash,
  select: List,
  date: Calendar,
  checkbox: CheckSquare,
};

export function DatabaseView({
  database,
  rows,
  onOpenRow,
  onRefresh,
  onRenameDatabase,
}: DatabaseViewProps) {
  const [sorting, setSorting] = useState<SortingState>([]);
  const [globalFilter, setGlobalFilter] = useState("");
  const [newColOpen, setNewColOpen] = useState(false);
  const [newColName, setNewColName] = useState("");
  const [newColType, setNewColType] = useState<ColumnType>("text");

  const handleUpdateRowProperty = async (row: DatabaseRow, columnId: string, val: unknown) => {
    let currentProps: Record<string, unknown> = {};
    try {
      if (typeof row.properties === "string") {
        currentProps = JSON.parse(row.properties);
      } else if (row.properties && typeof row.properties === "object") {
        currentProps = row.properties as Record<string, unknown>;
      }
    } catch {
      currentProps = {};
    }

    currentProps[columnId] = val;
    await WorkspaceService.updateDatabaseRowProperty(database.id, row.id, row.title, currentProps);
    onRefresh();
  };

  const handleUpdateRowTitle = async (row: DatabaseRow, newTitle: string) => {
    let currentProps: Record<string, unknown> = {};
    try {
      if (typeof row.properties === "string") {
        currentProps = JSON.parse(row.properties);
      } else if (row.properties && typeof row.properties === "object") {
        currentProps = row.properties as Record<string, unknown>;
      }
    } catch {
      currentProps = {};
    }
    await WorkspaceService.updateDatabaseRowProperty(database.id, row.id, newTitle, currentProps);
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
        newColType === "select"
          ? [
              { id: "opt-1", name: "Option 1", color: "blue" },
              { id: "opt-2", name: "Option 2", color: "green" },
            ]
          : undefined,
    };

    const updatedCols = [...database.columns, newCol];
    await WorkspaceService.updateDatabaseColumns(database.id, updatedCols);
    setNewColName("");
    setNewColOpen(false);
    onRefresh();
  };

  // Build TanStack Table column definitions
  const columns = useMemo<TanStackColumnDef<DatabaseRow>[]>(() => {
    const cols: TanStackColumnDef<DatabaseRow>[] = [
      {
        id: "title",
        accessorKey: "title",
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
                  if (e.target.value !== r.title) {
                    void handleUpdateRowTitle(r, e.target.value);
                  }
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
        cols.push({
          id: col.id,
          size: col.type === "checkbox" ? 88 : col.type === "date" ? 148 : 180,
          header: () => (
            <div className="flex items-center gap-1.5">
              <Icon className="h-3 w-3 shrink-0" />
              <span className="truncate">{col.name}</span>
            </div>
          ),
          cell: ({ row }) => {
            const r = row.original;
            let props: Record<string, unknown> = {};
            try {
              if (typeof r.properties === "string") {
                props = JSON.parse(r.properties);
              } else if (r.properties && typeof r.properties === "object") {
                props = r.properties as Record<string, unknown>;
              }
            } catch {
              props = {};
            }
            const val = props[col.id];
            return (
              <PropertyCell
                column={col}
                value={val}
                onChange={(newVal) => void handleUpdateRowProperty(r, col.id, newVal)}
              />
            );
          },
        });
      });

    // Action column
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
  }, [database.columns, onOpenRow]);

  const table = useReactTable({
    data: rows,
    columns,
    state: {
      sorting,
      globalFilter,
    },
    onSortingChange: setSorting,
    onGlobalFilterChange: setGlobalFilter,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
  });

  return (
    <div className="w-full">
      <div className="mb-5 space-y-3">
        <input
          type="text"
          value={database.title}
          onChange={(e) => onRenameDatabase?.(e.target.value)}
          placeholder="Untitled Database"
          className="w-full border-none bg-transparent text-[32px] font-bold leading-tight tracking-[-0.025em] text-[var(--foreground)] outline-none placeholder:text-[var(--muted-faint)]"
        />

        <div className="flex items-center justify-between gap-3">
          <div className="flex w-full max-w-[15rem] items-center gap-1.5 rounded-[var(--radius-md)] border border-transparent bg-[var(--background-subtle)] px-2 py-[5px] transition-colors focus-within:border-[var(--border-strong)] focus-within:bg-[var(--background)]">
            <Search className="h-3 w-3 shrink-0 text-[var(--muted-faint)]" />
            <input
              type="text"
              value={globalFilter}
              onChange={(e) => setGlobalFilter(e.target.value)}
              placeholder="Filter records…"
              className="min-w-0 flex-1 border-none bg-transparent text-[12px] outline-none placeholder:text-[var(--muted-faint)]"
            />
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
                        className="border-r border-[var(--border)] px-2.5 py-2 font-normal last:border-r-0 select-none"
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
                                <ArrowUpDown className="h-3 w-3 opacity-0 transition-opacity group-hover:opacity-40" />
                              )}
                            </span>
                          )}
                        </div>
                      </th>
                    );
                  })}
                </tr>
              ))}
            </thead>

            <tbody>
              {table.getRowModel().rows.length === 0 ? (
                <tr>
                  <td colSpan={columns.length} className="px-3 py-12 text-center">
                    <div className="text-[12.5px] font-medium text-[var(--foreground-soft)]">
                      No records yet
                    </div>
                    <div className="mt-1 text-[11.5px] text-[var(--muted)]">
                      Add your first row to start filling this table.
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
