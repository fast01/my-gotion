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
    <div className="relative w-full space-y-4" ref={editorContainerRef}>
      {/* Title & Save Status Header */}
      <div className="space-y-2 pb-2">
        <div className="flex items-center justify-between gap-4">
          <input
            type="text"
            value={title}
            onChange={(e) => onTitleChange?.(e.target.value)}
            placeholder="Untitled"
            className="w-full text-3xl font-bold tracking-tight text-[var(--foreground)] bg-transparent border-none focus:outline-none placeholder:text-[var(--muted)]/40"
          />

          <div className="shrink-0 flex items-center gap-1.5 text-[11px] font-medium select-none px-2 py-0.5 rounded-full border border-[var(--border)] bg-[var(--sidebar-bg)]">
            {saveStatus === "saving" && (
              <>
                <Loader2 className="w-3 h-3 animate-spin text-[var(--accent)]" />
                <span className="text-[var(--muted)]">Saving...</span>
              </>
            )}
            {saveStatus === "saved" && (
              <>
                <Check className="w-3 h-3 text-emerald-500" />
                <span className="text-[var(--muted)]">Saved</span>
              </>
            )}
            {saveStatus === "unsaved" && (
              <>
                <AlertCircle className="w-3 h-3 text-amber-500" />
                <span className="text-[var(--muted)]">Unsaved</span>
              </>
            )}
          </div>
        </div>
      </div>

      {/* TipTap Editor Body */}
      <div className="relative min-h-[350px]">
        <BlockHandle editor={editor} />
        <EditorContent editor={editor} />
      </div>

      {/* Floating Slash Command Menu */}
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
