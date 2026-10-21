import React, { useEffect, useRef, useState } from "react";
import { NodeViewWrapper, ReactNodeViewRenderer, type NodeViewProps } from "@tiptap/react";
import { type Editor, type Range } from "@tiptap/core";
import { PluginKey } from "@tiptap/pm/state";
import Mention, { type MentionNodeAttrs, type MentionOptions } from "@tiptap/extension-mention";
import Suggestion, { type SuggestionKeyDownProps, type SuggestionOptions, type SuggestionProps } from "@tiptap/suggestion";
import { CalendarDays, FileText, Search } from "lucide-react";
import { WorkspaceService, type PageNode } from "../../lib/api";
import { log } from "../../lib/logger";

export type MentionKind = "page" | "date" | "pick";

export interface MentionItem {
  kind: MentionKind;
  /** Page id for page mentions. */
  id?: string;
  label: string;
  /** ISO `yyyy-mm-dd` for date mentions. */
  date?: string;
  icon?: string;
}

export interface MentionSuggestionState {
  query: string;
  range: Range;
  clientRect: (() => DOMRect | null) | null;
  items: MentionItem[];
  selectedIndex: number;
  /** The inline date input is open inside the menu. */
  pickOpen: boolean;
}

export interface MentionHandlers {
  onStateChange: (
    stateOrFn:
      | MentionSuggestionState
      | null
      | ((prev: MentionSuggestionState | null) => MentionSuggestionState | null),
  ) => void;
  /** The inline date picker was requested (keyboard or menu row). */
  onRequestDate: () => void;
  /** A page/date row was chosen from the keyboard menu. */
  onSelect: (item: MentionItem, range: Range) => void;
}

const RESULT_LIMIT = 10;

function flatten(nodes: (PageNode | null)[], out: PageNode[] = []): PageNode[] {
  for (const node of nodes) {
    if (!node) continue;
    out.push(node);
    flatten(node.children ?? [], out);
  }
  return out;
}

function isoDay(offset: number): string {
  const date = new Date();
  date.setDate(date.getDate() + offset);
  return date.toISOString().slice(0, 10);
}

export function formatMentionDate(iso: string): string {
  const date = new Date(`${iso}T00:00:00`);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

async function fetchMentionItems(rawQuery: string): Promise<MentionItem[]> {
  const query = rawQuery.trim().toLowerCase();
  let pages: MentionItem[] = [];
  try {
    if (!query) {
      const tree = await WorkspaceService.getPageTree();
      pages = flatten(tree)
        .sort((a, b) => b.updatedAt - a.updatedAt)
        .slice(0, 8)
        .map((page) => ({ kind: "page", id: page.id, label: page.title || "Untitled", icon: page.icon }));
    } else {
      const results = await WorkspaceService.searchPages(rawQuery.trim());
      pages = results
        .filter((result) => result.kind !== "database")
        .slice(0, RESULT_LIMIT)
        .map((result) => ({ kind: "page", id: result.id, label: result.title || "Untitled" }));
    }
  } catch (err) {
    log.error("editor", "Failed to load pages for mention", err);
  }

  const dates: MentionItem[] = [
    { kind: "date", label: "Today", date: isoDay(0) },
    { kind: "date", label: "Tomorrow", date: isoDay(1) },
  ];
  const matchingDates = query
    ? dates.filter((date) => date.label.toLowerCase().includes(query))
    : dates;
  const showPick = !query || "pick a date".includes(query) || "date".includes(query);

  return [...pages, ...matchingDates, ...(showPick ? [{ kind: "pick" as const, label: "Pick a date" }] : [])];
}

export function insertMention(editor: Editor, range: Range, item: MentionItem) {
  let attrs: Record<string, unknown> | null = null;
  if (item.kind === "page") {
    attrs = { type: "page", id: item.id ?? null, date: null, label: item.label };
  } else if (item.kind === "date" && item.date) {
    attrs = { type: "date", id: null, date: item.date, label: item.label };
  }
  if (!attrs) return;
  editor
    .chain()
    .focus()
    .insertContentAt(range, [
      { type: "mention", attrs },
      { type: "text", text: " " },
    ])
    .run();
}

function createMentionSuggestion(handlers: MentionHandlers): Omit<SuggestionOptions<MentionItem, any>, "editor"> {
  let selectedIndex = 0;
  let currentItems: MentionItem[] = [];

  const push = (props: SuggestionProps<MentionItem, any>) => {
    currentItems = props.items;
    selectedIndex = Math.min(selectedIndex, Math.max(0, currentItems.length - 1));
    handlers.onStateChange({
      query: props.query,
      range: props.range,
      clientRect: props.clientRect ?? null,
      items: props.items,
      selectedIndex,
      pickOpen: false,
    });
  };

  return {
    char: "@",
    pluginKey: new PluginKey("mentionSuggestion"),
    allowSpaces: false,
    allowedPrefixes: null,
    items: async ({ query }) => fetchMentionItems(query),
    command: ({ editor, range, props }) => insertMention(editor, range, props),
    render: () => ({
      onStart: push,
      onUpdate: push,
      onKeyDown: ({ event, range }: SuggestionKeyDownProps) => {
        if (event.key === "ArrowUp" || event.key === "ArrowDown") {
          if (currentItems.length === 0) return true;
          const delta = event.key === "ArrowUp" ? currentItems.length - 1 : 1;
          selectedIndex = (selectedIndex + delta) % currentItems.length;
          handlers.onStateChange((prev) => (prev ? { ...prev, selectedIndex } : null));
          return true;
        }
        if (event.key === "Enter") {
          const item = currentItems[selectedIndex];
          if (!item) return false;
          if (item.kind === "pick") {
            handlers.onRequestDate();
            return true;
          }
          handlers.onSelect(item, range);
          return true;
        }
        if (event.key === "Escape") {
          handlers.onStateChange(null);
          return true;
        }
        return false;
      },
      onExit: () => handlers.onStateChange(null),
    }),
  };
}

interface AppMentionOptions extends MentionOptions<MentionItem, MentionNodeAttrs> {
  onNavigate?: (id: string) => void;
}

const AppMention = Mention.extend<AppMentionOptions>({
  addOptions() {
    return {
      ...(this.parent?.() as MentionOptions<MentionItem, MentionNodeAttrs>),
      onNavigate: undefined,
    };
  },
  addAttributes() {
    return {
      ...this.parent?.(),
      type: {
        default: "page",
        parseHTML: (element: HTMLElement) => element.getAttribute("data-mention-type") ?? "page",
        renderHTML: (attributes: Record<string, unknown>) => ({ "data-mention-type": attributes.type }),
      },
      date: {
        default: null,
        parseHTML: (element: HTMLElement) => element.getAttribute("data-date"),
        renderHTML: (attributes: Record<string, unknown>) =>
          attributes.date ? { "data-date": attributes.date } : {},
      },
    };
  },
  addNodeView() {
    return ReactNodeViewRenderer(MentionNodeView);
  },
});

export function createMentionExtension(
  handlers: MentionHandlers & { onNavigate?: (id: string) => void },
) {
  return AppMention.configure({
    onNavigate: handlers.onNavigate,
    HTMLAttributes: { class: "mention" },
    suggestion: createMentionSuggestion(handlers),
  });
}

export function MentionNodeView({ node, extension, selected }: NodeViewProps) {
  const kind = (node.attrs.type as string) === "date" ? "date" : "page";
  const fallback = kind === "date" ? formatMentionDate(String(node.attrs.date ?? "")) : "Untitled";
  const label = (node.attrs.label as string) || fallback;
  const onNavigate = (extension.options as AppMentionOptions).onNavigate;

  return (
    <NodeViewWrapper
      as="span"
      data-type="mention"
      data-mention-type={kind}
      className={`mention mention-${kind}${selected ? " is-selected" : ""}`}
      contentEditable={false}
      onClick={(event: React.MouseEvent) => {
        if (kind !== "page") return;
        event.preventDefault();
        onNavigate?.(String(node.attrs.id ?? ""));
      }}
    >
      {kind === "date" ? <CalendarDays className="mention-icon" /> : <FileText className="mention-icon" />}
      <span className="mention-label">@{label}</span>
    </NodeViewWrapper>
  );
}

interface MentionMenuProps {
  state: MentionSuggestionState;
  onSelect: (item: MentionItem) => void;
  onPickDate: (isoDate: string) => void;
  onClose: () => void;
}

export function MentionMenu({ state, onSelect, onPickDate, onClose }: MentionMenuProps) {
  const menuRef = useRef<HTMLDivElement>(null);
  const dateInputRef = useRef<HTMLInputElement>(null);
  const [pickedDate, setPickedDate] = useState("");
  const { clientRect, items, selectedIndex, query, pickOpen } = state;

  useEffect(() => {
    const handleOutsideClick = (event: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(event.target as Node)) onClose();
    };
    window.addEventListener("mousedown", handleOutsideClick);
    return () => window.removeEventListener("mousedown", handleOutsideClick);
  }, [onClose]);

  useEffect(() => {
    if (pickOpen) dateInputRef.current?.focus();
  }, [pickOpen]);

  const rect = clientRect ? clientRect() : null;
  if (!rect) return null;

  const pages = items.filter((item) => item.kind === "page");
  const dates = items.filter((item) => item.kind !== "page");
  const indexOf = (item: MentionItem) => items.indexOf(item);

  const row = (item: MentionItem) => {
    const index = indexOf(item);
    const isSelected = index === selectedIndex;
    return (
      <button
        key={`${item.kind}-${item.id ?? item.date ?? item.label}`}
        type="button"
        onMouseDown={(event) => event.preventDefault()}
        onClick={() => onSelect(item)}
        className={`flex w-full items-center gap-2.5 rounded-[var(--radius-sm)] px-1.5 py-1.5 text-left transition-colors ${
          isSelected
            ? "bg-[var(--sidebar-hover)] text-[var(--foreground)]"
            : "text-[var(--foreground-soft)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
        }`}
      >
        <span className="flex h-6 w-6 shrink-0 items-center justify-center text-[13px] leading-none">
          {item.kind === "page" ? (
            item.icon || <FileText className="h-3.5 w-3.5 text-[var(--muted)]" />
          ) : item.kind === "date" ? (
            <CalendarDays className="h-3.5 w-3.5 text-[var(--muted)]" />
          ) : (
            <Search className="h-3.5 w-3.5 text-[var(--muted)]" />
          )}
        </span>
        <span className="min-w-0 flex-1 truncate text-[12.5px] font-medium">{item.label}</span>
        {item.kind === "date" && <span className="text-[11px] text-[var(--muted-faint)]">{item.date}</span>}
      </button>
    );
  };

  return (
    <div
      ref={menuRef}
      style={{
        position: "fixed",
        top: `${Math.max(8, Math.min(rect.bottom + 6, window.innerHeight - 360))}px`,
        left: `${Math.max(8, Math.min(rect.left, window.innerWidth - 300))}px`,
      }}
      className="z-50 max-h-[22rem] w-[17.5rem] select-none overflow-y-auto rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--elevated)] p-1.5 shadow-[var(--shadow-lg)]"
    >
      {pages.length > 0 && (
        <>
          <div className="px-2 pb-1 pt-1.5 text-[10.5px] font-semibold uppercase tracking-[0.06em] text-[var(--muted)]">
            {query.trim() ? "Pages" : "Recent pages"}
          </div>
          <div className="space-y-px">{pages.map(row)}</div>
        </>
      )}
      {dates.length > 0 && (
        <>
          <div className="px-2 pb-1 pt-1.5 text-[10.5px] font-semibold uppercase tracking-[0.06em] text-[var(--muted)]">
            Dates
          </div>
          <div className="space-y-px">{dates.map(row)}</div>
        </>
      )}
      {pickOpen && (
        <div className="mt-1 border-t border-[var(--border)] px-2 pb-1 pt-2">
          <input
            ref={dateInputRef}
            type="date"
            value={pickedDate}
            onChange={(event) => {
              setPickedDate(event.target.value);
              if (event.target.value) onPickDate(event.target.value);
            }}
            className="w-full rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1 text-[12px] text-[var(--foreground)] outline-none focus:border-[var(--accent)]"
          />
        </div>
      )}
      {items.length === 0 && (
        <div className="px-2 py-2 text-[12px] text-[var(--muted)]">No pages found</div>
      )}
    </div>
  );
}
