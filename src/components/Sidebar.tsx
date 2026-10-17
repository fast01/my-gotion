import React, { useState } from "react";
import {
  ChevronRight,
  ChevronDown,
  FileText,
  Plus,
  Trash2,
  RefreshCw,
  Edit2,
  PanelLeftClose,
  PanelLeft,
  Table2,
  Settings,
} from "lucide-react";
import { WorkspaceService, events, type PageNode, type DatabaseDoc } from "../mygo";
import { usePageTree, useWorkspaceMutations } from "../hooks/useWorkspace";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { ThemeToggle } from "./ThemeToggle";
import { SyncStatusBadge } from "./sync/SyncStatusBadge";

interface SidebarProps {
  selectedPageId: string | null;
  selectedDatabaseId?: string | null;
  onSelectPage: (id: string) => void;
  onSelectDatabase?: (id: string) => void;
  onOpenSettings?: () => void;
}
export function Sidebar({
  selectedPageId,
  selectedDatabaseId,
  onSelectPage,
  onSelectDatabase,
  onOpenSettings,
}: SidebarProps) {
  const [collapsed, setCollapsed] = useState(false);
  const queryClient = useQueryClient();
  const { data: pageTree = [], isLoading } = usePageTree();
  const { createPage, renamePage, deletePage, movePage, rebuildIndex } = useWorkspaceMutations();

  const { data: databases = [] } = useQuery<DatabaseDoc[]>({
    queryKey: ["databases"],
    queryFn: () => WorkspaceService.listDatabases(),
  });

  const createDbMutation = useMutation({
    mutationFn: () => WorkspaceService.createDatabase("Untitled Database"),
    onSuccess: (newDb) => {
      queryClient.invalidateQueries({ queryKey: ["databases"] });
      onSelectDatabase?.(newDb.id);
    },
  });

  React.useEffect(() => {
    const unsub = events.databaseUpdated.on(() => {
      queryClient.invalidateQueries({ queryKey: ["databases"] });
    });
    return unsub;
  }, [queryClient]);
  if (collapsed) {
    return (
      <aside className="w-12 h-screen border-r border-[var(--border)] bg-[var(--sidebar-bg)] flex flex-col items-center py-3 justify-between select-none">
        <button
          onClick={() => setCollapsed(false)}
          className="p-1.5 rounded-md hover:bg-[var(--sidebar-hover)] text-[var(--muted)] hover:text-[var(--foreground)]"
          title="Expand sidebar"
        >
          <PanelLeft className="w-4 h-4" />
        </button>
        <ThemeToggle />
      </aside>
    );
  }

  return (
    <aside className="w-64 h-screen border-r border-[var(--border)] bg-[var(--sidebar-bg)] flex flex-col justify-between select-none text-sm font-sans">
      <div className="flex flex-col min-h-0 flex-1">
        {/* Workspace Title & Actions */}
        <div className="p-3 border-b border-[var(--border)] flex items-center justify-between">
          <div className="flex items-center gap-2 font-semibold text-xs tracking-wide uppercase text-[var(--muted)]">
            <div className="w-4 h-4 rounded bg-[var(--accent)] text-white flex items-center justify-center text-[10px] font-bold">
              M
            </div>
            <span>MyGotion Workspace</span>
          </div>
          <div className="flex items-center gap-1">
            <button
              onClick={() => rebuildIndex.mutate()}
              disabled={rebuildIndex.isPending}
              className="p-1 rounded hover:bg-[var(--sidebar-hover)] text-[var(--muted)] hover:text-[var(--foreground)]"
              title="Rebuild SQLite Index"
            >
              <RefreshCw className={`w-3.5 h-3.5 ${rebuildIndex.isPending ? "animate-spin" : ""}`} />
            </button>
            <button
              onClick={() => setCollapsed(true)}
              className="p-1 rounded hover:bg-[var(--sidebar-hover)] text-[var(--muted)] hover:text-[var(--foreground)]"
              title="Collapse sidebar"
            >
              <PanelLeftClose className="w-3.5 h-3.5" />
            </button>
          </div>
        </div>

        {/* Page Tree Navigation Header */}
        <div className="px-3 pt-3 pb-1 flex items-center justify-between text-xs text-[var(--muted)]">
          <span className="font-medium uppercase tracking-wider text-[10px]">Pages</span>
          <button
            onClick={() => createPage.mutate({ parentId: "", title: "Untitled" })}
            className="p-1 rounded hover:bg-[var(--sidebar-hover)] text-[var(--muted)] hover:text-[var(--foreground)] flex items-center gap-1"
            title="Create root page"
          >
            <Plus className="w-3.5 h-3.5" />
          </button>
        </div>

        {/* Hierarchical Page List */}
        <div className="flex-1 overflow-y-auto px-2 py-1 space-y-0.5">
          {isLoading ? (
            <div className="px-3 py-2 text-xs text-[var(--muted)]">Loading workspace...</div>
          ) : pageTree.length === 0 ? (
            <div className="px-3 py-4 text-xs text-[var(--muted)] text-center">
              No pages yet. Click + to create one.
            </div>
          ) : (
            pageTree.map((page) => (
              <PageTreeItem
                key={page.id}
                node={page}
                depth={0}
                selectedId={selectedPageId}
                onSelect={onSelectPage}
                onCreateChild={(parentId) => createPage.mutate({ parentId, title: "Untitled" })}
                onRename={(id, title) => renamePage.mutate({ id, title })}
                onDelete={(id) => deletePage.mutate(id)}
                onMove={(id, newParentId, newSortOrder) =>
                  movePage.mutate({ id, newParentId, newSortOrder })
                }
              />
            ))
          )}

        {/* Databases Navigation Header */}
        <div className="px-3 pt-3 pb-1 flex items-center justify-between text-xs text-[var(--muted)] border-t border-[var(--border)] mt-2">
          <span className="font-medium uppercase tracking-wider text-[10px]">Databases</span>
          <button
            onClick={() => createDbMutation.mutate()}
            className="p-1 rounded hover:bg-[var(--sidebar-hover)] text-[var(--muted)] hover:text-[var(--foreground)] flex items-center gap-1 cursor-pointer"
            title="Create database"
          >
            <Plus className="w-3.5 h-3.5" />
          </button>
        </div>

        {/* Databases List */}
        <div className="px-2 py-1 space-y-0.5">
          {databases.map((db) => {
            const isSelected = selectedDatabaseId === db.id;
            return (
              <div
                key={db.id}
                onClick={() => onSelectDatabase?.(db.id)}
                className={`flex items-center gap-2 py-1 px-2 rounded-md cursor-pointer text-xs transition-colors ${
                  isSelected
                    ? "bg-[var(--sidebar-hover)] text-[var(--foreground)] font-medium"
                    : "text-[var(--foreground)] hover:bg-[var(--sidebar-hover)]"
                }`}
              >
                <Table2 className="w-3.5 h-3.5 text-[var(--muted)] shrink-0" />
                <span className="truncate">{db.title || "Untitled Database"}</span>
              </div>
            );
          })}
        </div>
        </div>
      </div>

      {/* Footer Settings & Theme */}
      <div className="p-2.5 border-t border-[var(--border)] flex items-center justify-between gap-1">
        <SyncStatusBadge onClick={onOpenSettings} />
        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={onOpenSettings}
            className="p-1 rounded hover:bg-[var(--sidebar-hover)] text-[var(--muted)] hover:text-[var(--foreground)] cursor-pointer"
            title="Sync & Storage Settings"
          >
            <Settings className="w-3.5 h-3.5" />
          </button>
          <ThemeToggle />
        </div>
      </div>
    </aside>
  );
}

interface PageTreeItemProps {
  node: PageNode;
  depth: number;
  selectedId: string | null;
  onSelect: (id: string) => void;
  onCreateChild: (parentId: string) => void;
  onRename: (id: string, title: string) => void;
  onDelete: (id: string) => void;
  onMove: (id: string, newParentId: string, newSortOrder: number) => void;
}

type DropPosition = "before" | "inside" | "after" | null;

function PageTreeItem({
  node,
  depth,
  selectedId,
  onSelect,
  onCreateChild,
  onRename,
  onDelete,
  onMove,
}: PageTreeItemProps) {
  const [expanded, setExpanded] = useState(false);
  const [isEditing, setIsEditing] = useState(false);
  const [editTitle, setEditTitle] = useState(node.title);
  const [dropPos, setDropPos] = useState<DropPosition>(null);

  const hasChildren = node.children && node.children.length > 0;
  const isSelected = selectedId === node.id;

  const handleSaveRename = (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    if (editTitle.trim() && editTitle !== node.title) {
      onRename(node.id, editTitle.trim());
    }
    setIsEditing(false);
  };

  const handleDragStart = (e: React.DragEvent) => {
    e.dataTransfer.setData("text/plain", node.id);
    e.dataTransfer.effectAllowed = "move";
  };

  const handleDragOver = (e: React.DragEvent) => {
    e.preventDefault();
    const rect = e.currentTarget.getBoundingClientRect();
    const offsetY = e.clientY - rect.top;
    const height = rect.height;

    if (offsetY < height * 0.25) {
      setDropPos("before");
    } else if (offsetY > height * 0.75) {
      setDropPos("after");
    } else {
      setDropPos("inside");
    }
  };

  const handleDragLeave = () => {
    setDropPos(null);
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    const draggedId = e.dataTransfer.getData("text/plain");
    const pos = dropPos;
    setDropPos(null);

    if (!draggedId || draggedId === node.id) return;

    if (pos === "inside") {
      onMove(draggedId, node.id, Date.now());
      setExpanded(true);
    } else if (pos === "before") {
      onMove(draggedId, node.parentId || "", node.sortOrder - 100);
    } else if (pos === "after") {
      onMove(draggedId, node.parentId || "", node.sortOrder + 100);
    }
  };

  const dropClass =
    dropPos === "inside"
      ? "bg-blue-100/60 dark:bg-blue-900/40 border border-blue-400"
      : dropPos === "before"
      ? "border-t-2 border-blue-500"
      : dropPos === "after"
      ? "border-b-2 border-blue-500"
      : "";

  return (
    <div className="relative">
      <div
        draggable={!isEditing}
        onDragStart={handleDragStart}
        onDragOver={handleDragOver}
        onDragLeave={handleDragLeave}
        onDrop={handleDrop}
        className={`group flex items-center justify-between py-1 px-1.5 rounded-md cursor-pointer text-xs transition-colors ${dropClass} ${
          isSelected
            ? "bg-[var(--sidebar-hover)] text-[var(--foreground)] font-medium"
            : "text-[var(--foreground)] hover:bg-[var(--sidebar-hover)]"
        }`}
        style={{ paddingLeft: `${Math.min(depth, 6) * 12 + 6}px` }}
        onClick={() => !isEditing && onSelect(node.id)}
      >
        <div className="flex items-center gap-1.5 min-w-0 flex-1">
          {hasChildren ? (
            <button
              onClick={(e) => {
                e.stopPropagation();
                setExpanded(!expanded);
              }}
              className="p-0.5 rounded hover:bg-black/10 dark:hover:bg-white/10 text-[var(--muted)] cursor-pointer"
            >
              {expanded ? <ChevronDown className="w-3 h-3" /> : <ChevronRight className="w-3 h-3" />}
            </button>
          ) : (
            <span className="w-4" />
          )}

          <FileText className="w-3.5 h-3.5 text-[var(--muted)] shrink-0" />

          {isEditing ? (
            <form onSubmit={handleSaveRename} className="flex-1" onClick={(e) => e.stopPropagation()}>
              <input
                type="text"
                value={editTitle}
                autoFocus
                onChange={(e) => setEditTitle(e.target.value)}
                onBlur={handleSaveRename}
                className="w-full bg-[var(--background)] border border-[var(--border)] rounded px-1 text-xs outline-none"
              />
            </form>
          ) : (
            <span className="truncate">{node.title || "Untitled"}</span>
          )}
        </div>

        {!isEditing && (
          <div className="opacity-0 group-hover:opacity-100 flex items-center gap-0.5 ml-1 shrink-0">
            <button
              onClick={(e) => {
                e.stopPropagation();
                setIsEditing(true);
                setEditTitle(node.title);
              }}
              className="p-1 rounded hover:bg-black/10 dark:hover:bg-white/10 text-[var(--muted)] hover:text-[var(--foreground)] cursor-pointer"
              title="Rename"
            >
              <Edit2 className="w-3 h-3" />
            </button>
            <button
              onClick={(e) => {
                e.stopPropagation();
                onCreateChild(node.id);
                setExpanded(true);
              }}
              className="p-1 rounded hover:bg-black/10 dark:hover:bg-white/10 text-[var(--muted)] hover:text-[var(--foreground)] cursor-pointer"
              title="Add sub-page"
            >
              <Plus className="w-3 h-3" />
            </button>
            <button
              onClick={(e) => {
                e.stopPropagation();
                onDelete(node.id);
              }}
              className="p-1 rounded hover:bg-black/10 dark:hover:bg-white/10 text-rose-500 cursor-pointer"
              title="Delete page"
            >
              <Trash2 className="w-3 h-3" />
            </button>
          </div>
        )}
      </div>

      {expanded && hasChildren && (
        <div className="space-y-0.5">
          {node.children.map((child) => (
            child && (
              <PageTreeItem
                key={child.id}
                node={child}
                depth={depth + 1}
                selectedId={selectedId}
                onSelect={onSelect}
                onCreateChild={onCreateChild}
                onRename={onRename}
                onDelete={onDelete}
                onMove={onMove}
              />
            )
          ))}
        </div>
      )}
    </div>
  );
}
