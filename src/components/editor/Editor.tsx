import React, { useState, useEffect, useMemo, useRef } from "react";
import { useEditor, EditorContent } from "@tiptap/react";
import type { Editor as TiptapEditor, JSONContent, Range } from "@tiptap/core";
import type { SuggestionKeyDownProps } from "@tiptap/suggestion";
import { getEditorExtensions, ensureHeadingIds } from "./extensions";
import { createSlashSuggestionExtension, SuggestionState } from "./suggestion";
import { SlashCommandMenu, CommandItem, setInsertDialogListener, type InsertDialogRequest } from "./SlashCommandMenu";
import { BlockHandle } from "./BlockHandle";
import { log } from "../../lib/logger";
import { BubbleToolbar } from "./BubbleToolbar";
import { TableControls } from "./TableControls";
import { PageLinkMenu } from "./PageLinkMenu";
import { PageCover, PageIconPicker } from "./PageMeta";
import {
  createPageLinkSuggestionExtension,
  insertPageLink,
  type PageLinkItem,
  type PageLinkSuggestionState,
} from "./pageLinkSuggestion";
import {
  formatMentionDate,
  insertMention,
  MentionMenu,
  type MentionItem,
  type MentionSuggestionState,
} from "./MentionNode";
import { BookmarkInsertDialog, type LinkCardAttrs } from "./BookmarkNode";
import { MathEditDialog, setMathEditListener, type MathEditRequest } from "./MathNode";
import { CURRENT_SCHEMA_VERSION, protectUnknown, schemaTypesFromExtensions } from "./schemaGuard";
import { WorkspaceService, events } from "../../lib/api";
import { useToast } from "../ui/Toast";
import { useAutoSave } from "../../hooks/useAutoSave";
import { Check, Loader2, AlertCircle, X, Star } from "lucide-react";
import { useEditorPrefs } from "../../lib/editorPrefs";
import "./editor.css";

interface EditorProps {
  pageId: string;
  initialContent?: unknown;
  title: string;
  onTitleChange?: (newTitle: string) => void;
  /** Called when a page-link chip is clicked. */
  onNavigatePage?: (id: string) => void;
  /** Page emoji, shown next to the title. */
  icon?: string;
  /** Page cover: a CSS gradient. */
  cover?: string;
  onMetaChange?: (icon: string, cover: string) => void;
  /** Whether the page is pinned in the sidebar favorites. */
  starred?: boolean;
  onToggleStar?: () => void;
  /** Version of the persisted block schema this page was written with. */
  schemaVersion?: number;
}

export function Editor({
  pageId,
  initialContent,
  title,
  onTitleChange,
  onNavigatePage,
  icon,
  cover,
  onMetaChange,
  schemaVersion,
  starred = false,
  onToggleStar,
}: EditorProps) {
  const [suggestionState, setSuggestionState] = useState<SuggestionState | null>(null);
  const [pageLinkState, setPageLinkState] = useState<PageLinkSuggestionState | null>(null);
  const [mentionState, setMentionState] = useState<MentionSuggestionState | null>(null);
  const [insertDialog, setInsertDialog] = useState<InsertDialogRequest | null>(null);
  const [mathEdit, setMathEdit] = useState<MathEditRequest | null>(null);
  const [versionBannerDismissed, setVersionBannerDismissed] = useState(false);
  const onNavigatePageRef = useRef(onNavigatePage);
  onNavigatePageRef.current = onNavigatePage;
  const onKeyDownRef = useRef<((props: SuggestionKeyDownProps) => boolean) | null>(null);
  const editorContainerRef = useRef<HTMLDivElement>(null);
  const editorRef = useRef<TiptapEditor | null>(null);

  const extensions = useMemo(() => {
    const baseExtensions = getEditorExtensions({
      onNavigatePage: (id) => onNavigatePageRef.current?.(id),
      onMentionStateChange: setMentionState,
      onMentionRequestDate: () => {
        setMentionState((prev) => (prev ? { ...prev, pickOpen: true } : prev));
      },
      onMentionSelect: (item: MentionItem, range: Range) => {
        const activeEditor = editorRef.current;
        if (!activeEditor) return;
        insertMention(activeEditor, range, item);
        setMentionState(null);
      },
      onMathClick: (mathNode, pos) => {
        const activeEditor = editorRef.current;
        if (!activeEditor) return;
        setMathEdit({
          editor: activeEditor,
          pos,
          kind: mathNode.type.name === "inlineMath" ? "inline" : "block",
          latex: String(mathNode.attrs.latex ?? ""),
        });
      },
    });
    const slashExtension = createSlashSuggestionExtension({
      onStateChange: (stateOrFn) => {
        setSuggestionState(stateOrFn);
      },
      onKeyDownRef,
    });
    const pageLinkExtension = createPageLinkSuggestionExtension({ onStateChange: setPageLinkState });
    return [...baseExtensions, slashExtension, pageLinkExtension];
  }, []);

  const schemaTypes = useMemo(() => schemaTypesFromExtensions(extensions), [extensions]);

  const parsedInitialContent = useMemo(() => {
    let parsed: unknown;
    if (!initialContent) {
      parsed = { type: "doc", content: [{ type: "paragraph" }] };
    } else if (typeof initialContent === "string") {
      try {
        parsed = JSON.parse(initialContent);
      } catch {
        parsed = {
          type: "doc",
          content: [{ type: "paragraph", content: [{ type: "text", text: initialContent }] }],
        };
      }
    } else {
      parsed = initialContent;
    }
    return protectUnknown(parsed, schemaTypes) as JSONContent;
  }, [initialContent, schemaTypes]);

  const editor = useEditor({
    extensions,
    content: parsedInitialContent,
    autofocus: false,
    onCreate: ({ editor: createdEditor }) => {
      editorRef.current = createdEditor;
      ensureHeadingIds(createdEditor);
    },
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
                log.error("editor", "Failed to upload pasted image", err);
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
                log.error("editor", "Failed to upload dropped image", err);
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

  editorRef.current = editor;

  // Re-sync editor content when switching pages
  useEffect(() => {
    if (!editor || editor.isDestroyed) return;
    editor.commands.setContent(parsedInitialContent);
    ensureHeadingIds(editor);
  }, [pageId, editor, parsedInitialContent]);

  // Spell check is a user preference: toggle it on the live DOM without
  // rebuilding the editor (that would drop selection and undo history).
  const { spellcheck } = useEditorPrefs();
  useEffect(() => {
    if (!editor || editor.isDestroyed) return;
    editor.view.dom.setAttribute("spellcheck", spellcheck ? "true" : "false");
  }, [editor, spellcheck]);

  const { saveStatus } = useAutoSave(pageId, editor);
  const saveStatusRef = useRef(saveStatus);
  saveStatusRef.current = saveStatus;
  const toast = useToast();

  // A sync can replace this page on disk while it is open. Reload when the
  // editor has nothing unsaved; never clobber edits in progress.
  useEffect(() => {
    if (!editor) return;
    const off = events.pageUpdated.on(async (id) => {
      if (id !== pageId) return;
      if (saveStatusRef.current !== "saved") {
        toast.show("This page changed on another device", {
          tone: "error",
          detail: "Your unsaved edits were kept. Reload the page to see the other version.",
          duration: 10000,
        });
        return;
      }
      try {
        const doc = await WorkspaceService.getPage(pageId);
        if (!doc?.blocks) return;
        const protectedBlocks = protectUnknown(doc.blocks, schemaTypes);
        const next = JSON.stringify(protectedBlocks);
        if (next === JSON.stringify(editor.getJSON())) return;
        editor.commands.setContent(protectedBlocks as JSONContent, { emitUpdate: false });
        ensureHeadingIds(editor);
      } catch {
        // The page may have been trashed or purged; the tree already reflects it.
      }
    });
    return off;
  }, [editor, pageId, toast, schemaTypes]);

  useEffect(() => setInsertDialogListener(setInsertDialog), []);
  useEffect(() => setMathEditListener(setMathEdit), []);

  const handleSelectCommand = (item: CommandItem) => {
    if (editor && suggestionState?.range) {
      item.command(editor, suggestionState.range);
      setSuggestionState(null);
    }
  };

  const handleSelectPageLink = (item: PageLinkItem) => {
    if (editor && pageLinkState?.range) {
      insertPageLink(editor, pageLinkState.range, item);
      setPageLinkState(null);
    }
  };

  const handleSelectMention = (item: MentionItem) => {
    if (!editor || !mentionState) return;
    if (item.kind === "pick") {
      setMentionState((prev) => (prev ? { ...prev, pickOpen: true } : prev));
      return;
    }
    insertMention(editor, mentionState.range, item);
    setMentionState(null);
  };

  const handlePickMentionDate = (isoDate: string) => {
    if (!editor || !mentionState) return;
    insertMention(editor, mentionState.range, {
      kind: "date",
      date: isoDate,
      label: formatMentionDate(isoDate),
    });
    setMentionState(null);
  };

  const handleInsertDialogSubmit = (attrs: LinkCardAttrs) => {
    if (!insertDialog) return;
    insertDialog.editor
      .chain()
      .focus()
      .deleteRange(insertDialog.range)
      .insertContent({ type: insertDialog.kind, attrs })
      .run();
    setInsertDialog(null);
  };

  const handleMathEditSubmit = (latex: string) => {
    if (!mathEdit) return;
    const { editor: activeEditor, pos } = mathEdit;
    activeEditor
      .chain()
      .focus()
      .command(({ tr }) => {
        const mathNode = tr.doc.nodeAt(pos);
        if (!mathNode || (mathNode.type.name !== "inlineMath" && mathNode.type.name !== "blockMath")) {
          return false;
        }
        if (!latex.trim()) {
          tr.delete(pos, pos + mathNode.nodeSize);
          return true;
        }
        tr.setNodeMarkup(pos, mathNode.type, { ...mathNode.attrs, latex });
        return true;
      })
      .run();
    setMathEdit(null);
  };

  const handleMathEditCancel = () => {
    if (!mathEdit) return;
    const { editor: activeEditor, pos } = mathEdit;
    const mathNode = activeEditor.state.doc.nodeAt(pos);
    const isFormula =
      mathNode && (mathNode.type.name === "inlineMath" || mathNode.type.name === "blockMath");
    if (isFormula && !String(mathNode.attrs.latex ?? "").trim()) {
      activeEditor
        .chain()
        .command(({ tr }) => {
          tr.delete(pos, pos + mathNode.nodeSize);
          return true;
        })
        .run();
    }
    setMathEdit(null);
  };

  const showVersionBanner =
    !versionBannerDismissed && (schemaVersion ?? 1) > CURRENT_SCHEMA_VERSION;

  return (
    <div className="relative w-full" ref={editorContainerRef}>
      {showVersionBanner && (
        <div className="mb-4 flex items-start justify-between gap-3 rounded-[var(--radius-lg)] border border-[var(--warning)] bg-[var(--background-subtle)] px-3 py-2">
          <div className="flex items-start gap-2 text-[12px] leading-relaxed text-[var(--foreground-soft)]">
            <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--warning)]" />
            <span>This page was created by a newer version; unknown blocks are read-only.</span>
          </div>
          <button
            type="button"
            onClick={() => setVersionBannerDismissed(true)}
            className="rounded-[var(--radius-sm)] p-0.5 text-[var(--muted)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            aria-label="Dismiss"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      )}
      {onMetaChange && (
        <PageCover icon={icon} cover={cover} onChange={onMetaChange} />
      )}
      <div className="group/page mb-6 flex items-start justify-between gap-3">
        <div className="flex min-w-0 flex-1 items-start gap-2">
          {onMetaChange && <PageIconPicker icon={icon} cover={cover} onChange={onMetaChange} />}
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
            className="w-full resize-none overflow-hidden border-none bg-transparent text-[32px] font-semibold leading-[1.2] tracking-[-0.022em] text-[var(--foreground)] outline-none placeholder:text-[var(--muted-faint)]"
          />
        </div>

        <div className="flex shrink-0 items-center gap-1">
          {onToggleStar && (
            <button
              type="button"
              onClick={onToggleStar}
              aria-pressed={starred}
              title={starred ? "Remove from favorites" : "Add to favorites"}
              className={`rounded-[var(--radius-sm)] p-1 transition-colors hover:bg-[var(--sidebar-hover)] ${
                starred
                  ? "text-[var(--accent)]"
                  : "text-[var(--muted)] hover:text-[var(--foreground)]"
              }`}
            >
              <Star className={`h-4 w-4 ${starred ? "fill-current" : ""}`} />
            </button>
          )}
          <SaveIndicator status={saveStatus} />
        </div>
      </div>

      <div className="relative min-h-[280px]">
        <BlockHandle editor={editor} />
        <EditorContent editor={editor} />
        {editor && <BubbleToolbar editor={editor} />}
        {editor && <TableControls editor={editor} />}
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

      {pageLinkState && editor && (
        <PageLinkMenu state={pageLinkState} onSelect={handleSelectPageLink} onClose={() => setPageLinkState(null)} />
      )}

      {mentionState && editor && (
        <MentionMenu
          state={mentionState}
          onSelect={handleSelectMention}
          onPickDate={handlePickMentionDate}
          onClose={() => setMentionState(null)}
        />
      )}

      {insertDialog && (
        <BookmarkInsertDialog
          kind={insertDialog.kind}
          onCancel={() => setInsertDialog(null)}
          onSubmit={handleInsertDialogSubmit}
        />
      )}

      {mathEdit && (
        <MathEditDialog
          key={`${mathEdit.kind}:${mathEdit.pos}:${mathEdit.latex}`}
          kind={mathEdit.kind}
          initialLatex={mathEdit.latex}
          onCancel={handleMathEditCancel}
          onSubmit={handleMathEditSubmit}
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
