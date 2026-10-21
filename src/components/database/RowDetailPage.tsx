import React from "react";
import { useQuery } from "@tanstack/react-query";
import {
  WorkspaceService,
  type DatabaseDoc,
  type DatabaseRow,
  type ColumnDef as MyGoColumnDef,
} from "../../lib/api";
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
    <div className="w-full">
      <div className="mb-6 flex items-center gap-1.5 text-[12px] text-[var(--muted)]">
        <button
          type="button"
          onClick={onBack}
          className="flex items-center gap-1 rounded-[var(--radius-sm)] px-1 py-0.5 transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
        >
          <ArrowLeft className="h-3 w-3" />
          <span>{database.title}</span>
        </button>
        <span className="text-[var(--muted-faint)]">/</span>
        <span className="truncate font-medium text-[var(--foreground)]">{title}</span>
      </div>

      <div className="mb-6 max-w-lg space-y-1.5 rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--background-subtle)] px-3 py-2.5">
        <div className="pb-1.5 text-[10.5px] font-semibold uppercase tracking-[0.06em] text-[var(--muted)]">
          Properties
        </div>

        {database.columns
          .filter((c) => c.id !== "title")
          .map((col) => {
            const Icon = TYPE_ICONS[col.type] || Type;
            const val = parsedProps[col.id];
            return (
              <div key={col.id} className="flex items-center gap-2">
                <div className="flex w-[7.5rem] shrink-0 items-center gap-1.5 text-[11.5px] text-[var(--muted)]">
                  <Icon className="h-3 w-3 shrink-0" />
                  <span className="truncate">{col.name}</span>
                </div>
                <div className="min-w-0 flex-1">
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

      <Editor
        key={rowId}
        pageId={rowId}
        title={title}
        initialContent={pageDoc?.blocks}
        schemaVersion={pageDoc?.schemaVersion}
        onTitleChange={handleTitleChange}
      />
    </div>
  );
}
