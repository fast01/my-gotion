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
      style={{
        position: "fixed",
        top: `${blockPos.top + 2}px`,
        left: `${blockPos.left}px`,
      }}
      className="z-40 flex items-center"
      ref={menuRef}
    >
      <div
        draggable
        onDragStart={handleDragStart}
        onDragEnd={handleDragEnd}
        onClick={() => setMenuOpen(!menuOpen)}
        className="flex h-5 w-5 items-center justify-center rounded hover:bg-[var(--sidebar-hover)] text-[var(--muted)] hover:text-[var(--foreground)] cursor-grab active:cursor-grabbing transition-colors"
        title="Drag to reorder, click for actions"
      >
        <GripVertical className="h-4 w-4" />
      </div>

      {menuOpen && (
        <div className="absolute top-6 left-0 z-50 w-48 rounded-lg border border-[var(--border)] bg-[var(--card)] p-1 shadow-lg text-xs select-none">
          <button
            type="button"
            onClick={handleDelete}
            className="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-red-600 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-950/30 cursor-pointer"
          >
            <Trash2 className="h-3.5 w-3.5" />
            <span>Delete</span>
          </button>

          <button
            type="button"
            onClick={handleDuplicate}
            className="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-[var(--foreground)] hover:bg-[var(--sidebar-hover)] cursor-pointer"
          >
            <Copy className="h-3.5 w-3.5 text-[var(--muted)]" />
            <span>Duplicate</span>
          </button>

          <div className="relative">
            <button
              type="button"
              onClick={() => setTurnIntoOpen(!turnIntoOpen)}
              className="flex w-full items-center justify-between rounded px-2 py-1.5 text-left text-[var(--foreground)] hover:bg-[var(--sidebar-hover)] cursor-pointer"
            >
              <div className="flex items-center gap-2">
                <ArrowRightLeft className="h-3.5 w-3.5 text-[var(--muted)]" />
                <span>Turn into</span>
              </div>
              <span className="text-[10px] text-[var(--muted)]">▶</span>
            </button>

            {turnIntoOpen && (
              <div className="absolute top-0 left-full ml-1 w-44 rounded-lg border border-[var(--border)] bg-[var(--card)] p-1 shadow-lg text-xs">
                <button
                  type="button"
                  onClick={() => handleTurnInto("paragraph")}
                  className="flex w-full items-center gap-2 rounded px-2 py-1.5 hover:bg-[var(--sidebar-hover)] cursor-pointer"
                >
                  <Type className="h-3.5 w-3.5 text-[var(--muted)]" />
                  <span>Text</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("heading", { level: 1 })}
                  className="flex w-full items-center gap-2 rounded px-2 py-1.5 hover:bg-[var(--sidebar-hover)] cursor-pointer"
                >
                  <Heading1 className="h-3.5 w-3.5 text-[var(--muted)]" />
                  <span>Heading 1</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("heading", { level: 2 })}
                  className="flex w-full items-center gap-2 rounded px-2 py-1.5 hover:bg-[var(--sidebar-hover)] cursor-pointer"
                >
                  <Heading2 className="h-3.5 w-3.5 text-[var(--muted)]" />
                  <span>Heading 2</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("heading", { level: 3 })}
                  className="flex w-full items-center gap-2 rounded px-2 py-1.5 hover:bg-[var(--sidebar-hover)] cursor-pointer"
                >
                  <Heading3 className="h-3.5 w-3.5 text-[var(--muted)]" />
                  <span>Heading 3</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("taskList")}
                  className="flex w-full items-center gap-2 rounded px-2 py-1.5 hover:bg-[var(--sidebar-hover)] cursor-pointer"
                >
                  <CheckSquare className="h-3.5 w-3.5 text-[var(--muted)]" />
                  <span>To-do list</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("bulletList")}
                  className="flex w-full items-center gap-2 rounded px-2 py-1.5 hover:bg-[var(--sidebar-hover)] cursor-pointer"
                >
                  <List className="h-3.5 w-3.5 text-[var(--muted)]" />
                  <span>Bullet list</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("codeBlock")}
                  className="flex w-full items-center gap-2 rounded px-2 py-1.5 hover:bg-[var(--sidebar-hover)] cursor-pointer"
                >
                  <Code className="h-3.5 w-3.5 text-[var(--muted)]" />
                  <span>Code block</span>
                </button>
                <button
                  type="button"
                  onClick={() => handleTurnInto("blockquote")}
                  className="flex w-full items-center gap-2 rounded px-2 py-1.5 hover:bg-[var(--sidebar-hover)] cursor-pointer"
                >
                  <Quote className="h-3.5 w-3.5 text-[var(--muted)]" />
                  <span>Quote</span>
                </button>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
