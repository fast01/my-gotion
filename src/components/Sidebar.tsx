import React, { useState, useEffect, useMemo, useRef } from "react";
import {
  ChevronRight,
  ChevronDown,
  FileText,
  FilePlus,
  Plus,
  Trash2,
  RefreshCw,
  Edit2,
  PanelLeftClose,
  PanelLeft,
  Table2,
  Settings,
  Search,
  Database,
  Copy,
  RotateCcw,
  MoreHorizontal,
  HardDriveDownload,
  ArchiveRestore,
  Star,
  LayoutTemplate,
} from "lucide-react";
import {
  WorkspaceService,
  events,
  type PageNode,
  type DatabaseDoc,
  type RecentPage,
} from "../mygo";
import { usePageTree, useWorkspaceMutations } from "../hooks/useWorkspace";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { ThemeToggle } from "./ThemeToggle";
import { SyncStatusBadge } from "./sync/SyncStatusBadge";
import { useToast } from "./ui/Toast";
import { BackupDialog } from "./portability/BackupDialog";
import { RestoreDialog } from "./portability/RestoreDialog";
import { WorkspaceSwitcher } from "./workspace/WorkspaceSwitcher";
import { RecentPages } from "./workspace/RecentPages";
import { DialogShell } from "./portability/DialogShell";

interface SidebarProps {
  selectedPageId: string | null;
  selectedDatabaseId?: string | null;
  onSelectPage: (id: string) => void;
  onSelectDatabase?: (id: string) => void;
  /** Opens a database record in the row view. */
  onSelectRow?: (databaseId: string, rowId: string) => void;
  onOpenSettings?: () => void;
  onOpenSearch?: () => void;
  onWorkspaceRestored?: () => void;
  onWorkspaceSwitched?: () => void;
}

export function Sidebar({
  selectedPageId,
  selectedDatabaseId,
  onSelectPage,
  onSelectDatabase,
  onSelectRow,
  onOpenSettings,
  onOpenSearch,
  onWorkspaceRestored,
  onWorkspaceSwitched,
}: SidebarProps) {
  const [collapsed, setCollapsed] = useState(false);
  const [filter, setFilter] = useState("");
  const [pagesExpanded, setPagesExpanded] = useState(true);
  const [databasesExpanded, setDatabasesExpanded] = useState(true);
  const [trashExpanded, setTrashExpanded] = useState(false);
  const [renamingDb, setRenamingDb] = useState<string | null>(null);
  const [dbTitle, setDbTitle] = useState("");
  const [confirmingDb, setConfirmingDb] = useState<string | null>(null);
  const [workspaceMenuOpen, setWorkspaceMenuOpen] = useState(false);
  const [backupOpen, setBackupOpen] = useState(false);
  const [restoreOpen, setRestoreOpen] = useState(false);
  const [favoritesExpanded, setFavoritesExpanded] = useState(true);
  const [recentExpanded, setRecentExpanded] = useState(true);
  const [templatesExpanded, setTemplatesExpanded] = useState(false);
  const [templatePickerOpen, setTemplatePickerOpen] = useState(false);
  const workspaceMenuRef = useRef<HTMLDivElement | null>(null);
  const toast = useToast();

  const queryClient = useQueryClient();
  const { data: pageTree = [], isLoading } = usePageTree();
  const { createPage, renamePage, deletePage, movePage, rebuildIndex } = useWorkspaceMutations();

  const { data: databases = [] } = useQuery<DatabaseDoc[]>({
    queryKey: ["databases"],
    queryFn: () => WorkspaceService.listDatabases(),
  });

  const createDatabase = useMutation({
    mutationFn: () => WorkspaceService.createDatabase("Untitled Database"),
    onSuccess: (newDb) => {
      void queryClient.invalidateQueries({ queryKey: ["databases"] });
      onSelectDatabase?.(newDb.id);
    },
  });

  const { data: trash = [] } = useQuery<PageNode[]>({
    queryKey: ["trash"],
    queryFn: () => WorkspaceService.listTrash(),
  });

  const { data: starredPages = [] } = useQuery<PageNode[]>({
    queryKey: ["starredPages"],
    queryFn: () => WorkspaceService.listStarredPages(),
  });

  const { data: recentPages = [] } = useQuery<RecentPage[]>({
    queryKey: ["recentPages"],
    queryFn: () => WorkspaceService.listRecentPages(8),
    // Access history changes outside React Query, so refetch whenever the
    // window regains focus and keep the list stale in between.
    staleTime: 0,
    refetchOnWindowFocus: true,
  });

  const { data: templates = [] } = useQuery<PageNode[]>({
    queryKey: ["templates"],
    queryFn: () => WorkspaceService.listTemplates(),
  });

  const toggleStar = useMutation({
    mutationFn: ({ id, starred }: { id: string; starred: boolean }) =>
      WorkspaceService.setPageStarred(id, starred),
    onSuccess: (doc) => {
      if (doc) queryClient.setQueryData(["page", doc.id], doc);
      void queryClient.invalidateQueries({ queryKey: ["pageTree"] });
      void queryClient.invalidateQueries({ queryKey: ["starredPages"] });
    },
    onError: (err) =>
      toast.show("Could not update favorites", { tone: "error", detail: String(err) }),
  });

  const createFromTemplate = useMutation({
    mutationFn: ({ templateId, parentId }: { templateId: string; parentId: string }) =>
      WorkspaceService.createFromTemplate(templateId, parentId),
    onSuccess: (doc) => {
      setTemplatePickerOpen(false);
      void queryClient.invalidateQueries({ queryKey: ["pageTree"] });
      void queryClient.invalidateQueries({ queryKey: ["templates"] });
      onSelectPage(doc.id);
      toast.show("Page created from template", { tone: "success" });
    },
    onError: (err) =>
      toast.show("Could not create the page from the template", {
        tone: "error",
        detail: String(err),
      }),
  });

  const refreshTree = () => {
    void queryClient.invalidateQueries({ queryKey: ["pageTree"] });
    void queryClient.invalidateQueries({ queryKey: ["trash"] });
  };

  const restorePage = useMutation({
    mutationFn: (id: string) => WorkspaceService.restorePage(id),
    onSuccess: () => {
      refreshTree();
      toast.show("Page restored", { tone: "success" });
    },
    onError: (err) => toast.show("Could not restore the page", { tone: "error", detail: String(err) }),
  });

  const purgePage = useMutation({
    mutationFn: (id: string) => WorkspaceService.purgePage(id),
    onSuccess: () => {
      refreshTree();
      toast.show("Page permanently deleted", { tone: "success" });
    },
    onError: (err) => toast.show("Could not delete the page", { tone: "error", detail: String(err) }),
  });

  const emptyTrash = useMutation({
    mutationFn: () => WorkspaceService.emptyTrash(),
    onSuccess: () => {
      refreshTree();
      toast.show("Trash emptied", { tone: "success" });
    },
    onError: (err) => toast.show("Could not empty the trash", { tone: "error", detail: String(err) }),
  });

  const duplicatePage = useMutation({
    mutationFn: (id: string) => WorkspaceService.duplicatePage(id),
    onSuccess: () => {
      refreshTree();
      toast.show("Page duplicated", { tone: "success" });
    },
    onError: (err) => toast.show("Could not duplicate the page", { tone: "error", detail: String(err) }),
  });

  const renameDatabase = useMutation({
    mutationFn: ({ id, title }: { id: string; title: string }) =>
      WorkspaceService.renameDatabase(id, title),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["databases"] });
    },
  });

  const deleteDatabase = useMutation({
    mutationFn: (id: string) => WorkspaceService.deleteDatabase(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["databases"] });
      toast.show("Database deleted", { tone: "success" });
    },
    onError: (err) => toast.show("Could not delete the database", { tone: "error", detail: String(err) }),
  });

  useEffect(() => {
    const unsubDatabase = events.databaseUpdated.on(() => {
      void queryClient.invalidateQueries({ queryKey: ["databases"] });
    });
    // A sync can delete pages from disk, which changes the trash too.
    const unsubTree = events.treeUpdated.on(() => {
      void queryClient.invalidateQueries({ queryKey: ["trash"] });
      void queryClient.invalidateQueries({ queryKey: ["starredPages"] });
      void queryClient.invalidateQueries({ queryKey: ["templates"] });
    });
    return () => {
      unsubDatabase();
      unsubTree();
    };
  }, [queryClient]);

  useEffect(() => {
    if (!workspaceMenuOpen) return;
    const onPointerDown = (event: MouseEvent) => {
      if (workspaceMenuRef.current && !workspaceMenuRef.current.contains(event.target as Node)) {
        setWorkspaceMenuOpen(false);
      }
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setWorkspaceMenuOpen(false);
    };
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [workspaceMenuOpen]);

  const query = filter.trim().toLowerCase();
  const visiblePages = useMemo(() => {
    if (!query) return pageTree;
    const keep = (node: PageNode): PageNode | null => {
      const children = (node.children || [])
        .map((child) => (child ? keep(child) : null))
        .filter((child): child is PageNode => child !== null);
      const selfMatches = (node.title || "").toLowerCase().includes(query);
      if (!selfMatches && children.length === 0) return null;
      return { ...node, children };
    };
    return pageTree.map(keep).filter((node): node is PageNode => node !== null);
  }, [pageTree, query]);

  const visibleDatabases = useMemo(
    () =>
      query
        ? databases.filter((db) => (db.title || "").toLowerCase().includes(query))
        : databases,
    [databases, query],
  );

  const visibleStarred = query
    ? starredPages.filter((page) => (page.title || "").toLowerCase().includes(query))
    : starredPages;
  const visibleRecent = query
    ? recentPages.filter((page) => (page.title || "").toLowerCase().includes(query))
    : recentPages;
  const visibleTemplates = query
    ? templates.filter((template) => (template.title || "").toLowerCase().includes(query))
    : templates;

  const addPage = () => {
    setPagesExpanded(true);
    createPage.mutate({ parentId: "", title: "Untitled" });
  };

  if (collapsed) {
    return (
      <aside className="flex h-screen w-12 shrink-0 flex-col items-center justify-between border-r border-[var(--border)] bg-[var(--sidebar-bg)] py-3 select-none">
        <div className="flex flex-col items-center gap-1">
          <button
            type="button"
            onClick={() => setCollapsed(false)}
            className="rounded-md p-1.5 text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            title="Expand sidebar"
          >
            <PanelLeft className="h-4 w-4" />
          </button>
          <button
            type="button"
            onClick={onOpenSearch}
            className="rounded-md p-1.5 text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            title="Search"
          >
            <Search className="h-4 w-4" />
          </button>
          <button
            type="button"
            onClick={addPage}
            className="rounded-md p-1.5 text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            title="New page"
          >
            <Plus className="h-4 w-4" />
          </button>
        </div>
        <button
          type="button"
          onClick={onOpenSettings}
          className="rounded-md p-1.5 text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
          title="Settings"
        >
          <Settings className="h-4 w-4" />
        </button>
      </aside>
    );
  }

  return (
    <>
    <aside className="flex h-screen w-[var(--sidebar-width)] shrink-0 flex-col border-r border-[var(--border)] bg-[var(--sidebar-bg)] select-none">
      {/* Workspace header */}
      <div className="flex items-center gap-2 px-3 py-2.5">
        <WorkspaceSwitcher onSwitched={onWorkspaceSwitched} />
        <div className="relative flex items-center gap-0.5" ref={workspaceMenuRef}>
          <button
            type="button"
            onClick={() => rebuildIndex.mutate()}
            disabled={rebuildIndex.isPending}
            className="rounded-[var(--radius-sm)] p-1 text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)] disabled:opacity-50"
            title="Rebuild search index"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${rebuildIndex.isPending ? "animate-spin" : ""}`} />
          </button>
          <button
            type="button"
            onClick={() => setWorkspaceMenuOpen((value) => !value)}
            aria-haspopup="menu"
            aria-expanded={workspaceMenuOpen}
            className="rounded-[var(--radius-sm)] p-1 text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            title="Workspace actions"
          >
            <MoreHorizontal className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={() => {
              setWorkspaceMenuOpen(false);
              setCollapsed(true);
            }}
            className="rounded-[var(--radius-sm)] p-1 text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            title="Collapse sidebar"
          >
            <PanelLeftClose className="h-3.5 w-3.5" />
          </button>

          {workspaceMenuOpen && (
            <div
              role="menu"
              className="absolute right-0 top-full z-30 mt-1 w-52 rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--elevated)] p-1 shadow-[var(--shadow-lg)]"
            >
              <button
                type="button"
                role="menuitem"
                onClick={() => {
                  setWorkspaceMenuOpen(false);
                  setBackupOpen(true);
                }}
                className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[12px] text-[var(--foreground-soft)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
              >
                <HardDriveDownload className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
                <span>Back up workspace…</span>
              </button>
              <button
                type="button"
                role="menuitem"
                onClick={() => {
                  setWorkspaceMenuOpen(false);
                  setRestoreOpen(true);
                }}
                className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[12px] text-[var(--foreground-soft)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
              >
                <ArchiveRestore className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
                <span>Restore from backup…</span>
              </button>
            </div>
          )}
        </div>
      </div>

      {/* Filter */}
      <div className="px-2.5 pb-2">
        <div className="flex items-center gap-1.5 rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--background)] px-2 py-[6px] transition-colors focus-within:border-[var(--accent)]">
          <Search className="h-3.5 w-3.5 shrink-0 text-[var(--muted-faint)]" />
          <input
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder="Filter pages…"
            className="min-w-0 flex-1 bg-transparent text-[12.5px] outline-none placeholder:text-[var(--muted-faint)]"
          />
          {filter && (
            <button
              type="button"
              onClick={() => setFilter("")}
              className="text-[10.5px] text-[var(--muted)] hover:text-[var(--foreground)]"
            >
              Clear
            </button>
          )}
        </div>
      </div>

      {/* Tree */}
      <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-2">
        <Section
          label="Favorites"
          count={visibleStarred.length}
          expanded={favoritesExpanded}
          onToggle={() => setFavoritesExpanded((value) => !value)}
        >
          {visibleStarred.length === 0 ? (
            <EmptyHint
              text={query ? `No favorites match “${filter}”` : "Star a page from its header to pin it here"}
            />
          ) : (
            visibleStarred.map((page) => (
              <div
                key={page.id}
                className="group flex w-full items-center gap-1 rounded-[var(--radius-sm)] text-[12.5px] text-[var(--foreground-soft)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
              >
                <button
                  type="button"
                  onClick={() => onSelectPage(page.id)}
                  className="flex min-w-0 flex-1 items-center gap-2 py-[5px] pl-2 text-left"
                >
                  {page.icon ? (
                    <span className="w-3.5 shrink-0 text-center text-[12px] leading-none">{page.icon}</span>
                  ) : (
                    <FileText className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
                  )}
                  <span className="min-w-0 flex-1 truncate">{page.title || "Untitled"}</span>
                </button>
                <button
                  type="button"
                  title="Remove from favorites"
                  onClick={() => toggleStar.mutate({ id: page.id, starred: false })}
                  className="mr-1 shrink-0 rounded p-0.5 text-[var(--accent)] transition-colors hover:bg-black/[0.06] dark:hover:bg-white/10"
                >
                  <Star className="h-3 w-3 fill-current" />
                </button>
              </div>
            ))
          )}
        </Section>

        <Section
          label="Recent"
          count={visibleRecent.length}
          expanded={recentExpanded}
          onToggle={() => setRecentExpanded((value) => !value)}
        >
          {visibleRecent.length === 0 ? (
            <EmptyHint
              text={query ? `No recent pages match “${filter}”` : "Pages you open show up here"}
            />
          ) : (
            <RecentPages
              items={visibleRecent}
              onOpen={(page) =>
                page.databaseId && onSelectRow
                  ? onSelectRow(page.databaseId, page.id)
                  : onSelectPage(page.id)
              }
            />
          )}
        </Section>

        <Section
          label="Templates"
          count={visibleTemplates.length}
          expanded={templatesExpanded}
          onToggle={() => setTemplatesExpanded((value) => !value)}
        >
          {visibleTemplates.length === 0 ? (
            <EmptyHint
              text={
                query
                  ? `No templates match “${filter}”`
                  : "Save a page as a template from its ⋯ menu"
              }
            />
          ) : (
            visibleTemplates.map((template) => (
              <div
                key={template.id}
                className="group flex w-full items-center gap-1 rounded-[var(--radius-sm)] text-[12.5px] text-[var(--foreground-soft)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
              >
                <button
                  type="button"
                  onClick={() => onSelectPage(template.id)}
                  className="flex min-w-0 flex-1 items-center gap-2 py-[5px] pl-2 text-left"
                >
                  {template.icon ? (
                    <span className="w-3.5 shrink-0 text-center text-[12px] leading-none">
                      {template.icon}
                    </span>
                  ) : (
                    <LayoutTemplate className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
                  )}
                  <span className="min-w-0 flex-1 truncate">{template.title || "Untitled template"}</span>
                </button>
                <button
                  type="button"
                  title="New page from this template"
                  disabled={createFromTemplate.isPending}
                  onClick={() =>
                    createFromTemplate.mutate({
                      templateId: template.id,
                      parentId: selectedPageId ?? "",
                    })
                  }
                  className="mr-1 shrink-0 rounded p-0.5 text-[var(--muted)] opacity-0 transition-all hover:bg-black/[0.06] hover:text-[var(--foreground)] group-hover:opacity-100 disabled:opacity-40 dark:hover:bg-white/10"
                >
                  <FilePlus className="h-3 w-3" />
                </button>
              </div>
            ))
          )}
          <button
            type="button"
            onClick={() => setTemplatePickerOpen(true)}
            className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] py-[5px] pl-2 pr-1.5 text-left text-[12px] text-[var(--accent)] transition-colors hover:bg-[var(--sidebar-hover)]"
          >
            <FilePlus className="h-3.5 w-3.5 shrink-0" />
            <span className="truncate">New from template…</span>
          </button>
        </Section>

        <Section
          label="Pages"
          count={visiblePages.length}
          expanded={pagesExpanded}
          onToggle={() => setPagesExpanded((v) => !v)}
          onAdd={addPage}
          addTitle="New page"
        >
          {isLoading ? (
            <Skeleton rows={3} />
          ) : visiblePages.length === 0 ? (
            <EmptyHint
              text={query ? `No pages match “${filter}”` : "No pages yet"}
              action={query ? undefined : { label: "Create a page", onClick: addPage }}
            />
          ) : (
            visiblePages.map((page) => (
              <PageTreeItem
                key={page.id}
                node={page}
                depth={0}
                forceOpen={Boolean(query)}
                selectedId={selectedPageId}
                onSelect={onSelectPage}
                onCreateChild={(parentId) => {
                  createPage.mutate({ parentId, title: "Untitled" });
                }}
                onRename={(id, title) => renamePage.mutate({ id, title })}
                onDelete={(id) => deletePage.mutate(id)}
                onDuplicate={(id) => duplicatePage.mutate(id)}
                onMove={(id, newParentId, newSortOrder) =>
                  movePage.mutate({ id, newParentId, newSortOrder })
                }
                onToggleStar={(node) =>
                  toggleStar.mutate({ id: node.id, starred: !node.starred })
                }
              />
            ))
          )}
        </Section>

        <Section
          label="Databases"
          count={visibleDatabases.length}
          expanded={databasesExpanded}
          onToggle={() => setDatabasesExpanded((v) => !v)}
          onAdd={() => createDatabase.mutate()}
          addTitle="New database"
        >
          {visibleDatabases.length === 0 ? (
            <EmptyHint
              text={query ? `No databases match “${filter}”` : "No databases yet"}
              action={query ? undefined : { label: "Create a database", onClick: () => createDatabase.mutate() }}
            />
          ) : (
            visibleDatabases.map((db) => {
              const renaming = renamingDb === db.id;
              const confirming = confirmingDb === db.id;
              return (
                <div
                  key={db.id}
                  onClick={() => !renaming && onSelectDatabase?.(db.id)}
                  className={`group relative flex w-full cursor-pointer items-center gap-2 rounded-[var(--radius-sm)] py-[5px] pl-2 pr-1.5 text-left text-[12.5px] transition-colors ${
                    selectedDatabaseId === db.id
                      ? "bg-[var(--sidebar-active)] font-medium text-[var(--foreground)]"
                      : "text-[var(--foreground-soft)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
                  }`}
                >
                  {selectedDatabaseId === db.id && (
                    <span className="absolute left-0 top-1/2 h-3.5 w-[2px] -translate-y-1/2 rounded-full bg-[var(--accent)]" />
                  )}
                  <Table2 className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
                  {renaming ? (
                    <input
                      autoFocus
                      value={dbTitle}
                      onClick={(e) => e.stopPropagation()}
                      onChange={(e) => setDbTitle(e.target.value)}
                      onBlur={() => {
                        const next = dbTitle.trim();
                        if (next && next !== db.title) renameDatabase.mutate({ id: db.id, title: next });
                        setRenamingDb(null);
                      }}
                      onKeyDown={(e) => {
                        if (e.key === "Enter") {
                          const next = dbTitle.trim();
                          if (next && next !== db.title) {
                            renameDatabase.mutate({ id: db.id, title: next });
                          }
                          setRenamingDb(null);
                        }
                        if (e.key === "Escape") setRenamingDb(null);
                      }}
                      className="min-w-0 flex-1 rounded border border-[var(--accent)] bg-[var(--background)] px-1 py-0 text-[12.5px] outline-none"
                    />
                  ) : confirming ? (
                    <div className="flex min-w-0 flex-1 items-center gap-1" onClick={(e) => e.stopPropagation()}>
                      <span className="truncate text-[11.5px] text-[var(--danger)]">Delete?</span>
                      <button
                        type="button"
                        onClick={() => {
                          setConfirmingDb(null);
                          deleteDatabase.mutate(db.id);
                        }}
                        className="rounded-[3px] bg-[var(--danger)] px-1.5 py-0.5 text-[10.5px] font-medium text-white"
                      >
                        Yes
                      </button>
                      <button
                        type="button"
                        onClick={() => setConfirmingDb(null)}
                        className="rounded-[3px] px-1 py-0.5 text-[10.5px] text-[var(--muted)] hover:bg-[var(--sidebar-hover)]"
                      >
                        No
                      </button>
                    </div>
                  ) : (
                    <>
                      <span className="truncate">{db.title || "Untitled Database"}</span>
                      <div className="ml-auto flex shrink-0 items-center gap-px opacity-0 transition-opacity group-hover:opacity-100">
                        <IconButton
                          title="Rename"
                          onClick={(e) => {
                            e.stopPropagation();
                            setDbTitle(db.title);
                            setRenamingDb(db.id);
                          }}
                        >
                          <Edit2 className="h-3 w-3" />
                        </IconButton>
                        <IconButton
                          title="Delete database"
                          danger
                          onClick={(e) => {
                            e.stopPropagation();
                            setConfirmingDb(db.id);
                          }}
                        >
                          <Trash2 className="h-3 w-3" />
                        </IconButton>
                      </div>
                    </>
                  )}
                </div>
              );
            })
          )}
        </Section>

        <Section
          label="Trash"
          count={trash.length}
          expanded={trashExpanded}
          onToggle={() => setTrashExpanded((v) => !v)}
          onAdd={() => {
            if (trash.length === 0) return;
            if (window.confirm(`Permanently delete ${trash.length} page(s)?`)) emptyTrash.mutate();
          }}
          addTitle="Empty trash"
          addIcon={<Trash2 className="h-3.5 w-3.5" />}
        >
          {trash.length === 0 ? (
            <EmptyHint text="Nothing in the trash" />
          ) : (
            trash.map((node) => (
              <div
                key={node.id}
                className="group relative flex w-full items-center gap-2 rounded-[var(--radius-sm)] py-[5px] pl-2 pr-1.5 text-[12.5px] text-[var(--foreground-soft)]"
              >
                {node.icon ? (
                  <span className="w-3.5 shrink-0 text-center text-[12px] leading-none">{node.icon}</span>
                ) : (
                  <FileText className="h-3.5 w-3.5 shrink-0 text-[var(--muted-faint)]" />
                )}
                <span className="truncate text-[var(--muted)] line-through decoration-[var(--border-strong)]">
                  {node.title || "Untitled"}
                </span>
                <div className="ml-auto flex shrink-0 items-center gap-px opacity-0 transition-opacity group-hover:opacity-100">
                  <IconButton
                    title="Restore"
                    onClick={(e) => {
                      e.stopPropagation();
                      restorePage.mutate(node.id);
                    }}
                  >
                    <RotateCcw className="h-3 w-3" />
                  </IconButton>
                  <IconButton
                    title="Delete permanently"
                    danger
                    onClick={(e) => {
                      e.stopPropagation();
                      purgePage.mutate(node.id);
                    }}
                  >
                    <Trash2 className="h-3 w-3" />
                  </IconButton>
                </div>
              </div>
            ))
          )}
        </Section>
      </div>

      {/* Footer */}
      <div className="flex items-center justify-between gap-1 border-t border-[var(--border)] px-2 py-1.5">
        <SyncStatusBadge onClick={onOpenSettings} />
        <div className="flex items-center gap-0.5">
          <button
            type="button"
            onClick={onOpenSettings}
            className="rounded-[var(--radius-sm)] p-1 text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            title="Sync & workspace settings"
          >
            <Settings className="h-3.5 w-3.5" />
          </button>
          <ThemeToggle />
        </div>
      </div>
      </aside>

      <BackupDialog open={backupOpen} onClose={() => setBackupOpen(false)} />
      <RestoreDialog
        open={restoreOpen}
        onClose={() => setRestoreOpen(false)}
        onRestored={onWorkspaceRestored}
      />

      <DialogShell
        open={templatePickerOpen}
        title="New from template"
        subtitle={
          selectedPageId
            ? "Create a copy under the selected page"
            : "Create a copy at the top level"
        }
        icon={<LayoutTemplate className="h-4 w-4" />}
        onClose={() => setTemplatePickerOpen(false)}
      >
        <div className="p-2">
          {templates.length === 0 ? (
            <div className="px-2 py-6 text-center text-[12px] leading-relaxed text-[var(--muted)]">
              No templates yet. Open a page and choose “Save as template” from its ⋯ menu.
            </div>
          ) : (
            templates.map((template) => (
              <button
                key={template.id}
                type="button"
                disabled={createFromTemplate.isPending}
                onClick={() =>
                  createFromTemplate.mutate({
                    templateId: template.id,
                    parentId: selectedPageId ?? "",
                  })
                }
                className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-2 text-left text-[12.5px] text-[var(--foreground-soft)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)] disabled:opacity-50"
              >
                {template.icon ? (
                  <span className="w-3.5 shrink-0 text-center text-[12px] leading-none">
                    {template.icon}
                  </span>
                ) : (
                  <LayoutTemplate className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
                )}
                <span className="min-w-0 flex-1 truncate">{template.title || "Untitled template"}</span>
                <FilePlus className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
              </button>
            ))
          )}
        </div>
      </DialogShell>
    </>
  );
}

function Section({
  label,
  count,
  expanded,
  onToggle,
  onAdd,
  addTitle,
  addIcon,
  children,
}: {
  label: string;
  count: number;
  expanded: boolean;
  onToggle: () => void;
  onAdd?: () => void;
  addTitle?: string;
  addIcon?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <div className="mt-2 first:mt-0">
      <div className="group flex items-center gap-1 py-1 pl-0.5 pr-1">
        <button
          type="button"
          onClick={onToggle}
          className="flex flex-1 items-center gap-1 text-[10.5px] font-semibold uppercase tracking-[0.06em] text-[var(--muted)] transition-colors hover:text-[var(--foreground)]"
        >
          {expanded ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
          <span>{label}</span>
          {count > 0 && (
            <span className="ml-0.5 text-[10px] font-normal tabular-nums text-[var(--muted-faint)]">
              {count}
            </span>
          )}
        </button>
        {onAdd && (
          <button
            type="button"
            onClick={onAdd}
            className="rounded-[var(--radius-sm)] p-0.5 text-[var(--muted)] opacity-0 transition-all hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)] group-hover:opacity-100"
            title={addTitle}
          >
            {addIcon ?? <Plus className="h-3.5 w-3.5" />}
          </button>
        )}
      </div>
      {expanded && <div className="space-y-px">{children}</div>}
    </div>
  );
}

function EmptyHint({
  text,
  action,
}: {
  text: string;
  action?: { label: string; onClick: () => void };
}) {
  return (
    <div className="px-2 py-3 text-[11.5px] leading-relaxed text-[var(--muted)]">
      {text}
      {action && (
        <button
          type="button"
          onClick={action.onClick}
          className="mt-1 block text-[var(--accent)] hover:underline"
        >
          {action.label}
        </button>
      )}
    </div>
  );
}

function Skeleton({ rows }: { rows: number }) {
  return (
    <div className="space-y-1.5 px-2 py-2">
      {Array.from({ length: rows }).map((_, i) => (
        <div
          key={i}
          className="h-3 animate-pulse rounded bg-[var(--sidebar-hover)]"
          style={{ width: `${70 - i * 12}%` }}
        />
      ))}
    </div>
  );
}

interface PageTreeItemProps {
  node: PageNode;
  depth: number;
  forceOpen: boolean;
  selectedId: string | null;
  onSelect: (id: string) => void;
  onCreateChild: (parentId: string) => void;
  onRename: (id: string, title: string) => void;
  onDelete: (id: string) => void;
  onDuplicate: (id: string) => void;
  onMove: (id: string, newParentId: string, newSortOrder: number) => void;
  onToggleStar: (node: PageNode) => void;
}

type DropPosition = "before" | "inside" | "after" | null;

function PageTreeItem({
  node,
  depth,
  forceOpen,
  selectedId,
  onSelect,
  onCreateChild,
  onRename,
  onDelete,
  onDuplicate,
  onMove,
  onToggleStar,
}: PageTreeItemProps) {
  const [expanded, setExpanded] = useState(depth === 0);
  const [isEditing, setIsEditing] = useState(false);
  const [editTitle, setEditTitle] = useState(node.title);
  const [dropPos, setDropPos] = useState<DropPosition>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  const hasChildren = Boolean(node.children && node.children.length > 0);
  const isSelected = selectedId === node.id;
  const open = forceOpen || expanded;

  useEffect(() => {
    if (isEditing) inputRef.current?.select();
  }, [isEditing]);

  const commitRename = () => {
    const next = editTitle.trim();
    if (next && next !== node.title) onRename(node.id, next);
    setIsEditing(false);
  };

  const handleDragOver = (e: React.DragEvent) => {
    e.preventDefault();
    const rect = e.currentTarget.getBoundingClientRect();
    const offsetY = e.clientY - rect.top;
    if (offsetY < rect.height * 0.28) setDropPos("before");
    else if (offsetY > rect.height * 0.72) setDropPos("after");
    else setDropPos("inside");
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

  const dropRing =
    dropPos === "inside"
      ? "ring-1 ring-[var(--accent)] bg-[var(--accent-soft)]"
      : dropPos === "before"
        ? "before:absolute before:inset-x-1 before:-top-px before:h-[2px] before:rounded-full before:bg-[var(--accent)]"
        : dropPos === "after"
          ? "after:absolute after:inset-x-1 after:-bottom-px after:h-[2px] after:rounded-full after:bg-[var(--accent)]"
          : "";

  return (
    <div>
      <div
        draggable={!isEditing}
        onDragStart={(e) => {
          e.dataTransfer.setData("text/plain", node.id);
          e.dataTransfer.effectAllowed = "move";
        }}
        onDragOver={handleDragOver}
        onDragLeave={() => setDropPos(null)}
        onDrop={handleDrop}
        onClick={() => !isEditing && onSelect(node.id)}
        className={`group relative flex items-center gap-1 rounded-[var(--radius-sm)] py-[5px] pr-1 text-[12.5px] transition-colors ${dropRing} ${
          isSelected
            ? "bg-[var(--sidebar-active)] font-medium text-[var(--foreground)]"
            : "text-[var(--foreground-soft)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
        }`}
        style={{ paddingLeft: `${Math.min(depth, 6) * 11 + 4}px` }}
      >
        {isSelected && (
          <span className="absolute left-0 top-1/2 h-3.5 w-[2px] -translate-y-1/2 rounded-full bg-[var(--accent)]" />
        )}

        {hasChildren ? (
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              setExpanded((v) => !v);
            }}
            className="-ml-0.5 shrink-0 rounded p-0.5 text-[var(--muted)] transition-colors hover:bg-black/5 hover:text-[var(--foreground)] dark:hover:bg-white/10"
          >
            {open ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
          </button>
        ) : (
          <span className="w-3 shrink-0" />
        )}

        {node.icon ? (
          <span className="w-3.5 shrink-0 text-center text-[12px] leading-none">{node.icon}</span>
        ) : (
          <FileText className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
        )}

        {isEditing ? (
          <input
            ref={inputRef}
            value={editTitle}
            autoFocus
            onChange={(e) => setEditTitle(e.target.value)}
            onBlur={commitRename}
            onClick={(e) => e.stopPropagation()}
            onKeyDown={(e) => {
              if (e.key === "Enter") commitRename();
              if (e.key === "Escape") {
                setEditTitle(node.title);
                setIsEditing(false);
              }
            }}
            className="min-w-0 flex-1 rounded border border-[var(--accent)] bg-[var(--background)] px-1 py-0 text-[12.5px] outline-none"
          />
        ) : (
          <span className="min-w-0 flex-1 truncate">{node.title || "Untitled"}</span>
        )}

        {!isEditing && node.starred && (
          <Star className="h-3 w-3 shrink-0 fill-current text-[var(--accent)]" aria-hidden="true" />
        )}

        {!isEditing && (
          <div className="flex shrink-0 items-center gap-px opacity-0 transition-opacity focus-within:opacity-100 group-hover:opacity-100">
            <IconButton
              title={node.starred ? "Remove from favorites" : "Add to favorites"}
              active={node.starred}
              onClick={(e) => {
                e.stopPropagation();
                onToggleStar(node);
              }}
            >
              <Star className={`h-3 w-3 ${node.starred ? "fill-current" : ""}`} />
            </IconButton>
            <IconButton
              title="Add sub-page"
              onClick={(e) => {
                e.stopPropagation();
                onCreateChild(node.id);
                setExpanded(true);
              }}
            >
              <Plus className="h-3 w-3" />
            </IconButton>
            <IconButton
              title="Rename"
              onClick={(e) => {
                e.stopPropagation();
                setEditTitle(node.title);
                setIsEditing(true);
              }}
            >
              <Edit2 className="h-3 w-3" />
            </IconButton>
            <IconButton
              title="Duplicate"
              onClick={(e) => {
                e.stopPropagation();
                onDuplicate(node.id);
              }}
            >
              <Copy className="h-3 w-3" />
            </IconButton>
            <IconButton
              title="Move to trash"
              danger
              onClick={(e) => {
                e.stopPropagation();
                onDelete(node.id);
              }}
            >
              <Trash2 className="h-3 w-3" />
            </IconButton>
          </div>
        )}
      </div>

      {open && hasChildren && (
        <div className="space-y-px">
          {node.children.map(
            (child) =>
              child && (
                <PageTreeItem
                  key={child.id}
                  node={child}
                  depth={depth + 1}
                  forceOpen={forceOpen}
                  selectedId={selectedId}
                  onSelect={onSelect}
                  onCreateChild={onCreateChild}
                  onRename={onRename}
                  onDelete={onDelete}
                  onDuplicate={onDuplicate}
                  onMove={onMove}
                  onToggleStar={onToggleStar}
                />
              ),
          )}
        </div>
      )}
    </div>
  );
}

function IconButton({
  children,
  onClick,
  title,
  danger,
  active,
}: {
  children: React.ReactNode;
  onClick: (e: React.MouseEvent) => void;
  title: string;
  danger?: boolean;
  /** Keeps the icon visible with the accent color, for a pressed toggle. */
  active?: boolean;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      title={title}
      className={`rounded p-0.5 transition-colors hover:bg-black/[0.06] dark:hover:bg-white/10 ${
        active
          ? "text-[var(--accent)] hover:text-[var(--accent)]"
          : danger
            ? "text-[var(--muted)] hover:text-[var(--danger)]"
            : "text-[var(--muted)] hover:text-[var(--foreground)]"
      }`}
    >
      {children}
    </button>
  );
}
