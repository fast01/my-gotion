import { useEffect, useRef, useState, useCallback } from "react";
import type { Editor } from "@tiptap/react";
import { WorkspaceService } from "../lib/api";
import { CURRENT_SCHEMA_VERSION, restoreUnknown } from "../components/editor/schemaGuard";
import { log } from "../lib/logger";

export type SaveStatus = "saved" | "saving" | "unsaved";

export function useAutoSave(pageId: string | null, editor: Editor | null) {
  const [saveStatus, setSaveStatus] = useState<SaveStatus>("saved");
  const isComposingRef = useRef(false);
  const debounceTimerRef = useRef<number | null>(null);
  const isDirtyRef = useRef(false);
  const currentPageIdRef = useRef<string | null>(pageId);

  currentPageIdRef.current = pageId;

  const performSave = useCallback(async (targetPageId: string, currentEditor: Editor) => {
    if (!targetPageId) return;
    try {
      setSaveStatus("saving");
      const json = restoreUnknown(currentEditor.getJSON());
      await WorkspaceService.savePageContent(targetPageId, CURRENT_SCHEMA_VERSION, json);
      isDirtyRef.current = false;
      setSaveStatus("saved");
    } catch (err) {
      log.error("autosave", "Auto-save failed", err, { pageId });
      setSaveStatus("unsaved");
    }
  }, []);

  const flush = useCallback(() => {
    clearTimeout(debounceTimerRef.current ?? undefined);
    debounceTimerRef.current = null;
    if (isDirtyRef.current && currentPageIdRef.current && editor) {
      void performSave(currentPageIdRef.current, editor);
    }
  }, [editor, performSave]);

  // Bind CJK IME composition listeners to ProseMirror root
  useEffect(() => {
    if (!editor) return;

    const dom = editor.view.dom;
    const onCompStart = () => {
      isComposingRef.current = true;
    };
    const onCompEnd = () => {
      isComposingRef.current = false;
      if (isDirtyRef.current && currentPageIdRef.current) {
        clearTimeout(debounceTimerRef.current ?? undefined);
        setSaveStatus("unsaved");
        debounceTimerRef.current = window.setTimeout(() => {
          if (currentPageIdRef.current && editor) {
            void performSave(currentPageIdRef.current, editor);
          }
        }, 1000);
      }
    };

    dom.addEventListener("compositionstart", onCompStart);
    dom.addEventListener("compositionend", onCompEnd);

    return () => {
      dom.removeEventListener("compositionstart", onCompStart);
      dom.removeEventListener("compositionend", onCompEnd);
    };
  }, [editor, performSave]);

  // Handle editor updates
  useEffect(() => {
    if (!editor || !pageId) return;

    const handleUpdate = () => {
      isDirtyRef.current = true;
      setSaveStatus("unsaved");

      if (isComposingRef.current) {
        return;
      }

      clearTimeout(debounceTimerRef.current ?? undefined);
      debounceTimerRef.current = window.setTimeout(() => {
        if (currentPageIdRef.current && editor) {
          void performSave(currentPageIdRef.current, editor);
        }
      }, 1000);
    };

    editor.on("update", handleUpdate);
    return () => {
      editor.off("update", handleUpdate);
    };
  }, [editor, pageId, performSave]);

  // Flush on pageId change
  useEffect(() => {
    return () => {
      flush();
    };
  }, [pageId, flush]);

  // Flush on beforeunload
  useEffect(() => {
    window.addEventListener("beforeunload", flush);
    return () => {
      window.removeEventListener("beforeunload", flush);
    };
  }, [flush]);

  return { saveStatus, flush };
}
