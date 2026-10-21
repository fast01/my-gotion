import React, { useEffect, useRef } from "react";
import { TextSelection } from "@tiptap/pm/state";
import type { Editor, Range } from "@tiptap/core";
import { WorkspaceService } from "../../lib/api";
import { log } from "../../lib/logger";
import { pickAndInsertMedia, type MediaKind } from "./MediaNode";
import { insertColumns } from "./ColumnsNode";
import { insertMath } from "./MathNode";
import {
  Type,
  Heading1,
  Heading2,
  Heading3,
  CheckSquare,
  List,
  ListOrdered,
  Code,
  Quote,
  AlertCircle,
  Minus,
  ImageIcon,
  Table as TableIcon,
  ChevronRight,
  FileText,
  Video,
  Music,
  Bookmark,
  Globe,
  ListTree,
  Columns3,
  Sigma,
  SquareFunction,
  Workflow,
  Repeat,
} from "lucide-react";

export interface CommandItem {
  title: string;
  description: string;
  icon: React.ComponentType<{ className?: string }>;
  /** Menu section: Basic, Media or Advanced. */
  group?: "Basic" | "Media" | "Advanced";
  command: (editor: Editor, range: Range) => void;
}

export interface InsertDialogRequest {
  kind: "bookmark" | "embed";
  editor: Editor;
  range: Range;
}

let insertDialogListener: ((request: InsertDialogRequest) => void) | null = null;

/** Lets the editor own the bookmark/embed dialog without a global store. */
export function setInsertDialogListener(listener: (request: InsertDialogRequest) => void) {
  insertDialogListener = listener;
  return () => {
    if (insertDialogListener === listener) insertDialogListener = null;
  };
}

const insertMediaAtCaret = (editor: Editor, range: Range, kind: MediaKind) => {
  editor.chain().focus().deleteRange(range).run();
  const { from, to } = editor.state.selection;
  pickAndInsertMedia(editor, { from, to }, kind);
};

const insertSyncedBlock = async (editor: Editor, range: Range) => {
  editor.chain().focus().deleteRange(range).run();
  try {
    const doc = await WorkspaceService.createSyncedBlock({
      type: "doc",
      content: [{ type: "paragraph" }],
    });
    if (!doc) return;
    const { $from } = editor.state.selection;
    const target =
      $from.parent.content.size === 0
        ? { from: $from.before(), to: $from.after() }
        : { from: $from.after(), to: $from.after() };
    editor
      .chain()
      .focus()
      .insertContentAt(target, { type: "syncedBlock", attrs: { syncId: doc.id } })
      .run();
  } catch (err) {
    log.error("editor", "Failed to create synced block", err);
  }
};

export const SLASH_COMMANDS: CommandItem[] = [
  {
    title: "Text",
    description: "Just start writing with plain text.",
    icon: Type,
    command: (editor, range) => {
      editor.chain().focus().deleteRange(range).setParagraph().run();
    },
  },
  {
    title: "Heading 1",
    description: "Big section heading.",
    icon: Heading1,
    command: (editor, range) => {
      editor.chain().focus().deleteRange(range).setNode("heading", { level: 1 }).run();
    },
  },
  {
    title: "Heading 2",
    description: "Medium section heading.",
    icon: Heading2,
    command: (editor, range) => {
      editor.chain().focus().deleteRange(range).setNode("heading", { level: 2 }).run();
    },
  },
  {
    title: "Heading 3",
    description: "Small section heading.",
    icon: Heading3,
    command: (editor, range) => {
      editor.chain().focus().deleteRange(range).setNode("heading", { level: 3 }).run();
    },
  },
  {
    title: "To-do list",
    description: "Track tasks with a to-do list.",
    icon: CheckSquare,
    command: (editor, range) => {
      editor.chain().focus().deleteRange(range).toggleTaskList().run();
    },
  },
  {
    title: "Bullet list",
    description: "Create a simple bulleted list.",
    icon: List,
    command: (editor, range) => {
      editor.chain().focus().deleteRange(range).toggleBulletList().run();
    },
  },
  {
    title: "Numbered list",
    description: "Create a list with numbering.",
    icon: ListOrdered,
    command: (editor, range) => {
      editor.chain().focus().deleteRange(range).toggleOrderedList().run();
    },
  },
  {
    title: "Code block",
    description: "Capture a code snippet with syntax highlighting.",
    icon: Code,
    command: (editor, range) => {
      editor.chain().focus().deleteRange(range).setCodeBlock().run();
    },
  },
  {
    title: "Quote",
    description: "Capture a quote.",
    icon: Quote,
    command: (editor, range) => {
      editor.chain().focus().deleteRange(range).toggleBlockquote().run();
    },
  },
  {
    title: "Callout",
    description: "Make writing stand out with an icon callout.",
    icon: AlertCircle,
    command: (editor, range) => {
      editor.chain().focus().deleteRange(range).insertContent({ type: "callout", content: [{ type: "paragraph" }] }).run();
    },
  },
  {
    title: "Toggle",
    description: "Hide and show content inside a collapsible block.",
    icon: ChevronRight,
    command: (editor, range) => {
      editor
        .chain()
        .focus()
        .deleteRange(range)
        .insertContent({
          type: "toggle",
          attrs: { open: true },
          content: [
            { type: "toggleSummary" },
            { type: "toggleContent", content: [{ type: "paragraph" }] },
          ],
        })
        .command(({ tr }) => {
          // insertContent leaves the caret in the body; start in the summary instead.
          const { $from } = tr.selection;
          for (let d = $from.depth; d > 0; d--) {
            if ($from.node(d).type.name === "toggle") {
              tr.setSelection(TextSelection.near(tr.doc.resolve($from.before(d) + 2)));
              break;
            }
          }
          return true;
        })
        .run();
    },
  },
  {
    title: "Table",
    description: "Add a 3x3 table with a header row.",
    icon: TableIcon,
    command: (editor, range) => {
      editor
        .chain()
        .focus()
        .deleteRange(range)
        .insertTable({ rows: 3, cols: 3, withHeaderRow: true })
        .run();
    },
  },
  {
    title: "Divider",
    description: "Visually divide blocks with a line.",
    icon: Minus,
    command: (editor, range) => {
      editor.chain().focus().deleteRange(range).setHorizontalRule().run();
    },
  },
  {
    title: "Image",
    description: "Upload an image from your computer.",
    icon: ImageIcon,
    command: (editor, range) => {
      const input = document.createElement("input");
      input.type = "file";
      input.accept = "image/*";
      input.onchange = () => {
        const file = input.files?.[0];
        if (!file) return;
        const reader = new FileReader();
        reader.onload = async () => {
          const base64 = reader.result as string;
          try {
            const url = await WorkspaceService.uploadAsset(file.name, base64);
            editor.chain().focus().deleteRange(range).setImage({ src: url }).run();
          } catch (err) {
            log.error("editor", "Failed to upload image", err);
          }
        };
        reader.readAsDataURL(file);
      };
      input.click();
    },
  },
  {
    title: "PDF",
    description: "Embed a PDF document from your computer.",
    icon: FileText,
    group: "Media",
    command: (editor, range) => insertMediaAtCaret(editor, range, "pdf"),
  },
  {
    title: "Video",
    description: "Upload and play a video file.",
    icon: Video,
    group: "Media",
    command: (editor, range) => insertMediaAtCaret(editor, range, "video"),
  },
  {
    title: "Audio",
    description: "Upload and play an audio file.",
    icon: Music,
    group: "Media",
    command: (editor, range) => insertMediaAtCaret(editor, range, "audio"),
  },
  {
    title: "Bookmark",
    description: "Save a link as a compact card.",
    icon: Bookmark,
    group: "Advanced",
    command: (editor, range) => {
      editor.chain().focus().deleteRange(range).run();
      insertDialogListener?.({
        kind: "bookmark",
        editor,
        range: { from: editor.state.selection.from, to: editor.state.selection.to },
      });
    },
  },
  {
    title: "Embed",
    description: "Embed a web page or link.",
    icon: Globe,
    group: "Advanced",
    command: (editor, range) => {
      editor.chain().focus().deleteRange(range).run();
      insertDialogListener?.({
        kind: "embed",
        editor,
        range: { from: editor.state.selection.from, to: editor.state.selection.to },
      });
    },
  },
  {
    title: "Table of contents",
    description: "List the headings in this page.",
    icon: ListTree,
    group: "Advanced",
    command: (editor, range) => {
      editor
        .chain()
        .focus()
        .deleteRange(range)
        .insertContent([{ type: "tableOfContents" }, { type: "paragraph" }])
        .run();
    },
  },
  {
    title: "Columns",
    description: "Lay out content in two side-by-side columns.",
    icon: Columns3,
    group: "Advanced",
    command: (editor, range) => insertColumns(editor, range, 2),
  },
  {
    title: "Formula (inline)",
    description: "Insert a LaTeX formula inside the text.",
    icon: Sigma,
    group: "Media",
    command: (editor, range) => insertMath({ editor, range, kind: "inline" }),
  },
  {
    title: "Formula block",
    description: "Insert a centered LaTeX formula block.",
    icon: SquareFunction,
    group: "Media",
    command: (editor, range) => insertMath({ editor, range, kind: "block" }),
  },
  {
    title: "Mermaid diagram",
    description: "Draw a flowchart or diagram from Mermaid source.",
    icon: Workflow,
    group: "Media",
    command: (editor, range) => {
      editor
        .chain()
        .focus()
        .deleteRange(range)
        .insertContent([{ type: "mermaid", attrs: { code: "" } }, { type: "paragraph" }])
        .run();
    },
  },
  {
    title: "Synced block",
    description: "Keep one piece of content in sync across pages.",
    icon: Repeat,
    group: "Media",
    command: (editor, range) => {
      void insertSyncedBlock(editor, range);
    },
  },
];
interface SlashCommandMenuProps {
  editor: Editor;
  range: Range;
  clientRect: (() => DOMRect | null) | null;
  query: string;
  onClose: () => void;
  onSelect: (item: CommandItem) => void;
  selectedIndex: number;
  filteredItems: CommandItem[];
}

export function SlashCommandMenu({
  clientRect,
  onClose,
  onSelect,
  selectedIndex,
  filteredItems,
}: SlashCommandMenuProps) {
  const menuRef = useRef<HTMLDivElement>(null);

  const rect = clientRect ? clientRect() : null;
  const top = rect ? rect.bottom + 6 : 0;
  const left = rect ? rect.left : 0;

  useEffect(() => {
    const handleOutsideClick = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        onClose();
      }
    };
    window.addEventListener("mousedown", handleOutsideClick);
    return () => {
      window.removeEventListener("mousedown", handleOutsideClick);
    };
  }, [onClose]);

  if (!rect || filteredItems.length === 0) return null;

  return (
    <div
      ref={menuRef}
      style={{
        position: "fixed",
        top: `${Math.max(8, Math.min(top, window.innerHeight - 336))}px`,
        left: `${Math.max(8, Math.min(left, window.innerWidth - 300))}px`,
      }}
      className="z-50 max-h-[22rem] w-[17.5rem] select-none overflow-y-auto rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--elevated)] p-1.5 shadow-[var(--shadow-lg)]"
    >
      {(["Basic", "Media", "Advanced"] as const).map((group) => {
        const items = filteredItems.filter((item) => (item.group ?? "Basic") === group);
        if (items.length === 0) return null;
        return (
          <div key={group}>
            <div className="px-2 pb-1 pt-1.5 text-[10.5px] font-semibold uppercase tracking-[0.06em] text-[var(--muted)]">
              {group}
            </div>
            <div className="space-y-px">
              {items.map((item) => {
                const Icon = item.icon;
                const isSelected = filteredItems.indexOf(item) === selectedIndex;
                return (
                  <button
                    key={item.title}
                    type="button"
                    onClick={() => onSelect(item)}
                    className={`flex w-full items-center gap-2.5 rounded-[var(--radius-sm)] px-1.5 py-1.5 text-left transition-colors ${
                      isSelected
                        ? "bg-[var(--sidebar-hover)] text-[var(--foreground)]"
                        : "text-[var(--foreground-soft)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
                    }`}
                  >
                    <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)]">
                      <Icon className="h-3.5 w-3.5 text-[var(--muted)]" />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block text-[12.5px] font-medium leading-tight">{item.title}</span>
                      <span className="mt-0.5 block truncate text-[11px] leading-tight text-[var(--muted)]">
                        {item.description}
                      </span>
                    </span>
                  </button>
                );
              })}
            </div>
          </div>
        );
      })}
    </div>
  );
}
