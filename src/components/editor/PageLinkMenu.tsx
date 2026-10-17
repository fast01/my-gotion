import React, { useEffect, useRef } from "react";
import { FileText } from "lucide-react";
import type { PageLinkItem, PageLinkSuggestionState } from "./pageLinkSuggestion";

interface PageLinkMenuProps {
  state: PageLinkSuggestionState;
  onSelect: (item: PageLinkItem) => void;
  onClose: () => void;
}

export function PageLinkMenu({ state, onSelect, onClose }: PageLinkMenuProps) {
  const menuRef = useRef<HTMLDivElement>(null);
  const { clientRect, items, selectedIndex, query } = state;

  useEffect(() => {
    const handleOutsideClick = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) onClose();
    };
    window.addEventListener("mousedown", handleOutsideClick);
    return () => window.removeEventListener("mousedown", handleOutsideClick);
  }, [onClose]);

  const rect = clientRect ? clientRect() : null;
  if (!rect) return null;

  const top = rect.bottom + 6;
  const left = rect.left;

  return (
    <div
      ref={menuRef}
      style={{
        position: "fixed",
        top: `${Math.max(8, Math.min(top, window.innerHeight - 300))}px`,
        left: `${Math.max(8, Math.min(left, window.innerWidth - 300))}px`,
      }}
      className="z-50 max-h-[18rem] w-[17.5rem] select-none overflow-y-auto rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--elevated)] p-1.5 shadow-[var(--shadow-lg)]"
    >
      <div className="px-2 pb-1 pt-1.5 text-[10.5px] font-semibold uppercase tracking-[0.06em] text-[var(--muted)]">
        {query.trim() ? "Link to page" : "Recent pages"}
      </div>
      {items.length === 0 ? (
        <div className="px-2 py-2 text-[12px] text-[var(--muted)]">No pages found</div>
      ) : (
        <div className="space-y-px">
          {items.map((item, idx) => (
            <button
              key={item.id}
              type="button"
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => onSelect(item)}
              className={`flex w-full items-center gap-2.5 rounded-[var(--radius-sm)] px-1.5 py-1.5 text-left transition-colors ${
                idx === selectedIndex
                  ? "bg-[var(--sidebar-hover)] text-[var(--foreground)]"
                  : "text-[var(--foreground-soft)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
              }`}
            >
              <span className="flex h-6 w-6 shrink-0 items-center justify-center text-[14px] leading-none">
                {item.icon || <FileText className="h-3.5 w-3.5 text-[var(--muted)]" />}
              </span>
              <span className="min-w-0 flex-1 truncate text-[12.5px] font-medium">{item.title || "Untitled"}</span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
