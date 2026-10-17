import { Extension, Node, mergeAttributes } from "@tiptap/core";
import { NodeSelection, TextSelection } from "@tiptap/pm/state";
import { ReactNodeViewRenderer } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import TaskList from "@tiptap/extension-task-list";
import TaskItem from "@tiptap/extension-task-item";
import Placeholder from "@tiptap/extension-placeholder";
import Highlight from "@tiptap/extension-highlight";
import Link from "@tiptap/extension-link";
import Image from "@tiptap/extension-image";
import CodeBlockLowlight from "@tiptap/extension-code-block-lowlight";
import { common, createLowlight } from "lowlight";
import { CodeBlockNode } from "./CodeBlockNode";
import { Table, TableRow, TableHeader, TableCell } from "@tiptap/extension-table";
import { CalloutNode } from "./CalloutNode";
import { ToggleNode } from "./ToggleNode";
import { PageLinkNode } from "./PageLinkNode";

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

export interface EditorExtensionOptions {
  onNavigatePage?: (id: string) => void;
}

export function getEditorExtensions({ onNavigatePage }: EditorExtensionOptions = {}) {
  return [
    StarterKit.configure({
      codeBlock: false,
      // Link is registered below with the app's own validation.
      link: false,
      heading: {
        levels: [1, 2, 3],
      },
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
    PageLink.configure({ onNavigate: onNavigatePage }),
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
