import { Extension, Node, mergeAttributes, type Editor, type Range } from "@tiptap/core";
import {
  NodeSelection,
  Plugin,
  PluginKey,
  TextSelection,
  type EditorState,
  type Transaction,
} from "@tiptap/pm/state";
import Heading from "@tiptap/extension-heading";
import { ReactNodeViewRenderer } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import TaskList from "@tiptap/extension-task-list";
import TaskItem from "@tiptap/extension-task-item";
import Placeholder from "@tiptap/extension-placeholder";
import Highlight from "@tiptap/extension-highlight";
import Link from "@tiptap/extension-link";
import Image from "@tiptap/extension-image";
import CodeBlockLowlight from "@tiptap/extension-code-block-lowlight";
import { UnknownBlockNode } from "./UnknownBlockNode";
import { BookmarkNode, EmbedNode } from "./BookmarkNode";
import { AudioNode, PdfNode, VideoNode } from "./MediaNode";
import { ColumnListNode, ColumnNode } from "./ColumnsNode";
import { TocNode } from "./TocNode";
import {
  createMentionExtension,
  type MentionHandlers,
  type MentionItem,
  type MentionSuggestionState,
} from "./MentionNode";
import { common, createLowlight } from "lowlight";
import { CodeBlockNode } from "./CodeBlockNode";
import { Table, TableRow, TableHeader, TableCell } from "@tiptap/extension-table";
import { CalloutNode } from "./CalloutNode";
import { ToggleNode } from "./ToggleNode";
import { PageLinkNode } from "./PageLinkNode";
import { BlockMathNode, InlineMathNode } from "./MathNode";
import { MermaidNode } from "./MermaidNode";
import { SyncedBlockNode } from "./SyncedBlockNode";
import type { Node as PMNode } from "@tiptap/pm/model";

export const lowlight = createLowlight(common);

export const Callout = Node.create({
  name: "callout",
  group: "block",
  content: "block+",
  defining: true,

  addAttributes() {
    return {
      icon: {
        default: "💡",
      },
      color: {
        default: "default",
      },
    };
  },

  parseHTML() {
    return [
      {
        tag: 'div[data-type="callout"]',
      },
    ];
  },

  renderHTML({ HTMLAttributes }) {
    return ["div", mergeAttributes(HTMLAttributes, { "data-type": "callout" }), 0];
  },

  addNodeView() {
    return ReactNodeViewRenderer(CalloutNode);
  },
});

export const CustomCodeBlock = CodeBlockLowlight.configure({
  lowlight,
}).extend({
  addNodeView() {
    return ReactNodeViewRenderer(CodeBlockNode);
  },
});

export const ToggleSummary = Node.create({
  name: "toggleSummary",
  content: "inline*",
  defining: true,
  selectable: false,

  parseHTML() {
    return [{ tag: 'div[data-type="toggle-summary"]' }];
  },

  renderHTML({ HTMLAttributes }) {
    return ["div", mergeAttributes(HTMLAttributes, { "data-type": "toggle-summary", class: "toggle-summary" }), 0];
  },
});

export const ToggleContent = Node.create({
  name: "toggleContent",
  content: "block+",
  defining: true,
  selectable: false,

  parseHTML() {
    return [{ tag: 'div[data-type="toggle-content"]' }];
  },

  renderHTML({ HTMLAttributes }) {
    return ["div", mergeAttributes(HTMLAttributes, { "data-type": "toggle-content", class: "toggle-content" }), 0];
  },
});

export const Toggle = Node.create({
  name: "toggle",
  group: "block",
  content: "toggleSummary toggleContent",
  defining: true,

  addAttributes() {
    return {
      open: {
        default: true,
        parseHTML: (el) => el.getAttribute("data-open") !== "false",
        renderHTML: (attrs) => ({ "data-open": attrs.open === false ? "false" : "true" }),
      },
    };
  },

  parseHTML() {
    return [{ tag: 'div[data-type="toggle"]' }];
  },

  renderHTML({ HTMLAttributes }) {
    return ["div", mergeAttributes(HTMLAttributes, { "data-type": "toggle", class: "toggle-block" }), 0];
  },

  addNodeView() {
    return ReactNodeViewRenderer(ToggleNode);
  },

  addKeyboardShortcuts() {
    return {
      // Enter in the summary opens the toggle and drops the caret into its body.
      Enter: ({ editor }) => {
        const { selection } = editor.state;
        const { $from } = selection;
        if (!selection.empty || $from.parent.type.name !== "toggleSummary") return false;
        return editor.commands.command(({ tr, dispatch }) => {
          const togglePos = $from.before($from.depth - 1);
          const toggle = tr.doc.nodeAt(togglePos);
          if (!toggle) return false;
          if (dispatch) {
            tr.setNodeMarkup(togglePos, undefined, { ...toggle.attrs, open: true });
            const bodyStart = togglePos + 1 + toggle.child(0).nodeSize + 1;
            tr.setSelection(TextSelection.near(tr.doc.resolve(bodyStart)));
          }
          return true;
        });
      },
      // Backspace in an empty, untouched toggle turns it back into a paragraph.
      Backspace: ({ editor }) => {
        const { selection } = editor.state;
        const { $from } = selection;
        if (!selection.empty || $from.parent.type.name !== "toggleSummary" || $from.parentOffset !== 0) {
          return false;
        }
        const togglePos = $from.before($from.depth - 1);
        const toggle = editor.state.doc.nodeAt(togglePos);
        if (!toggle || toggle.textContent !== "") return false;
        return editor
          .chain()
          .command(({ tr, state }) => {
            const paragraph = state.schema.nodes.paragraph?.create();
            if (!paragraph) return false;
            tr.replaceWith(togglePos, togglePos + toggle.nodeSize, paragraph);
            tr.setSelection(TextSelection.near(tr.doc.resolve(togglePos + 1)));
            return true;
          })
          .run();
      },
    };
  },
});

export interface PageLinkOptions {
  onNavigate?: (id: string) => void;
}

export const PageLink = Node.create<PageLinkOptions>({
  name: "pageLink",
  group: "inline",
  inline: true,
  atom: true,
  selectable: true,

  addOptions() {
    return { onNavigate: undefined };
  },

  addAttributes() {
    return {
      id: { default: "" },
      title: { default: "" },
    };
  },

  parseHTML() {
    return [{ tag: 'span[data-type="page-link"]' }];
  },

  renderHTML({ node, HTMLAttributes }) {
    return [
      "span",
      mergeAttributes(HTMLAttributes, {
        "data-type": "page-link",
        "data-id": node.attrs.id,
        "data-title": node.attrs.title,
        class: "page-link",
      }),
      node.attrs.title || "Untitled",
    ];
  },

  renderText({ node }) {
    return `[[${node.attrs.title || "Untitled"}]]`;
  },

  addNodeView() {
    return ReactNodeViewRenderer(PageLinkNode);
  },
});

/** Alt+Shift+ArrowUp/Down moves the top-level block(s) under the selection. */
/* ---------------------------------------------------------------------------
 * Schema guard placeholder
 * ------------------------------------------------------------------------ */

export const UnknownBlock = Node.create({
  name: "unknownBlock",
  group: "block",
  atom: true,
  selectable: true,

  addAttributes() {
    return {
      // The untouched node JSON, restored verbatim before the page is saved.
      raw: { default: null, rendered: false },
    };
  },

  parseHTML() {
    return [{ tag: 'div[data-type="unknown-block"]' }];
  },

  renderHTML({ node }) {
    const raw = node.attrs.raw as { type?: string } | null;
    const typeName = typeof raw?.type === "string" ? raw.type : "unknown";
    return [
      "div",
      { "data-type": "unknown-block", "data-unknown-type": typeName, class: "unknown-block" },
      `Unsupported block: ${typeName}`,
    ];
  },

  addNodeView() {
    return ReactNodeViewRenderer(UnknownBlockNode);
  },
});

/* ---------------------------------------------------------------------------
 * Table of contents
 * ------------------------------------------------------------------------ */

export const TableOfContents = Node.create({
  name: "tableOfContents",
  group: "block",
  atom: true,
  selectable: true,

  parseHTML() {
    return [{ tag: 'nav[data-type="table-of-contents"]' }];
  },

  renderHTML() {
    return ["nav", { "data-type": "table-of-contents", class: "toc-block" }, "Table of contents"];
  },

  addNodeView() {
    return ReactNodeViewRenderer(TocNode);
  },
});

const headingSlug = (text: string) =>
  text
    .toLowerCase()
    .trim()
    .replace(/[^\p{L}\p{N}]+/gu, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 48);

function assignHeadingIds(state: EditorState): Transaction | null {
  let tr: Transaction | null = null;
  const used = new Set<string>();
  state.doc.descendants((node, pos) => {
    if (node.type.name !== "heading") return;
    const existing = typeof node.attrs.id === "string" ? node.attrs.id : "";
    let id = existing && !used.has(existing) ? existing : "";
    if (!id) {
      const base = headingSlug(node.textContent) || "section";
      id = base;
      let suffix = 2;
      while (used.has(id)) id = `${base}-${suffix++}`;
      if (!tr) tr = state.tr;
      tr.setNodeMarkup(pos, undefined, { ...node.attrs, id });
    }
    used.add(id);
  });
  return tr;
}

/** Assigns ids to headings that predate the anchor attribute. */
export function ensureHeadingIds(editor: Editor) {
  const tr = assignHeadingIds(editor.state);
  if (tr) editor.view.dispatch(tr);
}

const HeadingIds = Extension.create({
  name: "headingIds",

  addProseMirrorPlugins() {
    return [
      new Plugin({
        key: new PluginKey("headingIds"),
        appendTransaction: (transactions, _oldState, newState) =>
          transactions.some((transaction) => transaction.docChanged) ? assignHeadingIds(newState) : null,
      }),
    ];
  },
});

export const HeadingWithIds = Heading.extend({
  addAttributes() {
    return {
      ...this.parent?.(),
      id: {
        default: null,
        parseHTML: (element: HTMLElement) => element.getAttribute("id"),
        renderHTML: (attributes: Record<string, unknown>) =>
          attributes.id ? { id: attributes.id } : {},
      },
    };
  },
}).configure({ levels: [1, 2, 3] });

/* ---------------------------------------------------------------------------
 * Bookmarks and embeds
 * ------------------------------------------------------------------------ */

const linkCardAttributes = () => ({
  url: { default: "", rendered: false },
  title: { default: "", rendered: false },
  description: { default: "", rendered: false },
  icon: { default: "", rendered: false },
});

export const Bookmark = Node.create({
  name: "bookmark",
  group: "block",
  atom: true,
  selectable: true,

  addAttributes: linkCardAttributes,

  parseHTML() {
    return [{ tag: 'div[data-type="bookmark"]' }];
  },

  renderHTML() {
    return ["div", { "data-type": "bookmark", class: "bookmark-block" }];
  },

  addNodeView() {
    return ReactNodeViewRenderer(BookmarkNode);
  },
});

export const Embed = Node.create({
  name: "embed",
  group: "block",
  atom: true,
  selectable: true,

  addAttributes: linkCardAttributes,

  parseHTML() {
    return [{ tag: 'div[data-type="embed"]' }];
  },

  renderHTML() {
    return ["div", { "data-type": "embed", class: "embed-block" }];
  },

  addNodeView() {
    return ReactNodeViewRenderer(EmbedNode);
  },
});

/* ---------------------------------------------------------------------------
 * Media blocks
 * ------------------------------------------------------------------------ */

function createMediaNode(
  name: "pdf" | "video" | "audio",
  component: Parameters<typeof ReactNodeViewRenderer>[0],
) {
  return Node.create({
    name,
    group: "block",
    atom: true,
    selectable: true,

    addAttributes() {
      return {
        src: { default: "" },
        name: { default: "" },
      };
    },

    parseHTML() {
      return [{ tag: `div[data-type="${name}"]` }];
    },

    renderHTML() {
      return ["div", { "data-type": name, class: `${name}-block` }];
    },

    addNodeView() {
      return ReactNodeViewRenderer(component);
    },
  });
}

export const Pdf = createMediaNode("pdf", PdfNode);
export const Video = createMediaNode("video", VideoNode);
export const Audio = createMediaNode("audio", AudioNode);

/* ---------------------------------------------------------------------------
 * Columns
 * ------------------------------------------------------------------------ */

export const Column = Node.create({
  name: "column",
  content: "block+",
  defining: true,
  selectable: false,

  addAttributes() {
    return {
      width: { default: 50 },
    };
  },

  parseHTML() {
    return [{ tag: 'div[data-type="column"]' }];
  },

  renderHTML({ HTMLAttributes }) {
    return ["div", mergeAttributes(HTMLAttributes, { "data-type": "column", class: "column" }), 0];
  },

  addNodeView() {
    return ReactNodeViewRenderer(ColumnNode);
  },
});

export const ColumnList = Node.create({
  name: "columnList",
  group: "block",
  content: "column+",
  defining: true,

  parseHTML() {
    return [{ tag: 'div[data-type="column-list"]' }];
  },

  renderHTML({ HTMLAttributes }) {
    return ["div", mergeAttributes(HTMLAttributes, { "data-type": "column-list", class: "column-list" }), 0];
  },

  addNodeView() {
    return ReactNodeViewRenderer(ColumnListNode);
  },
});

export const BlockMove = Extension.create({
  name: "blockMove",

  addKeyboardShortcuts() {
    const move = (dir: -1 | 1) => () =>
      this.editor.commands.command(({ tr, state, dispatch }) => {
        const { doc, selection } = state;
        const first = selection.$from.index(0);
        const last = selection.$to.index(0);
        const neighbor = dir < 0 ? first - 1 : last + 1;
        if (neighbor < 0 || neighbor >= doc.childCount) return true;

        const startOf = (index: number) => {
          let pos = 0;
          for (let i = 0; i < index; i++) pos += doc.child(i).nodeSize;
          return pos;
        };
        const from = startOf(first);
        const to = startOf(last + 1);
        const neighborSize = doc.child(neighbor).nodeSize;
        const moving = doc.slice(from, to).content;

        if (!dispatch) return true;
        let shift: number;
        if (dir < 0) {
          tr.delete(from, to);
          tr.insert(from - neighborSize, moving);
          shift = -neighborSize;
        } else {
          tr.insert(to + neighborSize, moving);
          tr.delete(from, to);
          shift = neighborSize;
        }
        if (selection instanceof NodeSelection) {
          tr.setSelection(NodeSelection.create(tr.doc, selection.from + shift));
        } else if (selection instanceof TextSelection) {
          tr.setSelection(TextSelection.create(tr.doc, selection.anchor + shift, selection.head + shift));
        }
        tr.scrollIntoView();
        return true;
      });

    return {
      "Alt-Shift-ArrowUp": move(-1),
      "Alt-Shift-ArrowDown": move(1),
    };
  },
});

/* ---------------------------------------------------------------------------
 * Heavy blocks: diagrams, synced content and math
 * ------------------------------------------------------------------------ */

export const Mermaid = Node.create({
  name: "mermaid",
  group: "block",
  atom: true,
  selectable: true,

  addAttributes() {
    return {
      code: { default: "", rendered: false },
      caption: { default: "", rendered: false },
    };
  },

  parseHTML() {
    return [{ tag: 'div[data-type="mermaid"]' }];
  },

  renderHTML() {
    return ["div", { "data-type": "mermaid", class: "mermaid-block" }];
  },

  addNodeView() {
    return ReactNodeViewRenderer(MermaidNode);
  },
});

export const SyncedBlock = Node.create({
  name: "syncedBlock",
  group: "block",
  atom: true,
  selectable: true,

  addAttributes() {
    return {
      syncId: { default: "", rendered: false },
    };
  },

  parseHTML() {
    return [{ tag: 'div[data-type="synced-block"]' }];
  },

  renderHTML() {
    return ["div", { "data-type": "synced-block", class: "synced-block" }];
  },

  addNodeView() {
    return ReactNodeViewRenderer(SyncedBlockNode);
  },
});

/**
 * Content allowed inside a synced block. A synced block never nests another
 * one, so the canonical document's own node type stays out of this schema.
 */
export function getSyncedBlockContentExtensions() {
  return [
    StarterKit.configure({
      codeBlock: false,
      link: false,
      heading: false,
    }),
    TaskList,
    TaskItem.configure({ nested: true }),
    Placeholder.configure({ placeholder: "Empty synced block" }),
    Highlight.configure({ multicolor: true }),
    Link.configure({
      openOnClick: false,
      HTMLAttributes: {
        rel: "noopener noreferrer",
        target: "_blank",
      },
      validate: (url) => /^(https?|mailto):/i.test(url),
    }),
    CustomCodeBlock,
    Callout,
    Toggle,
    ToggleSummary,
    ToggleContent,
    HeadingWithIds,
    HeadingIds,
    PageLink.configure({ onNavigate: () => undefined }),
    TableOfContents,
    Bookmark,
    Embed,
    Pdf,
    Video,
    Audio,
    ColumnList,
    Column,
    UnknownBlock,
    Table,
    TableRow,
    TableHeader,
    TableCell,
    Image.configure({
      inline: false,
      allowBase64: true,
      HTMLAttributes: {
        class: "rounded-lg max-w-full my-4 border border-[var(--border)]",
      },
    }),
    InlineMathNode,
    BlockMathNode,
    Mermaid,
  ];
}

export interface EditorExtensionOptions {
  onNavigatePage?: (id: string) => void;
  onMentionStateChange?: MentionHandlers["onStateChange"];
  onMentionRequestDate?: MentionHandlers["onRequestDate"];
  onMentionSelect?: MentionHandlers["onSelect"];
  /** Opens the formula editor when an existing math node is clicked. */
  onMathClick?: (node: PMNode, pos: number) => void;
}

export function getEditorExtensions({
  onNavigatePage,
  onMentionStateChange,
  onMentionRequestDate,
  onMentionSelect,
  onMathClick,
}: EditorExtensionOptions = {}) {
  return [
    StarterKit.configure({
      codeBlock: false,
      // Link is registered below with the app's own validation.
      link: false,
      // Registered below with stable anchor ids.
      heading: false,
    }),
    TaskList,
    TaskItem.configure({
      nested: true,
    }),
    Placeholder.configure({
      placeholder: ({ node }) => {
        if (node.type.name === "heading") {
          return `Heading ${node.attrs.level}`;
        }
        if (node.type.name === "toggleSummary") {
          return "Toggle";
        }
        return "Type '/' for commands...";
      },
    }),
    Highlight.configure({
      multicolor: true,
    }),
    Link.configure({
      openOnClick: false,
      HTMLAttributes: {
        rel: "noopener noreferrer",
        target: "_blank",
      },
      validate: (url) => /^(https?|mailto):/i.test(url),
    }),
    CustomCodeBlock,
    Callout,
    Toggle,
    ToggleSummary,
    ToggleContent,
    HeadingWithIds,
    HeadingIds,
    PageLink.configure({ onNavigate: onNavigatePage }),
    TableOfContents,
    Bookmark,
    Embed,
    Pdf,
    Video,
    Audio,
    ColumnList,
    Column,
    UnknownBlock,
    createMentionExtension({
      onNavigate: onNavigatePage,
      onStateChange: onMentionStateChange ?? (() => {}),
      onRequestDate: onMentionRequestDate ?? (() => {}),
      onSelect: onMentionSelect ?? (() => {}),
    }),
    InlineMathNode.configure({
      katexOptions: { throwOnError: false },
      onClick: onMathClick,
    }),
    BlockMathNode.configure({
      katexOptions: { throwOnError: false },
      onClick: onMathClick,
    }),
    Mermaid,
    SyncedBlock,
    BlockMove,
    Table,
    TableRow,
    TableHeader,
    TableCell,
    Image.configure({
      inline: false,
      allowBase64: true,
      HTMLAttributes: {
        class: "rounded-lg max-w-full my-4 border border-[var(--border)]",
      },
    }),
  ];
}
