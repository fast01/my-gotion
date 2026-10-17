import React, { useState, useEffect, useRef, useCallback } from "react";
import type { Editor } from "@tiptap/react";
import {
  GripVertical,
  Trash2,
  Copy,
  ArrowRightLeft,
  Heading1,
  Heading2,
  Heading3,
  Type,
  CheckSquare,
  List,
  Code,
  Quote,
} from "lucide-react";

interface BlockHandleProps {
  editor: Editor | null;
}

interface BlockPosition {
  top: number;
  left: number;
  from: number;
  to: number;
  element: HTMLElement;
}

export function BlockHandle({ editor }: BlockHandleProps) {
  const [blockPos, setBlockPos] = useState<BlockPosition | null>(null);
  const [menuOpen, setMenuOpen] = useState(false);
  const [turnIntoOpen, setTurnIntoOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);
  const isDraggingRef = useRef(false);

  // Close menus on outside click
  useEffect(() => {
    const handleOutsideClick = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setMenuOpen(false);
        setTurnIntoOpen(false);
      }
    };
    window.addEventListener("mousedown", handleOutsideClick);
    return () => {
      window.removeEventListener("mousedown", handleOutsideClick);
    };
  }, []);

  // Track mouse movement to locate top-level blocks
  const handleMouseMove = useCallback((e: MouseEvent) => {
    if (!editor || menuOpen || isDraggingRef.current) return;

    const editorDom = editor.view.dom;
    if (!editorDom.contains(e.target as Node)) {
      return;
    }

    let target = e.target as HTMLElement | null;
    let topBlock: HTMLElement | null = null;

    // Traverse upwards to find direct child of .ProseMirror
    while (target && target !== editorDom) {
      if (target.parentElement === editorDom) {
        topBlock = target;
        break;
      }
      target = target.parentElement;
    }

    if (!topBlock) return;

    const rect = topBlock.getBoundingClientRect();
    const editorRect = editorDom.getBoundingClientRect();

    try {
      const pos = editor.view.posAtDOM(topBlock, 0);
      const $pos = editor.state.doc.resolve(pos);
      const from = $pos.before(1);
      const to = $pos.after(1);

      setBlockPos({
        top: rect.top,
        left: Math.max(8, editorRect.left - 28),
        from,
        to,
        element: topBlock,
      });
    } catch {
      // Ignore if resolved outside valid document range
    }
  }, [editor, menuOpen]);

  useEffect(() => {
    window.addEventListener("mousemove", handleMouseMove);
    return () => {
      window.removeEventListener("mousemove", handleMouseMove);
    };
  }, [handleMouseMove]);

  if (!editor || !blockPos) return null;

  const handleDelete = () => {
    editor.chain().focus().deleteRange({ from: blockPos.from, to: blockPos.to }).run();
    setMenuOpen(false);
    setBlockPos(null);
  };

  const handleDuplicate = () => {
    const node = editor.state.doc.nodeAt(blockPos.from);
    if (node) {
      editor.chain().focus().insertContentAt(blockPos.to, node.toJSON()).run();
    }
    setMenuOpen(false);
  };

  const handleTurnInto = (type: string, attrs?: Record<string, unknown>) => {
    editor.chain().focus().setTextSelection(blockPos.from + 1);
    if (type === "paragraph") {
      editor.chain().focus().setParagraph().run();
    } else if (type === "heading") {
      editor.chain().focus().setNode("heading", attrs ?? { level: 1 }).run();
    } else if (type === "taskList") {
      editor.chain().focus().toggleTaskList().run();
    } else if (type === "bulletList") {
      editor.chain().focus().toggleBulletList().run();
    } else if (type === "codeBlock") {
      editor.chain().focus().setCodeBlock().run();
    } else if (type === "blockquote") {
      editor.chain().focus().toggleBlockquote().run();
    }
    setMenuOpen(false);
    setTurnIntoOpen(false);
  };

  const handleDragStart = (e: React.DragEvent) => {
    isDraggingRef.current = true;
    e.dataTransfer.setData("text/plain", `${blockPos.from},${blockPos.to}`);
    e.dataTransfer.effectAllowed = "move";
  };

  const handleDragEnd = () => {
    isDraggingRef.current = false;
  };

  return (
    <div
      style={{ top: `${blockPos.top + 2}px`, left: `${blockPos.left}px` }}
      className="fixed z-40 flex items-start"
      ref={menuRef}
    >
      <button
        type="button"
        draggable
        onDragStart={handleDragStart}
        onDragEnd={handleDragEnd}
        onClick={() => setMenuOpen(!menuOpen)}
        title="Drag to reorder · click for actions"
        className="flex h-5 w-[18px] cursor-grab items-center justify-center rounded-[var(--radius-sm)] text-[var(--muted-faint)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)] active:cursor-grabbing"
      >
        <GripVertical className="h-3.5 w-3.5" />
      </button>

      {menuOpen && (
        <div className="absolute left-5 top-0 z-50 w-[11.5rem] select-none rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--elevated)] p-1 text-[12px] shadow-[var(--shadow-md)]">
          <button
            type="button"
            onClick={handleDuplicate}
            className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[var(--foreground-soft)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
          >
            <Copy className="h-3 w-3 text-[var(--muted)]" />
            <span>Duplicate</span>
          </button>

          <div className="relative">
            <button
              type="button"
              onClick={() => setTurnIntoOpen(!turnIntoOpen)}
              className="flex w-full items-center justify-between rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[var(--foreground-soft)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            >
              <span className="flex items-center gap-2">
                <ArrowRightLeft className="h-3 w-3 text-[var(--muted)]" />
                <span>Turn into</span>
              </span>
              <span className="text-[9px] text-[var(--muted-faint)]">▸</span>
            </button>

            {turnIntoOpen && (
              <div className="absolute left-full top-0 ml-1 w-[10rem] rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--elevated)] p-1 text-[12px] shadow-[var(--shadow-md)]">
                <button
                  type="button"
                  onClick={() => handleTurnInto("paragraph")}
                  className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 transition-colors hover:bg-[var(--sidebar-hover)]"
                >
                  <Type className="h-3 w-3 text-[var(--muted)]" />
                  <span>Text</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("heading", { level: 1 })}
                  className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 transition-colors hover:bg-[var(--sidebar-hover)]"
                >
                  <Heading1 className="h-3 w-3 text-[var(--muted)]" />
                  <span>Heading 1</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("heading", { level: 2 })}
                  className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 transition-colors hover:bg-[var(--sidebar-hover)]"
                >
                  <Heading2 className="h-3 w-3 text-[var(--muted)]" />
                  <span>Heading 2</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("heading", { level: 3 })}
                  className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 transition-colors hover:bg-[var(--sidebar-hover)]"
                >
                  <Heading3 className="h-3 w-3 text-[var(--muted)]" />
                  <span>Heading 3</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("taskList")}
                  className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 transition-colors hover:bg-[var(--sidebar-hover)]"
                >
                  <CheckSquare className="h-3 w-3 text-[var(--muted)]" />
                  <span>To-do list</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("bulletList")}
                  className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 transition-colors hover:bg-[var(--sidebar-hover)]"
                >
                  <List className="h-3 w-3 text-[var(--muted)]" />
                  <span>Bullet list</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("codeBlock")}
                  className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 transition-colors hover:bg-[var(--sidebar-hover)]"
                >
                  <Code className="h-3 w-3 text-[var(--muted)]" />
                  <span>Code block</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("blockquote")}
                  className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 transition-colors hover:bg-[var(--sidebar-hover)]"
                >
                  <Quote className="h-3 w-3 text-[var(--muted)]" />
                  <span>Quote</span>
                </button>
              </div>
            )}
          </div>

          <div className="my-1 h-px bg-[var(--border)]" />

          <button
            type="button"
            onClick={handleDelete}
            className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[var(--danger)] transition-colors hover:bg-[var(--sidebar-hover)]"
          >
            <Trash2 className="h-3 w-3" />
            <span>Delete</span>
          </button>
        </div>
      )}
    </div>
  );
}
