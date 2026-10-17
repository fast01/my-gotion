import React, { useState, useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { AppService, WorkspaceService, type DatabaseDoc, type DatabaseRow } from "./mygo";
import { Sidebar } from "./components/Sidebar";
import { Editor } from "./components/editor/Editor";
import { QuickSearchModal } from "./components/search/QuickSearchModal";
import { DatabaseView } from "./components/database/DatabaseView";
import { RowDetailPage } from "./components/database/RowDetailPage";
import { SyncSettingsModal } from "./components/sync/SyncSettingsModal";
import { useWorkspaceMutations } from "./hooks/useWorkspace";
import { Activity, Search } from "lucide-react";

export function App() {
  const [selectedPageId, setSelectedPageId] = useState<string | null>(null);
  const [selectedDatabaseId, setSelectedDatabaseId] = useState<string | null>(null);
  const [selectedRowId, setSelectedRowId] = useState<string | null>(null);
  const [searchOpen, setSearchOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const { renamePage } = useWorkspaceMutations();

  const { data: ping } = useQuery({
    queryKey: ["app", "ping"],
    queryFn: () => AppService.ping(),
  });

  const { data: activePage, isLoading: isPageLoading } = useQuery({
    queryKey: ["page", selectedPageId],
    queryFn: () => (selectedPageId ? WorkspaceService.getPage(selectedPageId) : null),
    enabled: !!selectedPageId,
  });

  const { data: activeDatabase, refetch: refetchDatabase } = useQuery<DatabaseDoc | null>({
    queryKey: ["database", selectedDatabaseId],
    queryFn: () => (selectedDatabaseId ? WorkspaceService.getDatabase(selectedDatabaseId) : null),
    enabled: !!selectedDatabaseId,
  });

  const { data: databaseRows = [], refetch: refetchRows } = useQuery<DatabaseRow[]>({
    queryKey: ["databaseRows", selectedDatabaseId],
    queryFn: () => (selectedDatabaseId ? WorkspaceService.getDatabaseRows(selectedDatabaseId, "", true) : []),
    enabled: !!selectedDatabaseId,
  });

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && (e.key === "k" || e.key === "p")) {
        e.preventDefault();
        setSearchOpen((prev) => !prev);
      }
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => {
      window.removeEventListener("keydown", handleKeyDown);
    };
  }, []);

  const handleSelectPage = (id: string) => {
    setSelectedPageId(id);
    setSelectedDatabaseId(null);
    setSelectedRowId(null);
  };

  const handleSelectDatabase = (id: string) => {
    setSelectedDatabaseId(id);
    setSelectedPageId(null);
    setSelectedRowId(null);
  };

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-[var(--background)] text-[var(--foreground)] font-sans">
      <Sidebar
        selectedPageId={selectedPageId}
        selectedDatabaseId={selectedDatabaseId}
        onSelectPage={handleSelectPage}
        onSelectDatabase={handleSelectDatabase}
        onOpenSettings={() => setSettingsOpen(true)}
      />

      <div className="flex flex-col flex-1 min-w-0">
        <header className="h-11 border-b border-[var(--border)] px-4 flex items-center justify-between bg-[var(--card)] shrink-0">
          <div className="flex items-center gap-2 text-xs text-[var(--muted)] truncate">
            <span>Workspace</span>
            {activePage && (
              <>
                <span>/</span>
                <span className="text-[var(--foreground)] font-medium truncate">{activePage.title}</span>
              </>
            )}
            {activeDatabase && (
              <>
                <span>/</span>
                <span className="text-[var(--foreground)] font-medium truncate">{activeDatabase.title}</span>
              </>
            )}
          </div>

          <div className="flex items-center gap-3">
            <button
              onClick={() => setSearchOpen(true)}
              className="flex items-center gap-1.5 px-2 py-1 rounded-md text-xs text-[var(--muted)] hover:text-[var(--foreground)] hover:bg-[var(--sidebar-hover)] border border-[var(--border)] cursor-pointer"
              title="Quick Search (Cmd+K or Ctrl+P)"
            >
              <Search className="w-3.5 h-3.5" />
              <span>Search...</span>
              <kbd className="text-[10px] bg-black/5 dark:bg-white/10 px-1 py-0.5 rounded ml-1 font-mono">⌘K</kbd>
            </button>

            <div className="flex items-center gap-1.5 text-xs text-[var(--muted)]">
              <Activity className="w-3.5 h-3.5 text-emerald-500" />
              <span>Go IPC: {ping ?? "ok"}</span>
            </div>
          </div>
        </header>

        <main className="flex-1 overflow-y-auto p-12 max-w-4xl w-full mx-auto">
          {/* 1. Database Row Detail view */}
          {selectedDatabaseId && selectedRowId && activeDatabase ? (
            <RowDetailPage
              database={activeDatabase}
              rowId={selectedRowId}
              onBack={() => setSelectedRowId(null)}
              onRefreshDatabase={() => {
                void refetchDatabase();
                void refetchRows();
              }}
            />
          ) : /* 2. Database Table View */
          selectedDatabaseId && activeDatabase ? (
            <DatabaseView
              database={activeDatabase}
              rows={databaseRows}
              onOpenRow={(rowId) => setSelectedRowId(rowId)}
              onRefresh={() => {
                void refetchDatabase();
                void refetchRows();
              }}
              onRenameDatabase={async (newTitle) => {
                // optional database rename
              }}
            />
          ) : /* 3. Standard Page Editor */
          selectedPageId ? (
            isPageLoading ? (
              <div className="text-xs text-[var(--muted)]">Loading document...</div>
            ) : activePage ? (
              <div className="space-y-6">
                <Editor
                  key={activePage.id}
                  pageId={activePage.id}
                  title={activePage.title}
                  initialContent={activePage.blocks}
                  onTitleChange={(newTitle) => {
                    renamePage.mutate({ id: activePage.id, title: newTitle });
                  }}
                />
              </div>
            ) : (
              <div className="text-xs text-[var(--muted)]">Page not found</div>
            )
          ) : (
            /* 4. Empty Workspace Welcome */
            <div className="flex flex-col items-center justify-center h-full text-center space-y-3 py-24">
              <div className="w-12 h-12 rounded-xl bg-[var(--sidebar-bg)] border border-[var(--border)] flex items-center justify-center text-[var(--accent)] font-bold text-lg">
                M
              </div>
              <h2 className="text-lg font-medium">Welcome to MyGotion</h2>
              <p className="text-xs text-[var(--muted)] max-w-sm">
                Create a page or database in the sidebar to begin writing and organizing your workspace.
              </p>
            </div>
          )}
        </main>
      </div>

      <QuickSearchModal
        open={searchOpen}
        onOpenChange={setSearchOpen}
        onSelectPage={handleSelectPage}
      />

      <SyncSettingsModal
        open={settingsOpen}
        onClose={() => setSettingsOpen(false)}
      />
    </div>
  );
}
