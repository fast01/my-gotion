import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, ChevronDown, Loader2, Pencil, Plus } from "lucide-react";
import { WorkspaceService, type WorkspaceInfo } from "../../lib/api";
import { useToast } from "../ui/Toast";

interface WorkspaceSwitcherProps {
  /** Called after a workspace switch completed and the cache was cleared. */
  onSwitched?: () => void;
}

/**
 * WorkspaceSwitcher replaces the static sidebar title with the active
 * workspace and a menu to create, rename and switch workspaces.
 */
export function WorkspaceSwitcher({ onSwitched }: WorkspaceSwitcherProps) {
  const queryClient = useQueryClient();
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [draft, setDraft] = useState("");
  const [creating, setCreating] = useState(false);
  const [newName, setNewName] = useState("");
  const rootRef = useRef<HTMLDivElement | null>(null);

  const { data: workspaces = [], isLoading } = useQuery<WorkspaceInfo[]>({
    queryKey: ["workspaces"],
    queryFn: () => WorkspaceService.listWorkspaces(),
  });
  const active = workspaces.find((workspace) => workspace.active) ?? workspaces[0];

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) {
        setOpen(false);
        setEditingId(null);
        setCreating(false);
      }
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setOpen(false);
        setEditingId(null);
        setCreating(false);
      }
    };
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  const switchTo = useMutation({
    mutationFn: async (workspace: WorkspaceInfo) => {
      await WorkspaceService.switchWorkspace(workspace.id);
      return workspace;
    },
    onSuccess: (workspace) => {
      setOpen(false);
      setEditingId(null);
      setCreating(false);
      toast.show(`Switched to ${workspace.name}`, {
        tone: "success",
        detail: workspace.path,
      });
      // The app clears the query cache and resets the view here: every cached
      // page belongs to the workspace that was just closed.
      onSwitched?.();
    },
    onError: (err) =>
      toast.show("Could not switch workspace", {
        tone: "error",
        detail: err instanceof Error ? err.message : String(err),
      }),
  });

  const renameWorkspace = useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) =>
      WorkspaceService.renameWorkspace(id, name),
    onSuccess: (workspace) => {
      void queryClient.invalidateQueries({ queryKey: ["workspaces"] });
      toast.show(`Renamed to ${workspace.name}`, { tone: "success" });
    },
    onError: (err) =>
      toast.show("Could not rename workspace", {
        tone: "error",
        detail: err instanceof Error ? err.message : String(err),
      }),
  });

  const createWorkspace = useMutation({
    mutationFn: (name: string) => WorkspaceService.createWorkspace(name),
    onSuccess: (workspace) => {
      void queryClient.invalidateQueries({ queryKey: ["workspaces"] });
      setNewName("");
      setCreating(false);
      toast.show(`Created ${workspace.name}`, { tone: "success", detail: workspace.path });
    },
    onError: (err) =>
      toast.show("Could not create workspace", {
        tone: "error",
        detail: err instanceof Error ? err.message : String(err),
      }),
  });

  const commitRename = (workspace: WorkspaceInfo) => {
    const next = draft.trim();
    setEditingId(null);
    if (next && next !== workspace.name) renameWorkspace.mutate({ id: workspace.id, name: next });
  };

  const selectWorkspace = (workspace: WorkspaceInfo) => {
    if (workspace.active) {
      setOpen(false);
      return;
    }
    switchTo.mutate(workspace);
  };

  return (
    <div className="relative min-w-0 flex-1" ref={rootRef}>
      <button
        type="button"
        onClick={() => setOpen((value) => !value)}
        aria-haspopup="menu"
        aria-expanded={open}
        title={active ? `${active.name} — ${active.path}` : "Workspaces"}
        className="flex w-full min-w-0 items-center gap-2 rounded-[var(--radius-sm)] px-1 py-0.5 text-left transition-colors hover:bg-[var(--sidebar-hover)]"
      >
        <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--foreground)] text-[11px] font-semibold text-[var(--background)]">
          M
        </span>
        <span className="min-w-0 flex-1">
          <span className="flex min-w-0 items-center gap-1">
            <span className="truncate text-[12.5px] font-semibold leading-tight text-[var(--foreground)]">
              {active?.name ?? "MyGotion"}
            </span>
            <ChevronDown className="h-3 w-3 shrink-0 text-[var(--muted)]" />
          </span>
          <span className="block truncate text-[10.5px] leading-tight text-[var(--muted)]">
            {isLoading ? "Loading workspaces…" : active?.path ?? "Local workspace"}
          </span>
        </span>
      </button>

      {open && (
        <div
          role="menu"
          aria-label="Workspaces"
          className="absolute left-0 top-full z-40 mt-1 w-[236px] rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--elevated)] p-1 shadow-[var(--shadow-lg)]"
        >
          <div className="px-2 pb-1 pt-1 text-[10px] font-semibold uppercase tracking-[0.06em] text-[var(--muted-faint)]">
            Workspaces
          </div>

          <div className="max-h-64 overflow-y-auto">
            {workspaces.map((workspace) => {
              const editing = editingId === workspace.id;
              const switching = switchTo.isPending && switchTo.variables?.id === workspace.id;
              return (
                <div
                  key={workspace.id}
                  className="group flex items-center gap-0.5 rounded-[var(--radius-sm)] hover:bg-[var(--sidebar-hover)]"
                >
                  {editing ? (
                    <input
                      autoFocus
                      value={draft}
                      onChange={(event) => setDraft(event.target.value)}
                      onBlur={() => commitRename(workspace)}
                      onKeyDown={(event) => {
                        if (event.key === "Enter") commitRename(workspace);
                        if (event.key === "Escape") setEditingId(null);
                      }}
                      className="m-0.5 min-w-0 flex-1 rounded border border-[var(--accent)] bg-[var(--background)] px-1.5 py-1 text-[12px] outline-none"
                    />
                  ) : (
                    <>
                      <button
                        type="button"
                        role="menuitem"
                        disabled={switchTo.isPending}
                        onClick={() => selectWorkspace(workspace)}
                        className="flex min-w-0 flex-1 items-start gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left disabled:cursor-progress"
                      >
                        <span className="mt-px flex h-3.5 w-3.5 shrink-0 items-center justify-center">
                          {workspace.active && <Check className="h-3.5 w-3.5 text-[var(--accent)]" />}
                        </span>
                        <span className="min-w-0 flex-1">
                          <span
                            className={`block truncate text-[12px] ${
                              workspace.active
                                ? "font-medium text-[var(--foreground)]"
                                : "text-[var(--foreground-soft)]"
                            }`}
                          >
                            {workspace.name}
                          </span>
                          <span
                            className="block truncate font-mono text-[9.5px] leading-tight text-[var(--muted-faint)]"
                            title={workspace.path}
                          >
                            {workspace.path}
                          </span>
                        </span>
                        {switching && (
                          <Loader2 className="mt-0.5 h-3 w-3 shrink-0 animate-spin text-[var(--muted)]" />
                        )}
                      </button>
                      <button
                        type="button"
                        title={`Rename ${workspace.name}`}
                        onClick={() => {
                          setEditingId(workspace.id);
                          setDraft(workspace.name);
                        }}
                        className="mr-0.5 rounded p-0.5 text-[var(--muted)] opacity-0 transition-opacity hover:bg-black/[0.06] hover:text-[var(--foreground)] group-hover:opacity-100 dark:hover:bg-white/10"
                      >
                        <Pencil className="h-3 w-3" />
                      </button>
                    </>
                  )}
                </div>
              );
            })}
          </div>

          <div className="my-1 h-px bg-[var(--border)]" />

          {creating ? (
            <div className="flex items-center gap-1 px-1 pb-1">
              <input
                autoFocus
                value={newName}
                placeholder="Workspace name"
                onChange={(event) => setNewName(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === "Enter") createWorkspace.mutate(newName);
                  if (event.key === "Escape") {
                    setCreating(false);
                    setNewName("");
                  }
                }}
                className="min-w-0 flex-1 rounded border border-[var(--accent)] bg-[var(--background)] px-1.5 py-1 text-[12px] outline-none placeholder:text-[var(--muted-faint)]"
              />
              <button
                type="button"
                onClick={() => createWorkspace.mutate(newName)}
                disabled={createWorkspace.isPending}
                className="rounded-[var(--radius-sm)] bg-[var(--accent)] px-2 py-1 text-[11px] font-medium text-white disabled:opacity-50"
              >
                {createWorkspace.isPending ? "Creating…" : "Create"}
              </button>
            </div>
          ) : (
            <button
              type="button"
              role="menuitem"
              onClick={() => {
                setCreating(true);
                setNewName("");
              }}
              className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[12px] text-[var(--foreground-soft)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            >
              <Plus className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
              <span>New workspace…</span>
            </button>
          )}
        </div>
      )}
    </div>
  );
}
