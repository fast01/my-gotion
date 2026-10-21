import { Extension, type Editor, type Range } from "@tiptap/core";
import { PluginKey } from "@tiptap/pm/state";
import Suggestion, { type SuggestionProps, type SuggestionKeyDownProps } from "@tiptap/suggestion";
import { WorkspaceService, type PageNode } from "../../lib/api";
import { log } from "../../lib/logger";

export interface PageLinkItem {
  id: string;
  title: string;
  icon?: string;
}

export interface PageLinkSuggestionState {
  query: string;
  range: Range;
  clientRect: (() => DOMRect | null) | null;
  items: PageLinkItem[];
  selectedIndex: number;
}

export interface PageLinkSuggestionHandlers {
  onStateChange: (
    stateOrFn:
      | PageLinkSuggestionState
      | null
      | ((prev: PageLinkSuggestionState | null) => PageLinkSuggestionState | null),
  ) => void;
}

const RECENT_LIMIT = 8;
const RESULT_LIMIT = 10;

function flatten(nodes: (PageNode | null)[], out: PageNode[] = []): PageNode[] {
  for (const n of nodes) {
    if (!n) continue;
    out.push(n);
    flatten(n.children ?? [], out);
  }
  return out;
}

async function fetchPageLinkItems(query: string): Promise<PageLinkItem[]> {
  const q = query.trim();
  if (!q) {
    const tree = await WorkspaceService.getPageTree();
    return flatten(tree)
      .sort((a, b) => b.updatedAt - a.updatedAt)
      .slice(0, RECENT_LIMIT)
      .map((n) => ({ id: n.id, title: n.title, icon: n.icon }));
  }
  const results = await WorkspaceService.searchPages(q);
  return results
    .filter((r) => r.kind !== "database")
    .slice(0, RESULT_LIMIT)
    .map((r) => ({ id: r.id, title: r.title }));
}

export function insertPageLink(editor: Editor, range: Range, item: PageLinkItem) {
  editor
    .chain()
    .focus()
    .insertContentAt(range, [
      { type: "pageLink", attrs: { id: item.id, title: item.title } },
      { type: "text", text: " " },
    ])
    .run();
}

export function createPageLinkSuggestionExtension(handlers: PageLinkSuggestionHandlers) {
  let selectedIndex = 0;
  let currentItems: PageLinkItem[] = [];

  const push = (props: SuggestionProps<PageLinkItem>) => {
    currentItems = props.items;
    selectedIndex = Math.min(selectedIndex, Math.max(0, currentItems.length - 1));
    handlers.onStateChange({
      query: props.query,
      range: props.range,
      clientRect: props.clientRect ?? null,
      items: props.items,
      selectedIndex,
    });
  };

  return Extension.create({
    name: "page-link-suggestion",
    addProseMirrorPlugins() {
      const editor: Editor = this.editor;
      return [
        Suggestion<PageLinkItem>({
          editor,
          pluginKey: new PluginKey("pageLinkSuggestion"),
          char: "[[",
          allowSpaces: true,
          allowedPrefixes: null,
          items: async ({ query }) => {
            try {
              return await fetchPageLinkItems(query);
            } catch (err) {
              log.error("editor", "Failed to load pages for link suggestion", err);
              return [];
            }
          },
          command: ({ editor, range, props }) => insertPageLink(editor, range, props),
          render: () => ({
            onStart: (props) => {
              selectedIndex = 0;
              push(props);
            },
            onUpdate: push,
            onKeyDown: (props: SuggestionKeyDownProps) => {
              const { key } = props.event;
              if (key === "ArrowUp" || key === "ArrowDown") {
                if (currentItems.length === 0) return true;
                const delta = key === "ArrowUp" ? currentItems.length - 1 : 1;
                selectedIndex = (selectedIndex + delta) % currentItems.length;
                handlers.onStateChange((prev) => (prev ? { ...prev, selectedIndex } : null));
                return true;
              }
              if (key === "Enter") {
                const item = currentItems[selectedIndex];
                if (!item) return false;
                insertPageLink(editor, props.range, item);
                handlers.onStateChange(null);
                return true;
              }
              if (key === "Escape") {
                handlers.onStateChange(null);
                return true;
              }
              return false;
            },
            onExit: () => handlers.onStateChange(null),
          }),
        }),
      ];
    },
  });
}
