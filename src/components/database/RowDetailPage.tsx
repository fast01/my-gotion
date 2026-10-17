import React from "react";
import { useQuery } from "@tanstack/react-query";
import {
  WorkspaceService,
  type DatabaseDoc,
  type DatabaseRow,
  type ColumnDef as MyGoColumnDef,
} from "../../mygo";
import { PropertyCell } from "./PropertyCell";
import { Editor } from "../editor/Editor";
import { ArrowLeft, Type, Hash, List, Calendar, CheckSquare } from "lucide-react";

interface RowDetailPageProps {
  database: DatabaseDoc;
  rowId: string;
  onBack: () => void;
  onRefreshDatabase: () => void;
}

const TYPE_ICONS: Record<string, React.ComponentType<{ className?: string }>> = {
  text: Type,
  number: Hash,
  select: List,
  date: Calendar,
  checkbox: CheckSquare,
};

export function RowDetailPage({
  database,
  rowId,
  onBack,
  onRefreshDatabase,
}: RowDetailPageProps) {
  const { data: pageDoc, refetch: refetchPage } = useQuery({
    queryKey: ["page", rowId],
    queryFn: () => WorkspaceService.getPage(rowId),
  });

  const { data: rows = [], refetch: refetchRows } = useQuery({
    queryKey: ["databaseRows", database.id],
    queryFn: () => WorkspaceService.getDatabaseRows(database.id, "", true),
  });

  const currentRow = rows.find((r) => r.id === rowId);

  const handleUpdateProperty = async (colId: string, val: unknown) => {
    if (!currentRow) return;
    let props: Record<string, unknown> = {};
    try {
      if (typeof currentRow.properties === "string") {
        props = JSON.parse(currentRow.properties);
      } else if (currentRow.properties && typeof currentRow.properties === "object") {
        props = currentRow.properties as Record<string, unknown>;
      }
    } catch {
      props = {};
    }

    props[colId] = val;
    await WorkspaceService.updateDatabaseRowProperty(
      database.id,
      rowId,
      currentRow.title,
      props,
    );
    void refetchRows();
    onRefreshDatabase();
  };

  const handleTitleChange = async (newTitle: string) => {
    if (!currentRow) return;
    let props: Record<string, unknown> = {};
    try {
      if (typeof currentRow.properties === "string") {
        props = JSON.parse(currentRow.properties);
      } else if (currentRow.properties && typeof currentRow.properties === "object") {
        props = currentRow.properties as Record<string, unknown>;
      }
    } catch {
      props = {};
    }

    await WorkspaceService.updateDatabaseRowProperty(database.id, rowId, newTitle, props);
    void refetchRows();
    void refetchPage();
    onRefreshDatabase();
  };

  let parsedProps: Record<string, unknown> = {};
  if (currentRow) {
    try {
      if (typeof currentRow.properties === "string") {
        parsedProps = JSON.parse(currentRow.properties);
      } else if (currentRow.properties && typeof currentRow.properties === "object") {
        parsedProps = currentRow.properties as Record<string, unknown>;
      }
    } catch {
      parsedProps = {};
    }
  }

  const title = currentRow?.title || pageDoc?.title || "Untitled";

  return (
    <div className="w-full space-y-6">
      {/* Top Breadcrumb Navigation */}
      <div className="flex items-center gap-2 text-xs text-[var(--muted)] pb-2 border-b border-[var(--border)]">
        <button
          type="button"
          onClick={onBack}
          className="flex items-center gap-1 hover:text-[var(--foreground)] cursor-pointer"
        >
          <ArrowLeft className="w-3.5 h-3.5" />
          <span>{database.title}</span>
        </button>
        <span>/</span>
        <span className="text-[var(--foreground)] font-medium truncate">{title}</span>
      </div>

      {/* Properties Metadata Panel */}
      <div className="bg-[var(--sidebar-bg)] border border-[var(--border)] rounded-lg p-3 space-y-2 max-w-lg">
        <div className="text-[11px] font-semibold text-[var(--muted)] uppercase tracking-wider pb-1 border-b border-[var(--border)]">
          Properties
        </div>

        <div className="space-y-1.5">
          {database.columns
            .filter((c) => c.id !== "title")
            .map((col) => {
              const Icon = TYPE_ICONS[col.type] || Type;
              const val = parsedProps[col.id];
              return (
                <div key={col.id} className="flex items-center text-xs">
                  <div className="w-28 flex items-center gap-1.5 text-[var(--muted)] shrink-0">
                    <Icon className="w-3.5 h-3.5" />
                    <span className="truncate">{col.name}</span>
                  </div>
                  <div className="flex-1 min-w-0">
                    <PropertyCell
                      column={col}
                      value={val}
                      onChange={(newVal) => void handleUpdateProperty(col.id, newVal)}
                    />
                  </div>
                </div>
              );
            })}
        </div>
      </div>

      {/* Page Body Editor */}
      <div className="pt-2">
        <Editor
          key={rowId}
          pageId={rowId}
          title={title}
          initialContent={pageDoc?.blocks}
          onTitleChange={handleTitleChange}
        />
      </div>
    </div>
  );
}
