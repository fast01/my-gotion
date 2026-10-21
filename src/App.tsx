import React, { useState, useEffect, useCallback, useRef } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  WorkspaceService,
  events,
  type DatabaseDoc,
  type DatabaseRow,
  type PageDoc,
  type SearchResult,
} from "./lib/api";
import { Sidebar } from "./components/Sidebar";
import { Editor } from "./components/editor/Editor";
import { QuickSearchModal } from "./components/search/QuickSearchModal";
import { DatabaseView } from "./components/database/DatabaseView";
import { RowDetailPage } from "./components/database/RowDetailPage";
import { SettingsModal } from "./components/settings/SettingsModal";
import { useWorkspaceMutations } from "./hooks/useWorkspace";
import { Backlinks } from "./components/Backlinks";
import { useToast } from "./components/ui/Toast";
import {
  Search,
  ChevronRight,
  FileText,
  Table2,
  Plus,
  Sparkles,
  MoreHorizontal,
  FileDown,
  FileCode2,
  FileArchive,
  Package,
  Upload,
  LayoutTemplate,
} from "lucide-react";
import { ExportDialog, type ExportKind } from "./components/portability/ExportDialog";
import { ImportDialog } from "./components/portability/ImportDialog";

type View =
  | { kind: "empty" }
  | { kind: "page"; pageId: string }
  | { kind: "database"; databaseId: string }
  | { kind: "row"; databaseId: string; rowId: string };

const MOD_KEY = navigator.platform.toLowerCase().includes("mac") ? "⌘" : "Ctrl";

export function App() {
  const [view, setView] = useState<View>({ kind: "empty" });
  const [searchOpen, setSearchOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [exportKind, setExportKind] = useState<ExportKind | null>(null);
  const [importOpen, setImportOpen] = useState(false);
  const [workspaceVersion, setWorkspaceVersion] = useState(0);
  const queryClient = useQueryClient();
  const toast = useToast();
  const { renamePage, createPage } = useWorkspaceMutations();

  const createDatabase = useMutation({
    mutationFn: () => WorkspaceService.createDatabase("Untitled Database"),
    onSuccess: (db) => {
      void queryClient.invalidateQueries({ queryKey: ["databases"] });
      setView({ kind: "database", databaseId: db.id });
    },
  });

  const pageId = view.kind === "page" ? view.pageId : null;
  const databaseId =
    view.kind === "database" ? view.databaseId : view.kind === "row" ? view.databaseId : null;
  const rowId = view.kind === "row" ? view.rowId : null;

  const { data: activePage, isLoading: isPageLoading } = useQuery<PageDoc | null>({
    queryKey: ["page", pageId],
    queryFn: () => (pageId ? WorkspaceService.getPage(pageId) : null),
    enabled: Boolean(pageId),
  });

  const {
    data: activeDatabase,
    isLoading: isDatabaseLoading,
    refetch: refetchDatabase,
  } = useQuery<DatabaseDoc | null>({
    queryKey: ["database", databaseId],
    queryFn: () => (databaseId ? WorkspaceService.getDatabase(databaseId) : null),
    enabled: Boolean(databaseId),
  });

  const { data: databaseRows = [], refetch: refetchRows } = useQuery<DatabaseRow[]>({
    queryKey: ["databaseRows", databaseId],
    queryFn: () => (databaseId ? WorkspaceService.getDatabaseRows(databaseId, "", true) : []),
    enabled: Boolean(databaseId),
  });

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const mod = e.metaKey || e.ctrlKey;
      if (mod && (e.key === "k" || e.key === "p")) {
        e.preventDefault();
        setSearchOpen((prev) => !prev);
      }
      if (mod && e.key === ",") {
        e.preventDefault();
        setSettingsOpen(true);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  useEffect(() => {
    const offConflict = events.syncConflict.on((name) => {
      toast.show("Sync conflict", {
        tone: "error",
        detail: `Both sides changed ${name}. The local version was kept as a conflict copy next to it.`,
        duration: 12000,
      });
    });
    const offPage = events.pageUpdated.on((id) => {
      void queryClient.invalidateQueries({ queryKey: ["backlinks", id] });
    });
    return () => {
      offConflict();
      offPage();
    };
  }, [toast, queryClient]);

  // A switch replaces every store behind the service; no cached page survives.
  useEffect(() => {
    return events.workspaceSwitched.on(() => {
      setView({ kind: "empty" });
      void queryClient.invalidateQueries();
    });
  }, [queryClient]);

  const recordAccess = useCallback(
    (id: string) => {
      void WorkspaceService.recordPageAccess(id)
        .then(() => queryClient.invalidateQueries({ queryKey: ["recentPages"] }))
        .catch(() => undefined);
    },
    [queryClient],
  );

  const openPage = useCallback(
    (id: string) => {
      setView({ kind: "page", pageId: id });
      recordAccess(id);
    },
    [recordAccess],
  );
  const openRow = useCallback(
    (databaseId: string, rowId: string) => {
      setView({ kind: "row", databaseId, rowId });
      recordAccess(rowId);
    },
    [recordAccess],
  );
  const openDatabase = useCallback(
    (id: string) => setView({ kind: "database", databaseId: id }),
    [],
  );

  const openResult = useCallback(
    (hit: SearchResult) => {
      if (hit.kind === "database" && hit.id) {
        openDatabase(hit.id);
      } else if (hit.kind === "row" && hit.databaseId) {
        openRow(hit.databaseId, hit.id);
      } else {
        openPage(hit.id);
      }
    },
    [openDatabase, openPage, openRow],
  );

  const handleWorkspaceSwitched = useCallback(() => {
    queryClient.clear();
    setView({ kind: "empty" });
    setSearchOpen(false);
    setSettingsOpen(false);
    setExportKind(null);
    setImportOpen(false);
    setWorkspaceVersion((value) => value + 1);
  }, [queryClient]);

  const deleteDatabase = useMutation({
    mutationFn: (id: string) => WorkspaceService.deleteDatabase(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["databases"] });
      setView({ kind: "empty" });
      toast.show("Database deleted", { tone: "success" });
    },
    onError: (err) => {
      toast.show("Could not delete the database", { tone: "error", detail: String(err) });
    },
  });

  const updatePageMeta = useMutation({
    mutationFn: ({ id, icon, cover }: { id: string; icon: string; cover: string }) =>
      WorkspaceService.updatePageMeta(id, icon, cover),
    onSuccess: (doc) => {
      queryClient.setQueryData(["page", doc.id], doc);
      void queryClient.invalidateQueries({ queryKey: ["pageTree"] });
    },
    onError: (err) => {
      toast.show("Could not update the page icon", { tone: "error", detail: String(err) });
    },
  });

  const setStarred = useMutation({
    mutationFn: ({ id, starred }: { id: string; starred: boolean }) =>
      WorkspaceService.setPageStarred(id, starred),
    onSuccess: (doc) => {
      if (doc) queryClient.setQueryData(["page", doc.id], doc);
      void queryClient.invalidateQueries({ queryKey: ["starredPages"] });
      void queryClient.invalidateQueries({ queryKey: ["pageTree"] });
    },
    onError: (err) => {
      toast.show("Could not update favorites", { tone: "error", detail: String(err) });
    },
  });

  const saveAsTemplate = useMutation({
    mutationFn: (id: string) => WorkspaceService.saveAsTemplate(id),
    onSuccess: (doc) => {
      void queryClient.invalidateQueries({ queryKey: ["templates"] });
      toast.show("Template saved", { tone: "success", detail: doc.title });
    },
    onError: (err) => {
      toast.show("Could not save the template", { tone: "error", detail: String(err) });
    },
  });

  const handleImported = useCallback(
    (created: PageDoc[]) => {
      void queryClient.invalidateQueries({ queryKey: ["pageTree"] });
      void queryClient.invalidateQueries({ queryKey: ["trash"] });
      if (created[0]) setView({ kind: "page", pageId: created[0].id });
    },
    [queryClient],
  );

  const handleWorkspaceRestored = useCallback(() => {
    setView({ kind: "empty" });
    void queryClient.invalidateQueries();
  }, [queryClient]);

  const breadcrumb =
    view.kind === "page"
      ? activePage?.title || "Untitled"
      : view.kind === "database" || view.kind === "row"
        ? activeDatabase?.title || "Database"
        : null;

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-[var(--background)] text-[var(--foreground)]">
      <Sidebar
        key={workspaceVersion}
        selectedPageId={pageId}
        selectedDatabaseId={databaseId}
        onSelectPage={openPage}
        onSelectDatabase={openDatabase}
        onSelectRow={openRow}
        onOpenSettings={() => setSettingsOpen(true)}
        onOpenSearch={() => setSearchOpen(true)}
        onWorkspaceRestored={handleWorkspaceRestored}
        onWorkspaceSwitched={handleWorkspaceSwitched}
      />

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-[var(--header-height)] shrink-0 items-center justify-between gap-4 border-b border-[var(--border)] bg-[var(--background)] px-4">
          <nav className="flex min-w-0 items-center gap-1.5 text-[13px] text-[var(--muted)]">
            <span className="shrink-0">Workspace</span>
            {breadcrumb && (
              <>
                <ChevronRight className="h-3 w-3 shrink-0 text-[var(--muted-faint)]" />
                <span className="flex min-w-0 items-center gap-1.5 font-medium text-[var(--foreground)]">
                  {databaseId ? (
                    <Table2 className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
                  ) : (
                    <FileText className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
                  )}
                  <span className="truncate">{breadcrumb}</span>
                </span>
              </>
            )}
          </nav>

          <div className="flex shrink-0 items-center gap-1.5">
            <button
              type="button"
              onClick={() => setSearchOpen(true)}
              className="flex shrink-0 items-center gap-2 rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--background)] py-[6px] pl-2.5 pr-1.5 text-[13px] text-[var(--muted)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--foreground)]"
              title={`Search everything (${MOD_KEY}+K)`}
            >
              <Search className="h-4 w-4" />
              <span>Search</span>
              <kbd className="rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background-subtle)] px-1.5 py-px font-mono text-[11px] text-[var(--muted)]">
                {MOD_KEY}K
              </kbd>
            </button>
            <ActionsMenu
              canExportPage={Boolean(pageId)}
              canSaveTemplate={
                Boolean(pageId) &&
                Boolean(activePage) &&
                !activePage?.isTemplate &&
                !activePage?.databaseId
              }
              onExport={setExportKind}
              onImport={() => setImportOpen(true)}
              onSaveTemplate={() => {
                if (pageId) saveAsTemplate.mutate(pageId);
              }}
            />
          </div>
        </header>

        <main className="min-h-0 flex-1 overflow-y-auto">
          {view.kind === "empty" && (
            <EmptyState
              onCreatePage={() => createPage.mutate({ parentId: "", title: "Untitled" })}
              onCreateDatabase={() => createDatabase.mutate()}
              onOpenSearch={() => setSearchOpen(true)}
              modKey={MOD_KEY}
            />
          )}


          {view.kind === "row" && activeDatabase && rowId && (
            <div className="mx-auto w-full max-w-3xl px-8 py-10">
              <RowDetailPage
                database={activeDatabase}
                rowId={rowId}
                onBack={() => setView({ kind: "database", databaseId: activeDatabase.id })}
                onRefreshDatabase={() => {
                  void refetchDatabase();
                  void refetchRows();
                }}
              />
            </div>
          )}
          {view.kind === "database" && !activeDatabase && !isDatabaseLoading && (
            <div className="mx-auto max-w-md px-8 py-24 text-center text-[13px] leading-relaxed text-[var(--muted)]">
              This database could not be found. It may have been deleted.
            </div>
          )}
          {view.kind === "database" && activeDatabase && (
            <div className="mx-auto w-full max-w-5xl px-8 py-10">
              <DatabaseView
                key={activeDatabase.id}
                database={activeDatabase}
                rows={databaseRows}
                onOpenRow={(id) => openRow(activeDatabase.id, id)}
                onRefresh={() => {
                  void refetchDatabase();
                  void refetchRows();
                }}
                onRenameDatabase={(title) => {
                  void WorkspaceService.renameDatabase(activeDatabase.id, title).then(() => {
                    void refetchDatabase();
                    void queryClient.invalidateQueries({ queryKey: ["databases"] });
                  });
                }}
                onDeleteDatabase={() => deleteDatabase.mutate(activeDatabase.id)}
              />
            </div>
          )}

          {view.kind === "page" &&
            (isPageLoading ? (
              <PageSkeleton />
            ) : activePage ? (
              <div className="mx-auto w-full max-w-3xl px-8 py-10">
                <Editor
                  key={activePage.id}
                  pageId={activePage.id}
                  title={activePage.title}
                  initialContent={activePage.blocks}
                  schemaVersion={activePage.schemaVersion}
                  icon={activePage.icon}
                  cover={activePage.cover}
                  starred={Boolean(activePage.starred)}
                  onToggleStar={() =>
                    setStarred.mutate({ id: activePage.id, starred: !activePage.starred })
                  }
                  onTitleChange={(newTitle) => {
                    renamePage.mutate({ id: activePage.id, title: newTitle });
                  }}
                  onNavigatePage={openPage}
                  onMetaChange={(icon, cover) =>
                    updatePageMeta.mutate({ id: activePage.id, icon, cover })
                  }
                />
                <Backlinks pageId={activePage.id} onNavigate={openPage} />
              </div>
            ) : (
              <div className="mx-auto max-w-md px-8 py-24 text-center text-[13px] leading-relaxed text-[var(--muted)]">
                This page could not be found. It may have been deleted.
              </div>
            ))}
        </main>
      </div>

      <QuickSearchModal open={searchOpen} onOpenChange={setSearchOpen} onSelectResult={openResult} />
      <SettingsModal
        open={settingsOpen}
        onClose={() => setSettingsOpen(false)}
        onWorkspaceSwitched={handleWorkspaceSwitched}
      />
      <ExportDialog
        open={exportKind !== null}
        initialKind={exportKind ?? "workspace-zip"}
        pageId={pageId}
        pageTitle={activePage?.title || "Untitled"}
        onClose={() => setExportKind(null)}
      />
      <ImportDialog
        open={importOpen}
        parentId={pageId}
        parentTitle={activePage?.title || ""}
        onClose={() => setImportOpen(false)}
        onImported={handleImported}
      />
    </div>
  );
}

function PageSkeleton() {
  return (
    <div className="mx-auto w-full max-w-3xl space-y-4 px-8 py-10">
      <div className="h-8 w-2/5 animate-pulse rounded bg-[var(--sidebar-hover)]" />
      <div className="h-3 w-1/4 animate-pulse rounded bg-[var(--sidebar-hover)]" />
      <div className="space-y-2 pt-6">
        {[92, 84, 88, 70, 81].map((w, i) => (
          <div
            key={i}
            className="h-3 animate-pulse rounded bg-[var(--sidebar-hover)]"
            style={{ width: `${w}%` }}
          />
        ))}
      </div>
    </div>
  );
}

function EmptyState({
  onCreatePage,
  onCreateDatabase,
  onOpenSearch,
  modKey,
}: {
  onCreatePage: () => void;
  onCreateDatabase: () => void;
  onOpenSearch: () => void;
  modKey: string;
}) {
  return (
    <div className="flex h-full items-center justify-center px-8">
      <div className="w-full max-w-[46rem]">
        <div className="mb-8 flex items-center gap-4">
          <div className="flex h-[68px] w-[68px] shrink-0 items-center justify-center rounded-[14px] bg-[var(--accent-soft)]">
            <Sparkles className="h-7 w-7 text-[var(--accent)]" />
          </div>
          <div className="min-w-0">
            <h1 className="text-[30px] font-bold leading-tight tracking-[-0.025em] text-[var(--foreground)]">
              Welcome to MyGotion
            </h1>
            <p className="mt-1 text-[16px] text-[var(--muted)]">
              A local-first workspace for notes and tables.
            </p>
          </div>
        </div>

        <div className="space-y-3">
          <ActionRow
            icon={<Plus className="h-6 w-6" />}
            title="New page"
            hint="Start writing with blocks"
            onClick={onCreatePage}
          />
          <ActionRow
            icon={<Table2 className="h-6 w-6" />}
            title="New database"
            hint="Track records in a table"
            onClick={onCreateDatabase}
          />
          <ActionRow
            icon={<Search className="h-6 w-6" />}
            title="Search everything"
            hint="Pages and block content"
            shortcut={`${modKey} K`}
            onClick={onOpenSearch}
          />
        </div>

        <p className="mt-10 text-[13.5px] text-[var(--muted)]">
          Use the sidebar to navigate your pages and databases, or create something new above.
        </p>
      </div>
    </div>
  );
}

function ActionRow({
  icon,
  title,
  hint,
  shortcut,
  onClick,
}: {
  icon: React.ReactNode;
  title: string;
  hint: string;
  shortcut?: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="group flex w-full items-center gap-4 rounded-[var(--radius-lg)] border border-transparent px-1 py-2 text-left transition-colors hover:border-[var(--border)] hover:bg-[var(--background-subtle)]"
    >
      <span className="flex h-14 w-14 shrink-0 items-center justify-center rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--background)] text-[var(--muted)] transition-colors group-hover:text-[var(--foreground)]">
        {icon}
      </span>
      <span className="min-w-0 flex-1">
        <span className="block text-[16px] font-medium leading-snug text-[var(--foreground)]">
          {title}
        </span>
        <span className="block text-[14px] leading-snug text-[var(--muted)]">{hint}</span>
      </span>
      {shortcut && (
        <kbd className="rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1 font-mono text-[12px] text-[var(--muted)]">
          {shortcut}
        </kbd>
      )}
      <ChevronRight className="h-4 w-4 shrink-0 text-[var(--muted-faint)]" />
    </button>
  );
}

function ActionsMenu({
  canExportPage,
  canSaveTemplate,
  onExport,
  onImport,
  onSaveTemplate,
}: {
  canExportPage: boolean;
  canSaveTemplate: boolean;
  onExport: (kind: ExportKind) => void;
  onImport: () => void;
  onSaveTemplate: () => void;
}) {
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(event.target as Node)) {
        setOpen(false);
      }
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  const choose = (action: () => void) => {
    setOpen(false);
    action();
  };

  return (
    <div className="relative" ref={containerRef}>
      <button
        type="button"
        onClick={() => setOpen((value) => !value)}
        aria-haspopup="menu"
        aria-expanded={open}
        title="Page and workspace actions"
        className="flex h-[30px] w-[30px] items-center justify-center rounded-[var(--radius-md)] border border-[var(--border)] text-[var(--muted)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--foreground)]"
      >
        <MoreHorizontal className="h-4 w-4" />
      </button>

      {open && (
        <div
          role="menu"
          className="absolute right-0 top-full z-40 mt-1 w-64 rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--elevated)] p-1 shadow-[var(--shadow-lg)]"
        >
          <MenuItem
            icon={<FileDown className="h-3.5 w-3.5" />}
            label="Export page as Markdown"
            disabled={!canExportPage}
            onSelect={() => choose(() => onExport("page-markdown"))}
          />
          <MenuItem
            icon={<FileCode2 className="h-3.5 w-3.5" />}
            label="Export page as HTML"
            disabled={!canExportPage}
            onSelect={() => choose(() => onExport("page-html"))}
          />
          <MenuItem
            icon={<FileArchive className="h-3.5 w-3.5" />}
            label="Export page and subpages as ZIP"
            disabled={!canExportPage}
            onSelect={() => choose(() => onExport("subtree-zip"))}
          />
          <MenuItem
            icon={<LayoutTemplate className="h-3.5 w-3.5" />}
            label="Save as template"
            disabled={!canSaveTemplate}
            onSelect={() => choose(onSaveTemplate)}
          />
          <div className="my-1 h-px bg-[var(--border)]" />
          <MenuItem
            icon={<Package className="h-3.5 w-3.5" />}
            label="Export workspace as ZIP"
            onSelect={() => choose(() => onExport("workspace-zip"))}
          />
          <MenuItem
            icon={<Upload className="h-3.5 w-3.5" />}
            label="Import Markdown…"
            onSelect={() => choose(onImport)}
          />
        </div>
      )}
    </div>
  );
}

function MenuItem({
  icon,
  label,
  disabled = false,
  onSelect,
}: {
  icon: React.ReactNode;
  label: string;
  disabled?: boolean;
  onSelect: () => void;
}) {
  return (
    <button
      type="button"
      role="menuitem"
      disabled={disabled}
      onClick={onSelect}
      className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[12px] text-[var(--foreground-soft)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)] disabled:cursor-not-allowed disabled:opacity-40 disabled:hover:bg-transparent"
    >
      <span className="shrink-0 text-[var(--muted)]">{icon}</span>
      <span className="truncate">{label}</span>
    </button>
  );
}
