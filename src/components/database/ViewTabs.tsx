import React, { useState } from "react";
import {
  CalendarDays,
  Kanban,
  LayoutGrid,
  MoreHorizontal,
  Pencil,
  Plus,
  Star,
  Table2,
  Trash2,
} from "lucide-react";
import type { DatabaseView, ViewType } from "../../lib/api";
import { SUPPORTED_VIEW_TYPES, VIEW_TYPE_LABELS } from "./viewState";

type IconComponent = React.ComponentType<{ className?: string }>;

const VIEW_TYPE_ICONS: Record<string, IconComponent> = {
  table: Table2,
  kanban: Kanban,
  calendar: CalendarDays,
  gallery: LayoutGrid,
};

export interface ViewTabsProps {
  views: DatabaseView[];
  activeViewId: string;
  defaultViewId: string;
  onSelect: (viewId: string) => void;
  onCreate: (name: string, type: ViewType) => Promise<boolean>;
  onRename: (viewId: string, name: string) => Promise<boolean>;
  onDelete: (viewId: string) => Promise<boolean>;
  onSetDefault: (viewId: string) => Promise<boolean>;
}

export function ViewTabs({
  views,
  activeViewId,
  defaultViewId,
  onSelect,
  onCreate,
  onRename,
  onDelete,
  onSetDefault,
}: ViewTabsProps) {
  const [addOpen, setAddOpen] = useState(false);
  const [newName, setNewName] = useState("");
  const [newType, setNewType] = useState<ViewType>("table");
  const [addError, setAddError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [menuViewId, setMenuViewId] = useState<string | null>(null);
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [renameValue, setRenameValue] = useState("");

  const closeAdd = () => {
    setAddOpen(false);
    setNewName("");
    setNewType("table");
    setAddError(null);
    setBusy(false);
  };

  const submitAdd = async () => {
    const trimmed = newName.trim();
    if (!trimmed) {
      setAddError("Give the view a name.");
      return;
    }
    if (views.some((view) => view.name.toLowerCase() === trimmed.toLowerCase())) {
      setAddError("A view with that name already exists.");
      return;
    }
    setBusy(true);
    setAddError(null);
    const created = await onCreate(trimmed, newType);
    setBusy(false);
    if (created) closeAdd();
  };

  const startRename = (view: DatabaseView) => {
    setMenuViewId(null);
    setRenamingId(view.id);
    setRenameValue(view.name);
  };

  const commitRename = async (view: DatabaseView) => {
    const trimmed = renameValue.trim();
    setRenamingId(null);
    if (!trimmed || trimmed === view.name) return;
    await onRename(view.id, trimmed);
  };

  return (
    <div className="flex min-w-0 items-center justify-between gap-2 border-b border-[var(--border)] pb-1.5">
      <div className="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto">
        {views.map((view) => {
          const Icon = VIEW_TYPE_ICONS[view.type] ?? Table2;
          const active = view.id === activeViewId;
          return (
            <div
              key={view.id}
              className={`group/tab relative flex shrink-0 items-center rounded-[var(--radius-md)] border transition-colors ${
                active
                  ? "border-[var(--border-strong)] bg-[var(--background-subtle)] text-[var(--foreground)]"
                  : "border-transparent text-[var(--muted)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
              }`}
            >
              {renamingId === view.id ? (
                <div className="flex items-center gap-1 px-2 py-1">
                  <Icon className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
                  <input
                    autoFocus
                    value={renameValue}
                    onChange={(event) => setRenameValue(event.target.value)}
                    onBlur={() => void commitRename(view)}
                    onKeyDown={(event) => {
                      if (event.key === "Enter") {
                        event.preventDefault();
                        void commitRename(view);
                      }
                      if (event.key === "Escape") setRenamingId(null);
                    }}
                    className="w-28 rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-1 py-0.5 text-[12px] outline-none focus:border-[var(--accent)]"
                  />
                </div>
              ) : (
                <button
                  type="button"
                  onClick={() => onSelect(view.id)}
                  title={`${VIEW_TYPE_LABELS[view.type] ?? view.type} view`}
                  className="flex min-w-0 items-center gap-1.5 py-1 pl-2 pr-1 text-[12px] font-medium"
                >
                  <Icon className="h-3.5 w-3.5 shrink-0" />
                  <span className="max-w-[10rem] truncate">{view.name}</span>
                  {view.id === defaultViewId && (
                    <span className="rounded-[3px] bg-[var(--accent-soft)] px-1 py-px text-[9px] font-semibold uppercase tracking-[0.04em] text-[var(--accent)]">
                      Default
                    </span>
                  )}
                </button>
              )}
              <button
                type="button"
                onClick={() => setMenuViewId(menuViewId === view.id ? null : view.id)}
                title="View options"
                className={`mr-0.5 shrink-0 rounded-[3px] p-0.5 text-[var(--muted-faint)] transition-opacity hover:bg-black/[0.06] hover:text-[var(--foreground)] focus-visible:opacity-100 dark:hover:bg-white/[0.08] ${
                  active || menuViewId === view.id ? "opacity-100" : "opacity-0 group-hover/tab:opacity-100"
                }`}
              >
                <MoreHorizontal className="h-3.5 w-3.5" />
              </button>

              {menuViewId === view.id && (
                <>
                  <div className="fixed inset-0 z-20" onClick={() => setMenuViewId(null)} />
                  <div className="absolute left-0 top-8 z-30 w-48 rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--elevated)] p-1 text-[12px] shadow-[var(--shadow-lg)]">
                    <button
                      type="button"
                      onClick={() => startRename(view)}
                      className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[var(--foreground-soft)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
                    >
                      <Pencil className="h-3.5 w-3.5" />
                      Rename
                    </button>
                    <button
                      type="button"
                      disabled={view.id === defaultViewId}
                      onClick={() => {
                        setMenuViewId(null);
                        void onSetDefault(view.id);
                      }}
                      className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[var(--foreground-soft)] enabled:hover:bg-[var(--sidebar-hover)] enabled:hover:text-[var(--foreground)] disabled:cursor-default disabled:opacity-50"
                    >
                      <Star className={`h-3.5 w-3.5 ${view.id === defaultViewId ? "text-[var(--accent)]" : ""}`} />
                      {view.id === defaultViewId ? "Default view" : "Set as default"}
                    </button>
                    <button
                      type="button"
                      disabled={views.length <= 1}
                      title={views.length <= 1 ? "At least one view is required" : undefined}
                      onClick={() => {
                        setMenuViewId(null);
                        void onDelete(view.id);
                      }}
                      className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[var(--danger)] enabled:hover:bg-[var(--sidebar-hover)] disabled:cursor-default disabled:opacity-50"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                      Delete view
                    </button>
                  </div>
                </>
              )}
            </div>
          );
        })}
      </div>

      <div className="relative shrink-0">
        <button
          type="button"
          onClick={() => {
            if (addOpen) {
              closeAdd();
            } else {
              setAddOpen(true);
            }
          }}
          title="Add view"
          className="flex items-center gap-1 rounded-[var(--radius-md)] px-1.5 py-1 text-[12px] font-medium text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
        >
          <Plus className="h-3.5 w-3.5" />
          <span className="hidden sm:inline">View</span>
        </button>

        {addOpen && (
          <>
            <div className="fixed inset-0 z-20" onClick={closeAdd} />
            <div className="absolute right-0 top-9 z-30 w-60 space-y-2.5 rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--elevated)] p-3 text-[12px] shadow-[var(--shadow-lg)]">
              <div className="text-[10.5px] font-semibold uppercase tracking-[0.06em] text-[var(--muted)]">
                New view
              </div>
              <input
                autoFocus
                type="text"
                value={newName}
                onChange={(event) => {
                  setNewName(event.target.value);
                  setAddError(null);
                }}
                onKeyDown={(event) => {
                  if (event.key === "Enter") void submitAdd();
                  if (event.key === "Escape") closeAdd();
                }}
                placeholder="View name"
                className="w-full rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1 text-[12px] outline-none focus:border-[var(--accent)]"
              />
              <select
                value={newType}
                onChange={(event) => setNewType(event.target.value)}
                className="w-full cursor-pointer rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1 text-[12px] outline-none"
              >
                {SUPPORTED_VIEW_TYPES.map((type) => (
                  <option key={type} value={type}>
                    {VIEW_TYPE_LABELS[type] ?? type}
                  </option>
                ))}
              </select>
              {addError && <div className="text-[11px] text-[var(--danger)]">{addError}</div>}
              <div className="flex justify-end gap-1.5 pt-0.5">
                <button
                  type="button"
                  onClick={closeAdd}
                  className="rounded-[var(--radius-sm)] px-2 py-1 text-[11.5px] text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
                >
                  Cancel
                </button>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void submitAdd()}
                  className="rounded-[var(--radius-sm)] bg-[var(--accent)] px-2.5 py-1 text-[11.5px] font-medium text-[var(--accent-contrast)] transition-opacity hover:opacity-90 disabled:opacity-60"
                >
                  Create
                </button>
              </div>
            </div>
          </>
        )}
      </div>
    </div>
  );
}
