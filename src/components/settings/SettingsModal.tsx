import React, { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AppService,
  LogService,
  WorkspaceService,
  type LogInfo,
  type SyncConfig,
  type SystemInfo,
  type TaskProgress,
  type WorkspaceInfo,
} from "../../lib/api";
import { useToast } from "../ui/Toast";
import { useTheme, type ThemeMode } from "../../lib/theme";
import { useEditorPrefs, type EditorFontSize } from "../../lib/editorPrefs";
import {
  AlertCircle,
  Check,
  Cloud,
  Database,
  FileText,
  Info,
  Laptop,
  Layers,
  Loader2,
  Moon,
  Pencil,
  Plus,
  RefreshCw,
  RotateCcw,
  Settings,
  Sun,
  Trash2,
  Type,
  X,
} from "lucide-react";
import {
  Field,
  GHOST_BUTTON_CLASS,
  PRIMARY_BUTTON_CLASS,
  SECONDARY_BUTTON_CLASS,
  errorText,
} from "../portability/DialogShell";

interface SettingsModalProps {
  open: boolean;
  onClose: () => void;
  onWorkspaceSwitched?: () => void;
}

type SectionId = "appearance" | "editor" | "sync" | "workspaces" | "data" | "logs" | "about";

const SECTIONS: {
  id: SectionId;
  label: string;
  blurb: string;
  icon: React.ComponentType<{ className?: string }>;
}[] = [
  {
    id: "appearance",
    label: "Appearance",
    blurb: "Choose how MyGotion looks. The sidebar toggle follows this choice.",
    icon: Sun,
  },
  {
    id: "editor",
    label: "Editor",
    blurb: "Reading size and spell check for page content.",
    icon: Type,
  },
  {
    id: "sync",
    label: "Sync",
    blurb: "Back up this workspace to a WebDAV server or a GitHub repository.",
    icon: Cloud,
  },
  {
    id: "workspaces",
    label: "Workspaces",
    blurb: "Each workspace keeps its own pages, databases and sync settings.",
    icon: Layers,
  },
  {
    id: "data",
    label: "Data",
    blurb: "Maintenance for the local index, trash and background tasks.",
    icon: Database,
  },
  {
    id: "logs",
    label: "Logs",
    blurb: "Inspect the log file and raise the level while debugging.",
    icon: FileText,
  },
  {
    id: "about",
    label: "About",
    blurb: "Build information and where your data lives.",
    icon: Info,
  },
];

const THEME_OPTIONS: { value: ThemeMode; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { value: "light", label: "Light", icon: Sun },
  { value: "dark", label: "Dark", icon: Moon },
  { value: "system", label: "System", icon: Laptop },
];

const FONT_SIZE_OPTIONS: { value: EditorFontSize; label: string; px: string }[] = [
  { value: "small", label: "Small", px: "15 px" },
  { value: "default", label: "Default", px: "16 px" },
  { value: "large", label: "Large", px: "18 px" },
];

const EMPTY_CONFIG: SyncConfig = {
  provider: "webdav",
  url: "",
  username: "",
  password: "",
  remotePath: "/mygotion",
  enabled: false,
  githubToken: "",
  githubOwner: "",
  githubRepo: "",
  githubBranch: "main",
  githubApiUrl: "",
};

// The backend gate mirrored by the Test connection button: WebDAV needs a
// URL, GitHub needs an owner, repository and token.

const DIALOG_INPUT_CLASS =
  "w-full rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1.5 text-[13px] outline-none transition-colors focus:border-[var(--accent)]";

const MONO_INPUT_CLASS = `${DIALOG_INPUT_CLASS} font-mono`;

const TASK_STATUS_LABEL: Record<string, string> = {
  running: "Running",
  pending: "Queued",
  completed: "Completed",
  done: "Done",
  failed: "Failed",
  error: "Error",
  cancelled: "Cancelled",
};

const TASK_STATUS_CLASS: Record<string, string> = {
  running: "text-[var(--accent)]",
  completed: "text-[var(--success)]",
  done: "text-[var(--success)]",
  failed: "text-[var(--danger)]",
  error: "text-[var(--danger)]",
  cancelled: "text-[var(--muted)]",
};

interface TestState {
  loading: boolean;
  success?: boolean;
  latency?: number;
  error?: string;
}

function taskTimestamp(value: number): string {
  if (!value) return "";
  return new Date(value).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

export function SettingsModal({ open, onClose, onWorkspaceSwitched }: SettingsModalProps) {
  const queryClient = useQueryClient();
  const toast = useToast();
  const [theme, setTheme] = useTheme();
  const { fontSize, setFontSize, spellcheck, setSpellcheck } = useEditorPrefs();
  const [section, setSection] = useState<SectionId>("appearance");

  // Sync form state lives here, not in the section, so moving between sections
  // and back does not discard unsaved edits.
  const [syncForm, setSyncForm] = useState<SyncConfig>(EMPTY_CONFIG);
  const [testStatus, setTestStatus] = useState<TestState | null>(null);
  const [syncing, setSyncing] = useState(false);

  // Workspace editing state.
  const [editingWorkspaceId, setEditingWorkspaceId] = useState<string | null>(null);
  const [workspaceDraft, setWorkspaceDraft] = useState("");
  const [newWorkspaceName, setNewWorkspaceName] = useState("");

  const [confirmEmptyTrash, setConfirmEmptyTrash] = useState(false);

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);
  // Every open starts on Appearance; transient affordances never survive a close.
  useEffect(() => {
    if (open) return;
    setSection("appearance");
    setTestStatus(null);
    setConfirmEmptyTrash(false);
    setEditingWorkspaceId(null);
    setNewWorkspaceName("");
  }, [open]);

  useEffect(() => {
    if (section !== "data") setConfirmEmptyTrash(false);
  }, [section]);

  const {
    data: syncConfig,
    isLoading: syncConfigLoading,
    isError: syncConfigFailed,
  } = useQuery<SyncConfig>({
    queryKey: ["syncConfig"],
    queryFn: () => WorkspaceService.getSyncConfig(),
    enabled: open && section === "sync",
  });

  useEffect(() => {
    if (syncConfig) setSyncForm(syncConfig);
  }, [syncConfig]);

  const {
    data: workspaces = [],
    isLoading: workspacesLoading,
    isError: workspacesFailed,
  } = useQuery<WorkspaceInfo[]>({
    queryKey: ["workspaces"],
    queryFn: () => WorkspaceService.listWorkspaces(),
    enabled: open && (section === "workspaces" || section === "about"),
  });
  const activeWorkspace = workspaces.find((workspace) => workspace.active) ?? workspaces[0];

  const {
    data: recentTasks = [],
    isLoading: tasksLoading,
    isError: tasksFailed,
  } = useQuery<TaskProgress[]>({
    queryKey: ["recentTasks"],
    queryFn: () => WorkspaceService.listRecentTasks(),
    enabled: open && section === "data",
  });

  const {
    data: appInfo,
    isLoading: appInfoLoading,
    isError: appInfoFailed,
  } = useQuery<SystemInfo>({
    queryKey: ["appInfo"],
    queryFn: () => AppService.info(),
    enabled: open && section === "about",
  });

  const {
    data: logInfo,
    isLoading: logInfoLoading,
  } = useQuery<LogInfo>({
    queryKey: ["logInfo"],
    queryFn: () => LogService.info(),
    enabled: open && section === "logs",
  });

  const saveSync = useMutation({
    mutationFn: (cfg: SyncConfig) => WorkspaceService.saveSyncConfig(cfg),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["syncConfig"] });
      void queryClient.invalidateQueries({ queryKey: ["syncStatus"] });
      toast.show("Sync settings saved", { tone: "success" });
    },
    onError: (err) =>
      toast.show("Could not save sync settings", { tone: "error", detail: errorText(err) }),
  });

  const setLogLevel = useMutation({
    mutationFn: (level: string) => LogService.setLevel(level),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["logInfo"] });
      toast.show("Log level updated", { tone: "success" });
    },
    onError: (err) =>
      toast.show("Could not change the log level", { tone: "error", detail: errorText(err) }),
  });

  const openLogs = async () => {
    try {
      await LogService.openFolder();
    } catch (err) {
      toast.show("Could not open the log folder", { tone: "error", detail: errorText(err) });
    }
  };

  const switchTo = useMutation({
    mutationFn: async (workspace: WorkspaceInfo) => {
      await WorkspaceService.switchWorkspace(workspace.id);
      return workspace;
    },
    onSuccess: (workspace) => {
      void queryClient.invalidateQueries({ queryKey: ["workspaces"] });
      toast.show(`Switched to ${workspace.name}`, { tone: "success", detail: workspace.path });
      // App clears the query cache and closes this panel: every cached page
      // belongs to the workspace that was just closed.
      onWorkspaceSwitched?.();
    },
    onError: (err) =>
      toast.show("Could not switch workspace", { tone: "error", detail: errorText(err) }),
  });

  const renameWorkspace = useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) =>
      WorkspaceService.renameWorkspace(id, name),
    onSuccess: (workspace) => {
      void queryClient.invalidateQueries({ queryKey: ["workspaces"] });
      toast.show(`Renamed to ${workspace.name}`, { tone: "success" });
    },
    onError: (err) =>
      toast.show("Could not rename workspace", { tone: "error", detail: errorText(err) }),
  });

  const createWorkspace = useMutation({
    mutationFn: (name: string) => WorkspaceService.createWorkspace(name),
    onSuccess: (workspace) => {
      void queryClient.invalidateQueries({ queryKey: ["workspaces"] });
      setNewWorkspaceName("");
      toast.show(`Created ${workspace.name}`, { tone: "success", detail: workspace.path });
    },
    onError: (err) =>
      toast.show("Could not create workspace", { tone: "error", detail: errorText(err) }),
  });

  const rebuildIndex = useMutation({
    mutationFn: () => WorkspaceService.rebuildIndex(),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["pageTree"] });
      toast.show("Index rebuilt", { tone: "success" });
    },
    onError: (err) => toast.show("Could not rebuild the index", { tone: "error", detail: errorText(err) }),
  });

  const emptyTrash = useMutation({
    mutationFn: () => WorkspaceService.emptyTrash(),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["trash"] });
      void queryClient.invalidateQueries({ queryKey: ["pageTree"] });
      setConfirmEmptyTrash(false);
      toast.show("Trash emptied", { tone: "success" });
    },
    onError: (err) => {
      setConfirmEmptyTrash(false);
      toast.show("Could not empty the trash", { tone: "error", detail: errorText(err) });
    },
  });

  const cancelTask = useMutation({
    mutationFn: (id: string) => WorkspaceService.cancelTask(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["recentTasks"] });
      toast.show("Task cancelled", { tone: "success" });
    },
    onError: (err) => toast.show("Could not cancel the task", { tone: "error", detail: errorText(err) }),
  });

  const runConnectionTest = async () => {
    setTestStatus({ loading: true });
    try {
      const latency = await WorkspaceService.testSyncConnection(syncForm);
      setTestStatus({ loading: false, success: true, latency });
    } catch (err) {
      setTestStatus({ loading: false, success: false, error: errorText(err) });
    }
  };

  const runSyncNow = async () => {
    setSyncing(true);
    try {
      await WorkspaceService.triggerSync();
      void queryClient.invalidateQueries({ queryKey: ["pageTree"] });
      void queryClient.invalidateQueries({ queryKey: ["databases"] });
      toast.show("Sync finished", { tone: "success" });
    } catch (err) {
      toast.show("Sync failed", { tone: "error", detail: errorText(err) });
    } finally {
      setSyncing(false);
    }
  };

  const commitRename = (workspace: WorkspaceInfo) => {
    const next = workspaceDraft.trim();
    setEditingWorkspaceId(null);
    if (next && next !== workspace.name) renameWorkspace.mutate({ id: workspace.id, name: next });
  };

  if (!open) return null;

  const activeSection = SECTIONS.find((entry) => entry.id === section) ?? SECTIONS[0];

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-[rgba(15,15,15,0.4)] px-4 backdrop-blur-[2px]"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Settings"
        onClick={(event) => event.stopPropagation()}
        className="flex h-[min(78vh,38rem)] w-full max-w-[52rem] flex-col overflow-hidden rounded-[var(--radius-xl)] border border-[var(--border)] bg-[var(--elevated)] shadow-[var(--shadow-lg)]"
      >
        <div className="flex shrink-0 items-center justify-between border-b border-[var(--border)] px-4 py-3">
          <div className="flex items-center gap-2">
            <Settings className="h-4 w-4 text-[var(--accent)]" />
            <span className="text-[15px] font-semibold tracking-[-0.01em] text-[var(--foreground)]">Settings</span>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            aria-label="Close settings"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>

        <div className="flex min-h-0 flex-1">
          <nav
            aria-label="Settings sections"
            className="flex w-[11.5rem] shrink-0 flex-col gap-0.5 overflow-y-auto border-r border-[var(--border)] bg-[var(--background-subtle)] p-2 select-none"
          >
            {SECTIONS.map((entry) => {
              const Icon = entry.icon;
              const active = entry.id === section;
              return (
                <button
                  key={entry.id}
                  type="button"
                  onClick={() => setSection(entry.id)}
                  aria-current={active ? "page" : undefined}
                  className={`flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[13px] transition-colors ${
                    active
                      ? "bg-[var(--sidebar-active)] font-medium text-[var(--foreground)]"
                      : "text-[var(--foreground-soft)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
                  }`}
                >
                  <Icon
                    className={`h-3.5 w-3.5 shrink-0 ${active ? "text-[var(--accent)]" : "text-[var(--muted)]"}`}
                  />
                  <span className="truncate">{entry.label}</span>
                </button>
              );
            })}
          </nav>

          <div className="min-w-0 flex-1 overflow-y-auto px-6 py-5">
            <div className="mb-4">
              <h2 className="text-[15px] font-semibold tracking-[-0.008em] text-[var(--foreground)]">{activeSection?.label}</h2>
              <p className="mt-1 text-[12px] leading-[1.5] text-[var(--muted)]">
                {activeSection?.blurb}
              </p>
            </div>

            {section === "appearance" && (
              <div role="radiogroup" aria-label="Theme" className="grid grid-cols-3 gap-2">
                {THEME_OPTIONS.map((option) => {
                  const Icon = option.icon;
                  const active = option.value === theme;
                  return (
                    <button
                      key={option.value}
                      type="button"
                      role="radio"
                      aria-checked={active}
                      onClick={() => setTheme(option.value)}
                      className={`flex flex-col items-start gap-2 rounded-[var(--radius-md)] border p-3 text-left transition-colors ${
                        active
                          ? "border-[var(--accent)] bg-[var(--accent-soft)]"
                          : "border-[var(--border)] hover:border-[var(--border-strong)] hover:bg-[var(--background-subtle)]"
                      }`}
                    >
                      <Icon
                        className={`h-4 w-4 ${active ? "text-[var(--accent)]" : "text-[var(--muted)]"}`}
                      />
                      <span className="w-full text-[13px] font-medium text-[var(--foreground)]">
                        {option.label}
                      </span>
                      <span className="text-[11px] leading-tight text-[var(--muted)]">
                        {option.value === "system" ? "Follow the OS" : `Always ${option.label.toLowerCase()}`}
                      </span>
                    </button>
                  );
                })}
              </div>
            )}

            {section === "editor" && (
              <div className="space-y-6">
                <div>
                  <div className="text-[12px] font-medium text-[var(--muted)]">Body font size</div>
                  <div className="mt-1.5 flex gap-1.5">
                    {FONT_SIZE_OPTIONS.map((option) => {
                      const active = option.value === fontSize;
                      return (
                        <button
                          key={option.value}
                          type="button"
                          aria-pressed={active}
                          onClick={() => setFontSize(option.value)}
                          className={`flex flex-1 flex-col items-start gap-0.5 rounded-[var(--radius-md)] border px-3 py-2 text-left transition-colors ${
                            active
                              ? "border-[var(--accent)] bg-[var(--accent-soft)]"
                              : "border-[var(--border)] hover:border-[var(--border-strong)] hover:bg-[var(--background-subtle)]"
                          }`}
                        >
                          <span className="text-[13px] font-medium text-[var(--foreground)]">
                            {option.label}
                          </span>
                          <span className="font-mono text-[10.5px] text-[var(--muted)]">{option.px}</span>
                        </button>
                      );
                    })}
                  </div>
                  <p className="mt-1.5 text-[11px] leading-relaxed text-[var(--muted-faint)]">
                    Applies to page content; the sidebar and dialogs keep their own sizes.
                  </p>
                </div>

                <div className="flex items-start justify-between gap-4 rounded-[var(--radius-md)] border border-[var(--border)] px-3 py-2.5">
                  <div className="min-w-0">
                    <div className="text-[13px] font-medium text-[var(--foreground)]">Spell check</div>
                    <p className="mt-0.5 text-[11px] leading-relaxed text-[var(--muted)]">
                      Underline misspelled words in the editor. Takes effect immediately.
                    </p>
                  </div>
                  <button
                    type="button"
                    role="switch"
                    aria-checked={spellcheck}
                    aria-label="Spell check"
                    onClick={() => setSpellcheck(!spellcheck)}
                    className={`relative mt-0.5 h-[18px] w-8 shrink-0 rounded-full transition-colors ${
                      spellcheck ? "bg-[var(--accent)]" : "bg-[var(--border-strong)]"
                    }`}
                  >
                    <span
                      className={`absolute top-[2px] h-[14px] w-[14px] rounded-full bg-white transition-transform ${
                        spellcheck ? "left-[2px] translate-x-[14px]" : "left-[2px]"
                      }`}
                    />
                  </button>
                </div>
              </div>
            )}

            {section === "sync" && (
              <div className="space-y-3 text-[13px]">
                {syncConfigFailed && (
                  <div className="rounded-[var(--radius-md)] border border-[var(--danger)] px-2.5 py-2 text-[11.5px] leading-relaxed text-[var(--danger)]">
                    Could not load the saved sync settings. You can still enter them below.
                  </div>
                )}
                {syncConfigLoading ? (
                  <div className="py-10 text-center text-[12px] text-[var(--muted)]">Loading…</div>
                ) : (
                  <>
                    <Field label="Provider">
                      <select
                        value={syncForm.provider || "webdav"}
                        onChange={(event) =>
                          setSyncForm({
                            ...syncForm,
                            provider: event.target.value,
                            githubBranch: syncForm.githubBranch || "main",
                          })
                        }
                        className={DIALOG_INPUT_CLASS}
                      >
                        <option value="webdav">WebDAV</option>
                        <option value="github">GitHub</option>
                      </select>
                    </Field>

                    {syncForm.provider === "github" ? (
                      <>
                        <div className="grid grid-cols-2 gap-2.5">
                          <Field label="Owner">
                            <input
                              type="text"
                              value={syncForm.githubOwner ?? ""}
                              onChange={(event) =>
                                setSyncForm({ ...syncForm, githubOwner: event.target.value })
                              }
                              placeholder="octocat"
                              autoComplete="username"
                              className={DIALOG_INPUT_CLASS}
                            />
                          </Field>
                          <Field label="Repository">
                            <input
                              type="text"
                              value={syncForm.githubRepo ?? ""}
                              onChange={(event) =>
                                setSyncForm({ ...syncForm, githubRepo: event.target.value })
                              }
                              placeholder="mygotion-vault"
                              className={DIALOG_INPUT_CLASS}
                            />
                          </Field>
                        </div>

                        <div className="grid grid-cols-2 gap-2.5">
                          <Field label="Branch">
                            <input
                              type="text"
                              value={syncForm.githubBranch ?? ""}
                              onChange={(event) =>
                                setSyncForm({ ...syncForm, githubBranch: event.target.value })
                              }
                              placeholder="main"
                              className={MONO_INPUT_CLASS}
                            />
                          </Field>
                          <Field label="Personal access token">
                            <input
                              type="password"
                              value={syncForm.githubToken ?? ""}
                              onChange={(event) =>
                                setSyncForm({ ...syncForm, githubToken: event.target.value })
                              }
                              placeholder="ghp_…"
                              autoComplete="current-password"
                              className={MONO_INPUT_CLASS}
                            />
                          </Field>
                        </div>

                        <Field label="API URL (optional)">
                          <input
                            type="text"
                            value={syncForm.githubApiUrl ?? ""}
                            onChange={(event) =>
                              setSyncForm({ ...syncForm, githubApiUrl: event.target.value })
                            }
                            placeholder="https://api.github.com"
                            className={MONO_INPUT_CLASS}
                          />
                        </Field>
                      </>
                    ) : (
                      <>
                        <Field label="Server URL">
                          <input
                            type="text"
                            value={syncForm.url}
                            onChange={(event) => setSyncForm({ ...syncForm, url: event.target.value })}
                            placeholder="https://dav.example.com/dav/"
                            className={DIALOG_INPUT_CLASS}
                          />
                        </Field>

                        <div className="grid grid-cols-2 gap-2.5">
                          <Field label="Username">
                            <input
                              type="text"
                              value={syncForm.username}
                              onChange={(event) =>
                                setSyncForm({ ...syncForm, username: event.target.value })
                              }
                              placeholder="you@example.com"
                              autoComplete="username"
                              className={DIALOG_INPUT_CLASS}
                            />
                          </Field>
                          <Field label="App password">
                            <input
                              type="password"
                              value={syncForm.password}
                              onChange={(event) =>
                                setSyncForm({ ...syncForm, password: event.target.value })
                              }
                              placeholder="••••••••"
                              autoComplete="current-password"
                              className={MONO_INPUT_CLASS}
                            />
                          </Field>
                        </div>
                      </>
                    )}

                    <Field label={syncForm.provider === "github" ? "Repository folder" : "Remote folder"}>
                      <input
                        type="text"
                        value={syncForm.remotePath}
                        onChange={(event) =>
                          setSyncForm({ ...syncForm, remotePath: event.target.value })
                        }
                        placeholder="/mygotion"
                        className={MONO_INPUT_CLASS}
                      />
                    </Field>

                    <div className="flex items-center justify-between gap-3 pt-0.5">
                      <label className="flex cursor-pointer items-center gap-2">
                        <input
                          type="checkbox"
                          checked={syncForm.enabled}
                          onChange={(event) =>
                            setSyncForm({ ...syncForm, enabled: event.target.checked })
                          }
                          className="h-3.5 w-3.5 rounded-[3px] accent-[var(--accent)]"
                        />
                        <span className="text-[13px] text-[var(--foreground-soft)]">
                          Auto-sync when idle
                        </span>
                      </label>

                      <button
                        type="button"
                        onClick={runSyncNow}
                        disabled={syncing || !syncForm.enabled}
                        className="flex items-center gap-1 rounded-[var(--radius-sm)] border border-[var(--border)] px-2 py-1 text-[11.5px] text-[var(--foreground-soft)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--foreground)] disabled:opacity-40"
                      >
                        <RefreshCw className={`h-3 w-3 ${syncing ? "animate-spin" : ""}`} />
                        <span>Sync now</span>
                      </button>
                    </div>

                    {testStatus && (
                      <div
                        className="flex items-start gap-2 rounded-[var(--radius-md)] border px-2.5 py-2 text-[11.5px] leading-relaxed"
                        style={{
                          backgroundColor: testStatus.loading
                            ? "var(--background-subtle)"
                            : testStatus.success
                              ? "rgba(26,158,95,0.08)"
                              : "rgba(212,67,51,0.07)",
                          borderColor: testStatus.loading
                            ? "var(--border)"
                            : testStatus.success
                              ? "rgba(26,158,95,0.28)"
                              : "rgba(212,67,51,0.26)",
                        }}
                      >
                        {testStatus.loading ? (
                          <Loader2 className="mt-0.5 h-3.5 w-3.5 shrink-0 animate-spin text-[var(--muted)]" />
                        ) : testStatus.success ? (
                          <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--success)]" />
                        ) : (
                          <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--danger)]" />
                        )}
                        <span className="min-w-0 break-words">
                          {testStatus.loading && "Testing connection…"}
                          {testStatus.success && `Connected in ${testStatus.latency} ms`}
                          {testStatus.error && testStatus.error}
                        </span>
                      </div>
                    )}

                    <div className="flex items-center justify-between gap-2 border-t border-[var(--border)] pt-3">
                      <button
                        type="button"
                        onClick={runConnectionTest}
                        disabled={
                          testStatus?.loading ||
                          (syncForm.provider === "github"
                            ? !(syncForm.githubOwner?.trim() && syncForm.githubRepo?.trim() && syncForm.githubToken?.trim())
                            : !syncForm.url.trim())
                        }
                        className={SECONDARY_BUTTON_CLASS}
                      >
                        Test connection
                      </button>

                      <div className="flex items-center gap-1.5">
                        <button
                          type="button"
                          onClick={() => {
                            if (syncConfig) setSyncForm(syncConfig);
                            setTestStatus(null);
                          }}
                          className={GHOST_BUTTON_CLASS}
                        >
                          Reset
                        </button>
                        <button
                          type="button"
                          onClick={() => saveSync.mutate(syncForm)}
                          disabled={saveSync.isPending}
                          className={PRIMARY_BUTTON_CLASS}
                        >
                          {saveSync.isPending ? "Saving…" : "Save"}
                        </button>
                      </div>
                    </div>
                  </>
                )}
              </div>
            )}

            {section === "workspaces" && (
              <div className="space-y-3">
                {workspacesLoading ? (
                  <div className="py-10 text-center text-[12px] text-[var(--muted)]">
                    Loading workspaces…
                  </div>
                ) : workspacesFailed ? (
                  <div className="rounded-[var(--radius-md)] border border-[var(--danger)] px-2.5 py-2 text-[11.5px] leading-relaxed text-[var(--danger)]">
                    Could not load the workspace list.
                  </div>
                ) : (
                  <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--border)]">
                    {workspaces.map((workspace) => {
                      const editing = editingWorkspaceId === workspace.id;
                      const switching = switchTo.isPending && switchTo.variables?.id === workspace.id;
                      return (
                        <div
                          key={workspace.id}
                          className="group flex items-center gap-2 border-b border-[var(--border)] px-3 py-2 last:border-b-0"
                        >
                          <span className="flex h-3.5 w-3.5 shrink-0 items-center justify-center">
                            {workspace.active && (
                              <Check className="h-3.5 w-3.5 text-[var(--accent)]" aria-label="Active" />
                            )}
                          </span>

                          {editing ? (
                            <input
                              autoFocus
                              value={workspaceDraft}
                              onChange={(event) => setWorkspaceDraft(event.target.value)}
                              onBlur={() => commitRename(workspace)}
                              onKeyDown={(event) => {
                                if (event.key === "Enter") commitRename(workspace);
                                if (event.key === "Escape") setEditingWorkspaceId(null);
                              }}
                              className="min-w-0 flex-1 rounded border border-[var(--accent)] bg-[var(--background)] px-1.5 py-1 text-[12px] outline-none"
                            />
                          ) : (
                            <div className="min-w-0 flex-1">
                              <div
                                className={`truncate text-[13px] ${
                                  workspace.active
                                    ? "font-medium text-[var(--foreground)]"
                                    : "text-[var(--foreground-soft)]"
                                }`}
                              >
                                {workspace.name}
                              </div>
                              <div
                                className="truncate font-mono text-[10.5px] leading-tight text-[var(--muted-faint)]"
                                title={workspace.path}
                              >
                                {workspace.path}
                              </div>
                            </div>
                          )}

                          {!editing && (
                            <div className="flex shrink-0 items-center gap-1">
                              <button
                                type="button"
                                title={`Rename ${workspace.name}`}
                                aria-label={`Rename ${workspace.name}`}
                                onClick={() => {
                                  setEditingWorkspaceId(workspace.id);
                                  setWorkspaceDraft(workspace.name);
                                }}
                                className="rounded p-1 text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
                              >
                                <Pencil className="h-3 w-3" />
                              </button>
                              {workspace.active ? (
                                <span className="rounded-[var(--radius-sm)] bg-[var(--accent-soft)] px-2 py-1 text-[11px] font-medium text-[var(--accent)]">
                                  Active
                                </span>
                              ) : (
                                <button
                                  type="button"
                                  onClick={() => switchTo.mutate(workspace)}
                                  disabled={switchTo.isPending}
                                  className={`${SECONDARY_BUTTON_CLASS} flex items-center gap-1`}
                                >
                                  {switching && (
                                    <Loader2 className="h-3 w-3 shrink-0 animate-spin" />
                                  )}
                                  <span>{switching ? "Switching…" : "Switch"}</span>
                                </button>
                              )}
                            </div>
                          )}
                        </div>
                      );
                    })}
                  </div>
                )}

                <div className="flex items-center gap-2 border-t border-[var(--border)] pt-3">
                  <input
                    type="text"
                    value={newWorkspaceName}
                    onChange={(event) => setNewWorkspaceName(event.target.value)}
                    onKeyDown={(event) => {
                      if (event.key === "Enter" && newWorkspaceName.trim()) {
                        createWorkspace.mutate(newWorkspaceName.trim());
                      }
                    }}
                    placeholder="New workspace name"
                    aria-label="New workspace name"
                    className={DIALOG_INPUT_CLASS}
                  />
                  <button
                    type="button"
                    onClick={() => createWorkspace.mutate(newWorkspaceName.trim())}
                    disabled={!newWorkspaceName.trim() || createWorkspace.isPending}
                    className={`${PRIMARY_BUTTON_CLASS} flex shrink-0 items-center gap-1`}
                  >
                    <Plus className="h-3 w-3" />
                    <span>{createWorkspace.isPending ? "Creating…" : "Create"}</span>
                  </button>
                </div>
                <p className="text-[11px] leading-relaxed text-[var(--muted-faint)]">
                  Switching closes this panel and reloads the app for the chosen workspace.
                </p>
              </div>
            )}

            {section === "data" && (
              <div className="space-y-5">
                <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--border)]">
                  <div className="flex items-start justify-between gap-4 border-b border-[var(--border)] px-3 py-2.5">
                    <div className="min-w-0">
                      <div className="text-[13px] font-medium text-[var(--foreground)]">Rebuild index</div>
                      <p className="mt-0.5 text-[11px] leading-relaxed text-[var(--muted)]">
                        Rescan every page file and rebuild the search index. Use it if search or the
                        page tree looks stale.
                      </p>
                    </div>
                    <button
                      type="button"
                      onClick={() => rebuildIndex.mutate()}
                      disabled={rebuildIndex.isPending}
                      className={`${SECONDARY_BUTTON_CLASS} flex shrink-0 items-center gap-1`}
                    >
                      {rebuildIndex.isPending ? (
                        <Loader2 className="h-3 w-3 animate-spin" />
                      ) : (
                        <RotateCcw className="h-3 w-3" />
                      )}
                      <span>{rebuildIndex.isPending ? "Rebuilding…" : "Rebuild"}</span>
                    </button>
                  </div>

                  <div className="flex items-start justify-between gap-4 px-3 py-2.5">
                    <div className="min-w-0">
                      <div className="text-[13px] font-medium text-[var(--foreground)]">Empty trash</div>
                      <p className="mt-0.5 text-[11px] leading-relaxed text-[var(--muted)]">
                        Permanently delete every page in the trash. This cannot be undone.
                      </p>
                    </div>
                    <button
                      type="button"
                      onClick={() => {
                        if (confirmEmptyTrash) {
                          emptyTrash.mutate();
                        } else {
                          setConfirmEmptyTrash(true);
                        }
                      }}
                      disabled={emptyTrash.isPending}
                      className={`flex shrink-0 items-center gap-1 rounded-[var(--radius-sm)] border px-2.5 py-1.5 text-[11.5px] font-medium transition-colors disabled:opacity-40 ${
                        confirmEmptyTrash
                          ? "border-[var(--danger)] bg-[var(--danger)] text-white hover:opacity-90"
                          : "border-[var(--danger)] text-[var(--danger)] hover:bg-[rgba(212,67,51,0.08)]"
                      }`}
                    >
                      {emptyTrash.isPending ? (
                        <Loader2 className="h-3 w-3 animate-spin" />
                      ) : (
                        <Trash2 className="h-3 w-3" />
                      )}
                      <span>
                        {emptyTrash.isPending
                          ? "Emptying…"
                          : confirmEmptyTrash
                            ? "Confirm delete"
                            : "Empty trash"}
                      </span>
                    </button>
                  </div>
                </div>

                <div>
                  <div className="mb-1.5 flex items-baseline justify-between">
                    <span className="text-[12px] font-medium text-[var(--muted)]">Recent tasks</span>
                    {recentTasks.length > 0 && (
                      <span className="text-[10.5px] text-[var(--muted-faint)]">
                        Showing {Math.min(recentTasks.length, 5)} of {recentTasks.length}
                      </span>
                    )}
                  </div>

                  {tasksLoading ? (
                    <div className="py-6 text-center text-[12px] text-[var(--muted)]">Loading…</div>
                  ) : tasksFailed ? (
                    <div className="rounded-[var(--radius-md)] border border-[var(--danger)] px-2.5 py-2 text-[11.5px] leading-relaxed text-[var(--danger)]">
                      Could not load recent tasks.
                    </div>
                  ) : recentTasks.length === 0 ? (
                    <div className="rounded-[var(--radius-md)] border border-dashed border-[var(--border)] px-3 py-6 text-center text-[11.5px] text-[var(--muted)]">
                      No background tasks yet. Exports, backups and restores show up here.
                    </div>
                  ) : (
                    <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--border)]">
                      {recentTasks.slice(0, 5).map((task) => {
                        const running = task.status === "running";
                        return (
                          <div
                            key={task.id}
                            className="flex items-center gap-3 border-b border-[var(--border)] px-3 py-2 last:border-b-0"
                          >
                            <div className="min-w-0 flex-1">
                              <div className="flex items-baseline gap-2">
                                <span className="truncate text-[13px] text-[var(--foreground)]">
                                  {task.kind}
                                </span>
                                <span
                                  className={`shrink-0 text-[11px] font-medium ${
                                    TASK_STATUS_CLASS[task.status] ?? "text-[var(--muted)]"
                                  }`}
                                >
                                  {TASK_STATUS_LABEL[task.status] ?? task.status}
                                </span>
                                {running && (
                                  <span className="shrink-0 font-mono text-[10px] text-[var(--muted)]">
                                    {Math.round(task.percent)}%
                                  </span>
                                )}
                              </div>
                              <div className="truncate text-[11px] leading-relaxed text-[var(--muted)]">
                                {task.message || task.error || task.dest || ""}
                                {task.startedAt ? (
                                  <span className="text-[var(--muted-faint)]">
                                    {task.message || task.error || task.dest ? " · " : ""}
                                    {taskTimestamp(task.startedAt)}
                                  </span>
                                ) : null}
                              </div>
                            </div>
                            {running && (
                              <button
                                type="button"
                                onClick={() => cancelTask.mutate(task.id)}
                                disabled={cancelTask.isPending}
                                className={`${GHOST_BUTTON_CLASS} shrink-0`}
                              >
                                Cancel
                              </button>
                            )}
                          </div>
                        );
                      })}
                    </div>
                  )}
                </div>
              </div>
            )}

            {section === "logs" && (
              <div className="space-y-3 text-[13px]">
                {logInfoLoading ? (
                  <div className="py-10 text-center text-[12px] text-[var(--muted)]">Loading…</div>
                ) : (
                  <>
                    <Field label="Level">
                      <select
                        value={logInfo?.level ?? "info"}
                        onChange={(event) => setLogLevel.mutate(event.target.value)}
                        disabled={setLogLevel.isPending}
                        className={DIALOG_INPUT_CLASS}
                      >
                        {(logInfo?.levels ?? ["debug", "info", "warn", "error"]).map((level) => (
                          <option key={level} value={level}>
                            {level}
                          </option>
                        ))}
                      </select>
                    </Field>
                    <p className="text-[11px] leading-relaxed text-[var(--muted)]">
                      Debug records every sync file and HTTP request. Use it while reproducing an
                      issue, then switch back to info.
                    </p>

                    <Field label="Log file">
                      <input
                        readOnly
                        value={logInfo?.path ?? ""}
                        placeholder="file logging is disabled"
                        className={MONO_INPUT_CLASS}
                        onFocus={(event) => event.currentTarget.select()}
                      />
                    </Field>
                    <div className="flex justify-end">
                      <button
                        type="button"
                        onClick={openLogs}
                        disabled={!logInfo?.dir}
                        className={SECONDARY_BUTTON_CLASS}
                      >
                        Open folder
                      </button>
                    </div>

                    <p className="text-[11px] leading-relaxed text-[var(--muted)]">
                      {logInfo?.format === "json" ? "JSON" : "Text"} format · rotates at 10 MiB with
                      five backups · lives outside the synced workspace.
                    </p>
                  </>
                )}
              </div>
            )}
            {section === "about" && (
              <div className="space-y-4">
                <div className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--border)]">
                  {appInfoLoading ? (
                    <div className="px-3 py-6 text-center text-[12px] text-[var(--muted)]">
                      Loading…
                    </div>
                  ) : appInfoFailed ? (
                    <div className="px-3 py-6 text-center text-[11.5px] text-[var(--danger)]">
                      Could not read system information.
                    </div>
                  ) : (
                    <>
                      <InfoRow label="Platform" value={appInfo ? `${appInfo.os} · ${appInfo.arch}` : "Unavailable"} />
                      <InfoRow label="Go runtime" value={appInfo?.goVersion ?? "Unavailable"} />
                      <InfoRow label="Workspace" value={activeWorkspace?.name ?? "MyGotion"} />
                      <InfoRow
                        label="Location"
                        value={activeWorkspace?.path ?? "Unavailable"}
                        mono
                      />
                    </>
                  )}
                </div>
                <p className="text-[11px] leading-relaxed text-[var(--muted)]">
                  Pages are plain JSON files under <code className="font-mono">data/pages/</code> in the
                  active workspace. When sync is enabled those files are mirrored to the WebDAV
                  folder or GitHub repository, so any other device pointed at the same target sees them.
                </p>
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

function InfoRow({ label, value, mono = false }: { label: string; value: string; mono?: boolean }) {
  return (
    <div className="flex items-baseline gap-3 border-b border-[var(--border)] px-3 py-2 last:border-b-0">
      <span className="w-24 shrink-0 text-[12px] text-[var(--muted)]">{label}</span>
      <span
        className={`min-w-0 flex-1 break-words text-[12px] text-[var(--foreground-soft)] ${
          mono ? "font-mono text-[11px]" : ""
        }`}
      >
        {value}
      </span>
    </div>
  );
}
