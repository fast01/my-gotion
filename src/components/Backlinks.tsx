import React from "react";
import { useQuery } from "@tanstack/react-query";
import { CornerDownRight, FileText } from "lucide-react";
import { WorkspaceService, type SearchResult } from "../lib/api";

interface BacklinksProps {
  pageId: string;
  onNavigate: (id: string) => void;
}

/** Backlinks lists the pages that link here through a page-link chip. */
export function Backlinks({ pageId, onNavigate }: BacklinksProps) {
  const { data: links = [], isLoading } = useQuery<SearchResult[]>({
    queryKey: ["backlinks", pageId],
    queryFn: () => WorkspaceService.getBacklinks(pageId),
    enabled: Boolean(pageId),
  });

  if (isLoading || links.length === 0) return null;

  return (
    <section className="mt-10 border-t border-[var(--border)] pt-5">
      <div className="mb-2 flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-[0.06em] text-[var(--muted)]">
        <CornerDownRight className="h-3 w-3" />
        <span>Linked from</span>
        <span className="text-[10px] font-normal tabular-nums text-[var(--muted-faint)]">
          {links.length}
        </span>
      </div>
      <ul className="space-y-0.5">
        {links.map((link) => (
          <li key={link.id}>
            <button
              type="button"
              onClick={() => onNavigate(link.id)}
              className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-1.5 py-1 text-left text-[12.5px] text-[var(--foreground-soft)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            >
              <FileText className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
              <span className="truncate">{link.title || "Untitled"}</span>
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
