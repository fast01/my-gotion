import React, { useEffect, useRef } from "react";
import { Command } from "cmdk";
import type { Editor, Range } from "@tiptap/core";
import { WorkspaceService } from "../../mygo";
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
} from "lucide-react";

export interface CommandItem {
  title: string;
  description: string;
  icon: React.ComponentType<{ className?: string }>;
  command: (editor: Editor, range: Range) => void;
}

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
            console.error("Failed to upload image:", err);
          }
        };
        reader.readAsDataURL(file);
      };
      input.click();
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
        top: `${Math.min(top, window.innerHeight - 320)}px`,
        left: `${Math.min(left, window.innerWidth - 300)}px`,
      }}
      className="z-50 w-72 max-h-80 overflow-y-auto rounded-lg border border-[var(--border)] bg-[var(--card)] p-1.5 shadow-xl select-none"
    >
      <div className="px-2 py-1 text-[11px] font-semibold text-[var(--muted)] tracking-wider uppercase">
        Basic blocks
      </div>
      <div className="space-y-0.5">
        {filteredItems.map((item, idx) => {
          const Icon = item.icon;
          const isSelected = idx === selectedIndex;
          return (
            <button
              key={item.title}
              type="button"
              className={`flex w-full items-center gap-2.5 rounded-md px-2 py-1.5 text-left transition-colors cursor-pointer ${
                isSelected
                  ? "bg-[var(--sidebar-hover)] text-[var(--foreground)]"
                  : "text-[var(--foreground)] hover:bg-[var(--sidebar-hover)]"
              }`}
              onMouseEnter={() => {}}
              onClick={() => onSelect(item)}
            >
              <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded border border-[var(--border)] bg-[var(--background)]">
                <Icon className="h-4 w-4 text-[var(--muted)]" />
              </div>
              <div className="min-w-0 flex-1">
                <div className="text-xs font-medium leading-none">{item.title}</div>
                <div className="mt-0.5 truncate text-[11px] text-[var(--muted)]">{item.description}</div>
              </div>
            </button>
          );
        })}
      </div>
    </div>
  );
}
