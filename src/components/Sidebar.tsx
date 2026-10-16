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
} from "lucide-react";
import { type PageNode } from "../mygo";
import { usePageTree, useWorkspaceMutations } from "../hooks/useWorkspace";
import { ThemeToggle } from "./ThemeToggle";

interface SidebarProps {
  selectedPageId: string | null;
  onSelectPage: (id: string) => void;
}

export function Sidebar({ selectedPageId, onSelectPage }: SidebarProps) {
  const [collapsed, setCollapsed] = useState(false);
  const { data: pageTree = [], isLoading } = usePageTree();
  const { createPage, renamePage, deletePage, rebuildIndex } = useWorkspaceMutations();

  if (collapsed) {
    return (
      <div className="w-12 h-screen border-r border-[var(--border)] bg-[var(--sidebar-bg)] flex flex-col items-center py-3 justify-between select-none">
        <button
          onClick={() => setCollapsed(false)}
          className="p-1.5 rounded-md hover:bg-[var(--sidebar-hover)] text-[var(--muted)] hover:text-[var(--foreground)] cursor-pointer"
          title="Expand sidebar"
        >
          <PanelLeft className="w-4 h-4" />
        </button>
        <ThemeToggle />
      </div>
    );
  }

  return (
    <aside className="w-64 h-screen border-r border-[var(--border)] bg-[var(--sidebar-bg)] flex flex-col justify-between select-none text-sm font-sans">
      <div className="flex flex-col flex-1 min-h-0">
        <div className="h-11 px-3 border-b border-[var(--border)] flex items-center justify-between">
          <div className="flex items-center gap-2 font-medium truncate">
            <span className="w-5 h-5 rounded bg-[var(--accent)] text-white text-xs flex items-center justify-center font-bold">
              M
            </span>
            <span className="truncate">MyGotion</span>
          </div>
          <div className="flex items-center gap-1">
            <button
              onClick={() => rebuildIndex.mutate()}
              disabled={rebuildIndex.isPending}
              className="p-1 rounded hover:bg-[var(--sidebar-hover)] text-[var(--muted)] hover:text-[var(--foreground)] cursor-pointer"
              title="Rebuild Index (recover SQLite cache)"
            >
              <RefreshCw className={`w-3.5 h-3.5 ${rebuildIndex.isPending ? "animate-spin" : ""}`} />
            </button>
            <button
              onClick={() => setCollapsed(true)}
              className="p-1 rounded hover:bg-[var(--sidebar-hover)] text-[var(--muted)] hover:text-[var(--foreground)] cursor-pointer"
              title="Collapse sidebar"
            >
              <PanelLeftClose className="w-3.5 h-3.5" />
            </button>
          </div>
        </div>

        <div className="p-2">
          <button
            onClick={() => createPage.mutate({ title: "Untitled" })}
            className="w-full py-1.5 px-2 rounded-md hover:bg-[var(--sidebar-hover)] text-[var(--muted)] hover:text-[var(--foreground)] flex items-center gap-2 text-xs font-medium cursor-pointer transition-colors"
          >
            <Plus className="w-4 h-4" />
            <span>New Page</span>
          </button>
        </div>

        <div className="flex-1 overflow-y-auto px-2 space-y-0.5">
          {isLoading ? (
            <div className="p-3 text-xs text-[var(--muted)]">Loading pages...</div>
          ) : pageTree.length === 0 ? (
            <div className="p-3 text-xs text-[var(--muted)] text-center">No pages yet</div>
          ) : (
            pageTree.map((node) => (
              node && (
                <PageTreeItem
                  key={node.id}
                  node={node}
                  depth={0}
                  selectedId={selectedPageId}
                  onSelect={onSelectPage}
                  onCreateChild={(parentId) => createPage.mutate({ parentId, title: "Untitled" })}
                  onRename={(id, title) => renamePage.mutate({ id, title })}
                  onDelete={(id) => deletePage.mutate(id)}
                />
              )
            ))
          )}
        </div>
      </div>

      <div className="p-2 border-t border-[var(--border)] flex items-center justify-between">
        <span className="text-xs text-[var(--muted)]">Scheme 4 Storage</span>
        <ThemeToggle />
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
}

function PageTreeItem({
  node,
  depth,
  selectedId,
  onSelect,
  onCreateChild,
  onRename,
  onDelete,
}: PageTreeItemProps) {
  const [expanded, setExpanded] = useState(false);
  const [isEditing, setIsEditing] = useState(false);
  const [editTitle, setEditTitle] = useState(node.title);

  const hasChildren = node.children && node.children.length > 0;
  const isSelected = selectedId === node.id;

  const handleSaveRename = (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    if (editTitle.trim() && editTitle !== node.title) {
      onRename(node.id, editTitle.trim());
    }
    setIsEditing(false);
  };

  return (
    <div>
      <div
        className={`group flex items-center justify-between py-1 px-1.5 rounded-md cursor-pointer text-xs transition-colors ${
          isSelected
            ? "bg-[var(--sidebar-hover)] text-[var(--foreground)] font-medium"
            : "text-[var(--foreground)] hover:bg-[var(--sidebar-hover)]"
        }`}
        style={{ paddingLeft: `${depth * 12 + 6}px` }}
        onClick={() => !isEditing && onSelect(node.id)}
      >
        <div className="flex items-center gap-1.5 min-w-0 flex-1">
          {hasChildren ? (
            <button
              onClick={(e) => {
                e.stopPropagation();
                setExpanded(!expanded);
              }}
              className="p-0.5 rounded hover:bg-black/10 dark:hover:bg-white/10 text-[var(--muted)]"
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
              className="p-1 rounded hover:bg-black/10 dark:hover:bg-white/10 text-[var(--muted)] hover:text-[var(--foreground)]"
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
              className="p-1 rounded hover:bg-black/10 dark:hover:bg-white/10 text-[var(--muted)] hover:text-[var(--foreground)]"
              title="Add sub-page"
            >
              <Plus className="w-3 h-3" />
            </button>
            <button
              onClick={(e) => {
                e.stopPropagation();
                onDelete(node.id);
              }}
              className="p-1 rounded hover:bg-black/10 dark:hover:bg-white/10 text-rose-500"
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
              />
            )
          ))}
        </div>
      )}
    </div>
  );
}
