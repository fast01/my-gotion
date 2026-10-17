import React, { useState, useEffect, useMemo, useRef } from "react";
import { useEditor, EditorContent } from "@tiptap/react";
import type { SuggestionKeyDownProps } from "@tiptap/suggestion";
import { getEditorExtensions } from "./extensions";
import { createSlashSuggestionExtension, SuggestionState } from "./suggestion";
import { SlashCommandMenu, CommandItem } from "./SlashCommandMenu";
import { BlockHandle } from "./BlockHandle";
import { WorkspaceService } from "../../mygo";
import { useAutoSave } from "../../hooks/useAutoSave";
import { Check, Loader2, AlertCircle } from "lucide-react";
import "./editor.css";

interface EditorProps {
  pageId: string;
  initialContent?: unknown;
  title: string;
  onTitleChange?: (newTitle: string) => void;
}

export function Editor({ pageId, initialContent, title, onTitleChange }: EditorProps) {
  const [suggestionState, setSuggestionState] = useState<SuggestionState | null>(null);
  const onKeyDownRef = useRef<((props: SuggestionKeyDownProps) => boolean) | null>(null);
  const editorContainerRef = useRef<HTMLDivElement>(null);

  const extensions = useMemo(() => {
    const baseExtensions = getEditorExtensions();
    const slashExtension = createSlashSuggestionExtension({
      onStateChange: (stateOrFn) => {
        setSuggestionState(stateOrFn);
      },
      onKeyDownRef,
    });
    return [...baseExtensions, slashExtension];
  }, []);

  const parsedInitialContent = useMemo(() => {
    if (!initialContent) {
      return {
        type: "doc",
        content: [
          {
            type: "paragraph",
          },
        ],
      };
    }
    if (typeof initialContent === "string") {
      try {
        return JSON.parse(initialContent);
      } catch {
        return {
          type: "doc",
          content: [{ type: "paragraph", content: [{ type: "text", text: initialContent }] }],
        };
      }
    }
    return initialContent;
  }, [initialContent]);

  const editor = useEditor({
    extensions,
    content: parsedInitialContent,
    autofocus: false,
    editorProps: {
      attributes: {
        class: "prose dark:prose-invert max-w-none focus:outline-none min-h-[300px] text-sm",
      },
      handlePaste: (view, event) => {
        const files = event.clipboardData?.files;
        if (files && files.length > 0) {
          const file = files[0];
          const imageNode = view.state.schema.nodes.image;
          if (file && file.type.startsWith("image/") && imageNode) {
            const reader = new FileReader();
            reader.onload = async () => {
              const base64 = reader.result as string;
              try {
                const url = await WorkspaceService.uploadAsset(file.name || "pasted.png", base64);
                view.dispatch(view.state.tr.replaceSelectionWith(imageNode.create({ src: url })));
              } catch (err) {
                console.error("Failed to upload pasted image:", err);
              }
            };
            reader.readAsDataURL(file);
            return true;
          }
        }
        return false;
      },
      handleDrop: (view, event) => {
        const files = event.dataTransfer?.files;
        if (files && files.length > 0) {
          const file = files[0];
          const imageNode = view.state.schema.nodes.image;
          if (file && file.type.startsWith("image/") && imageNode) {
            const coordinates = view.posAtCoords({ left: event.clientX, top: event.clientY });
            if (!coordinates) return false;
            const reader = new FileReader();
            reader.onload = async () => {
              const base64 = reader.result as string;
              try {
                const url = await WorkspaceService.uploadAsset(file.name || "dropped.png", base64);
                const node = imageNode.create({ src: url });
                view.dispatch(view.state.tr.insert(coordinates.pos, node));
              } catch (err) {
                console.error("Failed to upload dropped image:", err);
              }
            };
            reader.readAsDataURL(file);
            return true;
          }
        }

        const data = event.dataTransfer?.getData("text/plain");
        if (!data || !data.includes(",")) return false;

        const [fromString, toString] = data.split(",");
        const from = Number(fromString);
        const to = Number(toString);
        if (Number.isNaN(from) || Number.isNaN(to)) return false;

        const coordinates = view.posAtCoords({ left: event.clientX, top: event.clientY });
        if (!coordinates) return false;

        const targetPos = coordinates.pos;
        const slice = view.state.doc.slice(from, to);
        const tr = view.state.tr;

        if (targetPos >= from && targetPos <= to) {
          return false;
        }

        if (targetPos < from) {
          tr.delete(from, to);
          tr.insert(targetPos, slice.content);
        } else {
          tr.insert(targetPos, slice.content);
          tr.delete(from, to);
        }

        view.dispatch(tr);
        return true;
      },
    },
  });

  // Re-sync editor content when switching pages
  useEffect(() => {
    if (!editor || editor.isDestroyed) return;
    editor.commands.setContent(parsedInitialContent);
  }, [pageId, editor, parsedInitialContent]);

  const { saveStatus } = useAutoSave(pageId, editor);

  const handleSelectCommand = (item: CommandItem) => {
    if (editor && suggestionState?.range) {
      item.command(editor, suggestionState.range);
      setSuggestionState(null);
    }
  };

  return (
    <div className="relative w-full" ref={editorContainerRef}>
      <div className="mb-6 flex items-start justify-between gap-4">
        <textarea
          value={title}
          onChange={(e) => onTitleChange?.(e.target.value)}
          onInput={(e) => {
            const el = e.currentTarget;
            el.style.height = "auto";
            el.style.height = `${el.scrollHeight}px`;
          }}
          placeholder="Untitled"
          rows={1}
          spellCheck={false}
          className="w-full resize-none overflow-hidden border-none bg-transparent text-[32px] font-bold leading-[1.2] tracking-[-0.025em] text-[var(--foreground)] outline-none placeholder:text-[var(--muted-faint)]"
        />

        <SaveIndicator status={saveStatus} />
      </div>

      <div className="relative min-h-[280px]">
        <BlockHandle editor={editor} />
        <EditorContent editor={editor} />
      </div>

      {suggestionState?.isOpen && editor && (
        <SlashCommandMenu
          editor={editor}
          range={suggestionState.range}
          clientRect={suggestionState.clientRect}
          query={suggestionState.query}
          selectedIndex={suggestionState.selectedIndex}
          filteredItems={suggestionState.items}
          onClose={() => setSuggestionState(null)}
          onSelect={handleSelectCommand}
        />
      )}
    </div>
  );
}

function SaveIndicator({ status }: { status: "saved" | "saving" | "unsaved" }) {
  if (status === "saving") {
    return (
      <span className="mt-2 flex shrink-0 items-center gap-1.5 rounded-full border border-[var(--border)] px-2 py-0.5 text-[11px] text-[var(--muted)]">
        <Loader2 className="h-3 w-3 animate-spin" />
        Saving
      </span>
    );
  }
  if (status === "unsaved") {
    return (
      <span className="mt-2 flex shrink-0 items-center gap-1.5 rounded-full border border-[var(--border)] px-2 py-0.5 text-[11px] text-[var(--warning)]">
        <AlertCircle className="h-3 w-3" />
        Unsaved
      </span>
    );
  }
  return (
    <span className="mt-2 flex shrink-0 items-center gap-1.5 text-[11px] text-[var(--muted-faint)]">
      <Check className="h-3 w-3" />
      Saved
    </span>
  );
}
