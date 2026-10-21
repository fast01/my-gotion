import { useEffect, useState } from "react";
import { FileText, Table2 } from "lucide-react";
import type { RecentPage } from "../../lib/api";

/** formatRelativeTime turns an access timestamp into a short relative label. */
export function formatRelativeTime(timestamp: number, now: number): string {
  const elapsed = Math.max(0, now - timestamp);
  const minute = 60_000;
  if (elapsed < minute) return "Just now";

  const minutes = Math.floor(elapsed / minute);
  if (minutes < 60) return `${minutes} min ago`;

  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} hr${hours === 1 ? "" : "s"} ago`;

  const days = Math.floor(hours / 24);
  if (days < 7) return `${days} day${days === 1 ? "" : "s"} ago`;

  const weeks = Math.floor(days / 7);
  if (weeks < 5) return `${weeks} wk${weeks === 1 ? "" : "s"} ago`;

  return new Date(timestamp).toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

interface RecentPagesProps {
  items: RecentPage[];
  max?: number;
  onOpen: (page: RecentPage) => void;
}

export function RecentPages({ items, max = 8, onOpen }: RecentPagesProps) {
  const [now, setNow] = useState(() => Date.now());

  // Relative labels stay honest while the sidebar keeps the page open.
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 30_000);
    return () => window.clearInterval(timer);
  }, []);

  const visible = items.slice(0, max);

  return (
    <>
      {visible.map((page) => (
        <button
          key={page.id}
          type="button"
          onClick={() => onOpen(page)}
          title={new Date(page.accessedAt).toLocaleString()}
          className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] py-[5px] pl-2 pr-1.5 text-left text-[12.5px] text-[var(--foreground-soft)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
        >
          {page.icon ? (
            <span className="w-3.5 shrink-0 text-center text-[12px] leading-none">{page.icon}</span>
          ) : page.databaseId ? (
            <Table2 className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
          ) : (
            <FileText className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
          )}
          <span className="min-w-0 flex-1 truncate">{page.title || "Untitled"}</span>
          <span className="shrink-0 text-[10px] tabular-nums text-[var(--muted-faint)]">
            {formatRelativeTime(page.accessedAt, now)}
          </span>
        </button>
      ))}
    </>
  );
}
