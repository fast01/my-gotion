import React, { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { AppService, WorkspaceService } from "./mygo";
import { Sidebar } from "./components/Sidebar";
import { Activity, FileText, Calendar, Clock } from "lucide-react";

export function App() {
  const [selectedPageId, setSelectedPageId] = useState<string | null>(null);

  const { data: ping } = useQuery({
    queryKey: ["app", "ping"],
    queryFn: () => AppService.ping(),
  });

  const { data: activePage, isLoading: isPageLoading } = useQuery({
    queryKey: ["page", selectedPageId],
    queryFn: () => (selectedPageId ? WorkspaceService.getPage(selectedPageId) : null),
    enabled: !!selectedPageId,
  });

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-[var(--background)] text-[var(--foreground)] font-sans">
      <Sidebar selectedPageId={selectedPageId} onSelectPage={(id) => setSelectedPageId(id)} />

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
          </div>

          <div className="flex items-center gap-3">
            <div className="flex items-center gap-1.5 text-xs text-[var(--muted)]">
              <Activity className="w-3.5 h-3.5 text-emerald-500" />
              <span>Go IPC: {ping ?? "ok"}</span>
            </div>
          </div>
        </header>

        <main className="flex-1 overflow-y-auto p-12 max-w-3xl w-full mx-auto">
          {selectedPageId ? (
            isPageLoading ? (
              <div className="text-xs text-[var(--muted)]">Loading document...</div>
            ) : activePage ? (
              <div className="space-y-6">
                <div className="space-y-2">
                  <h1 className="text-3xl font-bold tracking-tight text-[var(--foreground)]">
                    {activePage.title || "Untitled"}
                  </h1>
                  <div className="flex items-center gap-4 text-xs text-[var(--muted)] pt-2 border-b border-[var(--border)] pb-3">
                    <span className="flex items-center gap-1">
                      <Calendar className="w-3 h-3" />
                      Created: {new Date(activePage.createdAt).toLocaleDateString()}
                    </span>
                    <span className="flex items-center gap-1">
                      <Clock className="w-3 h-3" />
                      Updated: {new Date(activePage.updatedAt).toLocaleTimeString()}
                    </span>
                  </div>
                </div>

                <div className="py-8 text-sm text-[var(--muted)] border border-dashed border-[var(--border)] rounded-lg p-6 text-center">
                  <FileText className="w-8 h-8 mx-auto mb-2 text-[var(--muted)] opacity-50" />
                  <p className="font-medium text-[var(--foreground)]">Document Loaded</p>
                  <p className="text-xs mt-1">
                    Persisted atomically at <code className="bg-black/5 dark:bg-white/5 px-1 py-0.5 rounded">data/pages/{activePage.id}.json</code>
                  </p>
                  <p className="text-xs mt-1">
                    Indexed in SQLite <code className="bg-black/5 dark:bg-white/5 px-1 py-0.5 rounded">data/cache.db</code>
                  </p>
                  <p className="text-xs mt-4 text-[var(--accent)] font-medium">
                    Ready for Phase 2: TipTap Block Editor Integration
                  </p>
                </div>
              </div>
            ) : (
              <div className="text-xs text-[var(--muted)]">Page not found</div>
            )
          ) : (
            <div className="flex flex-col items-center justify-center h-full text-center space-y-3 py-24">
              <div className="w-12 h-12 rounded-xl bg-[var(--sidebar-bg)] border border-[var(--border)] flex items-center justify-center text-[var(--accent)] font-bold text-lg">
                M
              </div>
              <h2 className="text-lg font-medium">Welcome to MyGotion</h2>
              <p className="text-xs text-[var(--muted)] max-w-sm">
                Create a page in the sidebar or select an existing page to begin writing.
              </p>
            </div>
          )}
        </main>
      </div>
    </div>
  );
}
