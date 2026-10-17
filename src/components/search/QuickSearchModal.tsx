import React, { useState, useEffect, useRef } from "react";
import { Command } from "cmdk";
import { Search, FileText, Loader2 } from "lucide-react";
import { WorkspaceService, type SearchResult } from "../../mygo";

interface QuickSearchModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSelectPage: (id: string) => void;
}

export function QuickSearchModal({ open, onOpenChange, onSelectPage }: QuickSearchModalProps) {
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<SearchResult[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const debounceRef = useRef<number | null>(null);

  useEffect(() => {
    if (!open) {
      setQuery("");
      setResults([]);
      return;
    }
  }, [open]);

  useEffect(() => {
    if (!query.trim()) {
      setResults([]);
      setIsLoading(false);
      return;
    }

    setIsLoading(true);
    clearTimeout(debounceRef.current ?? undefined);

    debounceRef.current = window.setTimeout(async () => {
      try {
        const hits = await WorkspaceService.searchPages(query.trim());
        setResults(hits || []);
      } catch (err) {
        console.error("Search failed:", err);
      } finally {
        setIsLoading(false);
      }
    }, 150);

    return () => {
      clearTimeout(debounceRef.current ?? undefined);
    };
  }, [query]);

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center pt-24 bg-black/40 backdrop-blur-xs select-none">
      <div className="relative w-full max-w-xl mx-4 overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)] shadow-2xl">
        <Command
          shouldFilter={false}
          className="flex flex-col w-full h-full text-[var(--foreground)]"
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              onOpenChange(false);
            }
          }}
        >
          <div className="flex items-center gap-2.5 px-3 py-3 border-b border-[var(--border)]">
            <Search className="w-4 h-4 text-[var(--muted)] shrink-0" />
            <Command.Input
              autoFocus
              value={query}
              onValueChange={setQuery}
              placeholder="Search pages or content..."
              className="w-full bg-transparent border-none text-sm outline-none placeholder:text-[var(--muted)]/50"
            />
            {isLoading && <Loader2 className="w-4 h-4 text-[var(--accent)] animate-spin shrink-0" />}
          </div>

          <Command.List className="max-h-80 overflow-y-auto p-2 space-y-1">
            {query.trim() && !isLoading && results.length === 0 && (
              <div className="py-8 text-center text-xs text-[var(--muted)]">
                No pages found matching &ldquo;{query}&rdquo;
              </div>
            )}

            {!query.trim() && (
              <div className="py-6 text-center text-xs text-[var(--muted)]">
                Type keywords to search across titles and block contents...
              </div>
            )}

            {results.map((hit) => (
              <Command.Item
                key={hit.id}
                value={hit.id}
                onSelect={() => {
                  onSelectPage(hit.id);
                  onOpenChange(false);
                }}
                className="flex items-start gap-2.5 px-2.5 py-2 rounded-lg cursor-pointer transition-colors text-xs hover:bg-[var(--sidebar-hover)] aria-selected:bg-[var(--sidebar-hover)]"
              >
                <FileText className="w-4 h-4 text-[var(--muted)] shrink-0 mt-0.5" />
                <div className="min-w-0 flex-1">
                  <div className="font-medium text-[var(--foreground)] truncate">
                    {hit.title || "Untitled"}
                  </div>
                  {hit.snippet && (
                    <div
                      className="text-[11px] text-[var(--muted)] mt-0.5 line-clamp-2 [&>mark]:bg-yellow-200 dark:[&>mark]:bg-yellow-800 [&>mark]:text-inherit [&>mark]:rounded-xs"
                      dangerouslySetInnerHTML={{ __html: hit.snippet }}
                    />
                  )}
                </div>
              </Command.Item>
            ))}
          </Command.List>

          <div className="px-3 py-2 border-t border-[var(--border)] flex items-center justify-between text-[11px] text-[var(--muted)]">
            <span>Navigation: ↑ ↓ Enter</span>
            <span>ESC to close</span>
          </div>
        </Command>
      </div>
    </div>
  );
}
