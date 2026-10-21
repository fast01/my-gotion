import React, { useState, useEffect, useRef } from "react";
import { Command } from "cmdk";
import { Search, FileText, Loader2, Table2, Rows3 } from "lucide-react";
import { WorkspaceService, type SearchResult } from "../../lib/api";
import { log } from "../../lib/logger";

interface QuickSearchModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Opens the page, database or database row the result describes. */
  onSelectResult: (hit: SearchResult) => void;
}

const KIND_LABELS: Record<string, string> = {
  page: "Page",
  database: "Database",
  row: "Record",
};

/** ResultIcon picks the glyph for a search hit kind. */
function ResultIcon({ kind }: { kind: string }) {
  if (kind === "database") return <Table2 className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />;
  if (kind === "row") return <Rows3 className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />;
  return <FileText className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />;
}

export function QuickSearchModal({ open, onOpenChange, onSelectResult }: QuickSearchModalProps) {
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
        log.error("search", "Search failed", err);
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
    <div
      className="fixed inset-0 z-50 flex select-none items-start justify-center bg-[rgba(15,15,15,0.4)] px-4 pt-[12vh] backdrop-blur-[2px]"
      onClick={() => onOpenChange(false)}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="relative w-full max-w-[38rem] overflow-hidden rounded-[var(--radius-xl)] border border-[var(--border)] bg-[var(--elevated)] shadow-[var(--shadow-lg)]"
      >
        <Command
          shouldFilter={false}
          className="flex flex-col text-[var(--foreground)]"
          onKeyDown={(e) => {
            if (e.key === "Escape") onOpenChange(false);
          }}
        >
          <div className="flex items-center gap-2.5 border-b border-[var(--border)] px-4 py-3">
            <Search className="h-4 w-4 shrink-0 text-[var(--muted)]" />
            <Command.Input
              autoFocus
              value={query}
              onValueChange={setQuery}
              placeholder="Search pages, records and content…"
              className="w-full border-none bg-transparent text-[13.5px] outline-none placeholder:text-[var(--muted-faint)]"
            />
            {isLoading ? (
              <Loader2 className="h-4 w-4 shrink-0 animate-spin text-[var(--accent)]" />
            ) : (
              <kbd className="shrink-0 rounded border border-[var(--border)] px-1.5 py-px font-mono text-[10px] text-[var(--muted)]">
                ESC
              </kbd>
            )}
          </div>

          <Command.List className="max-h-[min(24rem,50vh)] overflow-y-auto p-1.5">
            {query.trim() && !isLoading && results.length === 0 && (
              <div className="px-3 py-10 text-center text-[12.5px] text-[var(--muted)]">
                No results for <span className="font-medium text-[var(--foreground)]">“{query}”</span>
                <div className="mt-1 text-[11.5px] text-[var(--muted-faint)]">
                  Try a different keyword or check another page.
                </div>
              </div>
            )}

            {!query.trim() && (
              <div className="px-3 py-8 text-center text-[12px] leading-relaxed text-[var(--muted-faint)]">
                Search across pages, database records and block content.
              </div>
            )}

            {results.length > 0 && (
              <div className="px-2 pb-1 pt-1.5 text-[10.5px] font-semibold uppercase tracking-[0.06em] text-[var(--muted)]">
                {results.length} result{results.length === 1 ? "" : "s"}
              </div>
            )}

            {results.map((hit) => (
              <Command.Item
                key={hit.id}
                value={hit.id}
                onSelect={() => {
                  onSelectResult(hit);
                  onOpenChange(false);
                }}
                className="flex cursor-pointer items-start gap-2.5 rounded-[var(--radius-sm)] px-2.5 py-2 transition-colors data-[selected=true]:bg-[var(--sidebar-hover)]"
              >
                <ResultIcon kind={hit.kind} />
                <div className="min-w-0 flex-1">
                  <div className="flex items-baseline gap-2">
                    <span className="truncate text-[12.5px] font-medium text-[var(--foreground)]">
                      {hit.title || "Untitled"}
                    </span>
                    {hit.kind !== "page" && (
                      <span className="shrink-0 text-[10px] uppercase tracking-[0.05em] text-[var(--muted-faint)]">
                        {KIND_LABELS[hit.kind] ?? hit.kind}
                      </span>
                    )}
                  </div>
                  {hit.snippet && (
                    <div
                      className="mt-0.5 line-clamp-2 text-[11px] leading-relaxed text-[var(--muted)] [&>mark]:rounded-[2px] [&>mark]:bg-[var(--accent-soft)] [&>mark]:px-0.5 [&>mark]:text-[var(--foreground)]"
                      dangerouslySetInnerHTML={{ __html: hit.snippet }}
                    />
                  )}
                </div>
              </Command.Item>
            ))}
          </Command.List>

          <div className="flex items-center justify-between border-t border-[var(--border)] px-3 py-1.5 text-[10.5px] text-[var(--muted-faint)]">
            <span>↑↓ navigate · ↵ open</span>
            <span>esc close</span>
          </div>
        </Command>
      </div>
    </div>
  );
}
