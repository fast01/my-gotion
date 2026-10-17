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
          <div className="flex items-center gap-1.5 font-medium text-xs text-[var(--muted)]">
            <Type className="w-3.5 h-3.5" />
            <span>Name</span>
          </div>
        ),
        cell: ({ row }) => {
          const r = row.original;
          return (
            <div className="flex items-center justify-between group py-0.5">
              <input
                type="text"
                defaultValue={r.title}
                onBlur={(e) => {
                  if (e.target.value !== r.title) {
                    void handleUpdateRowTitle(r, e.target.value);
                  }
                }}
                className="w-full bg-transparent border-none text-xs text-[var(--foreground)] outline-none font-medium truncate"
              />
              <button
                type="button"
                onClick={() => onOpenRow(r.id)}
                className="opacity-0 group-hover:opacity-100 flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] bg-black/5 dark:bg-white/10 hover:bg-black/10 text-[var(--foreground)] cursor-pointer transition-opacity shrink-0 ml-1"
                title="Open as page"
              >
                <ExternalLink className="w-3 h-3" />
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
          header: () => (
            <div className="flex items-center gap-1.5 font-medium text-xs text-[var(--muted)]">
              <Icon className="w-3.5 h-3.5" />
              <span>{col.name}</span>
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
        <div className="flex items-center justify-center opacity-0 group-hover:opacity-100 transition-opacity">
          <button
            type="button"
            onClick={() => void handleDeleteRow(row.original.id)}
            className="p-1 rounded hover:bg-black/10 dark:hover:bg-white/10 text-rose-500 cursor-pointer"
            title="Delete row"
          >
            <Trash2 className="w-3.5 h-3.5" />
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
    <div className="w-full space-y-4">
      {/* Database Title & Toolbar */}
      <div className="space-y-3 pb-2 border-b border-[var(--border)]">
        <input
          type="text"
          value={database.title}
          onChange={(e) => onRenameDatabase?.(e.target.value)}
          placeholder="Untitled Database"
          className="text-3xl font-bold tracking-tight text-[var(--foreground)] bg-transparent border-none focus:outline-none w-full"
        />

        <div className="flex items-center justify-between gap-4">
          <div className="flex items-center gap-2 max-w-xs w-full bg-[var(--sidebar-bg)] border border-[var(--border)] rounded-md px-2.5 py-1 text-xs">
            <Search className="w-3.5 h-3.5 text-[var(--muted)] shrink-0" />
            <input
              type="text"
              value={globalFilter}
              onChange={(e) => setGlobalFilter(e.target.value)}
              placeholder="Filter records..."
              className="w-full bg-transparent border-none outline-none text-xs"
            />
          </div>

          <div className="flex items-center gap-2">
            <div className="relative">
              <button
                type="button"
                onClick={() => setNewColOpen(!newColOpen)}
                className="flex items-center gap-1 px-2.5 py-1 rounded-md text-xs font-medium bg-[var(--sidebar-bg)] hover:bg-[var(--sidebar-hover)] border border-[var(--border)] cursor-pointer text-[var(--foreground)]"
              >
                <Plus className="w-3.5 h-3.5" />
                <span>Add Property</span>
              </button>

              {newColOpen && (
                <div className="absolute right-0 top-8 z-30 w-56 rounded-lg border border-[var(--border)] bg-[var(--card)] p-3 shadow-xl space-y-2.5 text-xs">
                  <div className="font-semibold text-[var(--muted)] text-[11px] uppercase tracking-wider">
                    New Property
                  </div>
                  <input
                    type="text"
                    autoFocus
                    value={newColName}
                    onChange={(e) => setNewColName(e.target.value)}
                    placeholder="Property name"
                    className="w-full rounded border border-[var(--border)] bg-[var(--background)] px-2 py-1 outline-none text-xs"
                  />
                  <select
                    value={newColType}
                    onChange={(e) => setNewColType(e.target.value as ColumnType)}
                    className="w-full rounded border border-[var(--border)] bg-[var(--background)] px-2 py-1 outline-none text-xs cursor-pointer"
                  >
                    <option value="text">Text</option>
                    <option value="number">Number</option>
                    <option value="select">Select</option>
                    <option value="date">Date</option>
                    <option value="checkbox">Checkbox</option>
                  </select>
                  <div className="flex justify-end gap-1.5 pt-1">
                    <button
                      type="button"
                      onClick={() => setNewColOpen(false)}
                      className="px-2 py-1 rounded text-xs text-[var(--muted)] hover:bg-black/5 dark:hover:bg-white/5 cursor-pointer"
                    >
                      Cancel
                    </button>
                    <button
                      type="button"
                      onClick={() => void handleAddColumn()}
                      className="px-2 py-1 rounded text-xs bg-[var(--accent)] text-white font-medium hover:opacity-90 cursor-pointer"
                    >
                      Create
                    </button>
                  </div>
                </div>
              )}
            </div>
          </div>
        </div>
      </div>

      {/* TanStack Table Container */}
      <div className="border border-[var(--border)] rounded-lg overflow-x-auto bg-[var(--card)]">
        <table className="w-full border-collapse text-left text-xs">
          <thead>
            {table.getHeaderGroups().map((headerGroup) => (
              <tr key={headerGroup.id} className="border-b border-[var(--border)] bg-[var(--sidebar-bg)]">
                {headerGroup.headers.map((header) => {
                  const canSort = header.column.getCanSort();
                  const isSorted = header.column.getIsSorted();
                  return (
                    <th
                      key={header.id}
                      className="px-3 py-2 border-r border-[var(--border)] last:border-r-0 select-none"
                      style={{ width: header.getSize() }}
                    >
                      <div
                        onClick={header.column.getToggleSortingHandler()}
                        className={`flex items-center justify-between gap-1.5 ${
                          canSort ? "cursor-pointer hover:text-[var(--foreground)]" : ""
                        }`}
                      >
                        {flexRender(header.column.columnDef.header, header.getContext())}
                        {canSort && (
                          <span className="text-[var(--muted)]">
                            {isSorted === "asc" ? (
                              <ArrowUp className="w-3 h-3 text-[var(--accent)]" />
                            ) : isSorted === "desc" ? (
                              <ArrowDown className="w-3 h-3 text-[var(--accent)]" />
                            ) : (
                              <ArrowUpDown className="w-3 h-3 opacity-30" />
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
                <td colSpan={columns.length} className="py-8 text-center text-xs text-[var(--muted)]">
                  No records in this database. Click &ldquo;+ New Row&rdquo; to add one.
                </td>
              </tr>
            ) : (
              table.getRowModel().rows.map((row) => (
                <tr
                  key={row.id}
                  className="group border-b border-[var(--border)] last:border-b-0 hover:bg-[var(--sidebar-hover)]/40 transition-colors"
                >
                  {row.getVisibleCells().map((cell) => (
                    <td
                      key={cell.id}
                      className="px-3 py-1.5 border-r border-[var(--border)] last:border-r-0 align-middle"
                    >
                      {flexRender(cell.column.columnDef.cell, cell.getContext())}
                    </td>
                  ))}
                </tr>
              ))
            )}
          </tbody>
        </table>

        {/* Add Row Button Row */}
        <div className="p-2 bg-[var(--card)] border-t border-[var(--border)]">
          <button
            type="button"
            onClick={() => void handleAddRow()}
            className="flex items-center gap-1.5 px-3 py-1 text-xs text-[var(--muted)] hover:text-[var(--foreground)] rounded hover:bg-[var(--sidebar-hover)] cursor-pointer font-medium"
          >
            <Plus className="w-3.5 h-3.5" />
            <span>New Record</span>
          </button>
        </div>
      </div>
    </div>
  );
}
