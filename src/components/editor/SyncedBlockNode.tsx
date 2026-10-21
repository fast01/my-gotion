import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { Editor, JSONContent } from "@tiptap/core";
import { EditorContent, NodeViewWrapper, useEditor, type NodeViewProps } from "@tiptap/react";
import { AlertTriangle, Check, Loader2, Repeat } from "lucide-react";
import { WorkspaceService, events } from "../../lib/api";
import { useToast } from "../ui/Toast";
import { protectUnknown, restoreUnknown, schemaTypesFromExtensions } from "./schemaGuard";
import { getSyncedBlockContentExtensions } from "./extensions";

type LoadState = "loading" | "ready" | "error";
type SaveState = "saved" | "pending" | "saving" | "error";

const EMPTY_DOC = { type: "doc", content: [{ type: "paragraph" }] };

const SAVE_LABEL: Record<SaveState, string> = {
  saved: "Synced",
  pending: "Unsaved",
  saving: "Saving…",
  error: "Not saved",
};

/**
 * A synced block stores only `syncId` in the page. The canonical content lives
 * in its own document and every instance renders it through a small nested
 * editor, so an edit in one place reaches the others by event.
 */
export function SyncedBlockNode({ node, editor: outerEditor, selected }: NodeViewProps) {
  const syncId = String(node.attrs.syncId ?? "");
  const toast = useToast();
  const extensions = useMemo(() => getSyncedBlockContentExtensions(), []);
  const knownTypes = useMemo(() => schemaTypesFromExtensions(extensions), [extensions]);
  const timerRef = useRef<number | null>(null);
  const pendingRef = useRef<{ blocks: unknown; hash: string } | null>(null);
  const savedHashRef = useRef("");
  const savingHashRef = useRef("");
  const [loadState, setLoadState] = useState<LoadState>("loading");
  const [loadError, setLoadError] = useState("");
  const [saveState, setSaveState] = useState<SaveState>("saved");
  const [retryToken, setRetryToken] = useState(0);

  const flushPendingSave = useCallback(async () => {
    const pending = pendingRef.current;
    if (!pending) return;
    pendingRef.current = null;
    savingHashRef.current = pending.hash;
    setSaveState("saving");
    try {
      await WorkspaceService.saveSyncedBlock(syncId, pending.blocks);
      savedHashRef.current = pending.hash;
      savingHashRef.current = "";
      setSaveState("saved");
    } catch (err) {
      // Keep the local content: the next edit retries the save.
      pendingRef.current = pending;
      setSaveState("error");
      savingHashRef.current = "";
      const message = err instanceof Error ? err.message : String(err);
      toast.show(message || "Could not save the synced block", { tone: "error" });
    }
  }, [syncId, toast]);

  const innerEditor = useEditor(
    {
      extensions,
      content: null,
      editable: outerEditor.isEditable,
      editorProps: {
        attributes: { class: "synced-block-body" },
      },
      onUpdate: ({ editor: active }: { editor: Editor }) => {
        const blocks = restoreUnknown(active.getJSON());
        const hash = JSON.stringify(blocks);
        if (hash === savedHashRef.current) return;
        pendingRef.current = { blocks, hash };
        setSaveState("pending");
        if (timerRef.current !== null) window.clearTimeout(timerRef.current);
        timerRef.current = window.setTimeout(() => {
          timerRef.current = null;
          void flushPendingSave();
        }, 800);
      },
    },
    [extensions, syncId],
  );

  useEffect(() => {
    if (!innerEditor) return;
    if (!syncId) {
      setLoadState("error");
      setLoadError("This synced block has no id.");
      return;
    }
    let cancelled = false;
    setLoadState("loading");
    setLoadError("");
    setSaveState("saved");

    const load = async () => {
      try {
        const doc = await WorkspaceService.getSyncedBlock(syncId);
        if (cancelled) return;
        const rawBlocks = doc.blocks ?? EMPTY_DOC;
        savedHashRef.current = JSON.stringify(rawBlocks);
        innerEditor.commands.setContent(protectUnknown(rawBlocks, knownTypes) as JSONContent, {
          emitUpdate: false,
        });
        setLoadState("ready");
      } catch (err) {
        if (cancelled) return;
        setLoadState("error");
        setLoadError(err instanceof Error ? err.message : String(err));
      }
    };
    void load();

    return () => {
      cancelled = true;
    };
  }, [innerEditor, syncId, knownTypes, retryToken]);

  useEffect(() => {
    if (!innerEditor || !syncId) return;
    return events.syncedBlockUpdated.on(async (id) => {
      if (id !== syncId) return;
      try {
        const next = await WorkspaceService.getSyncedBlock(syncId);
        const nextBlocks = next.blocks ?? EMPTY_DOC;
        const hash = JSON.stringify(nextBlocks);
        // Skip our own echo, and never clobber edits the local editor has
        // not saved yet (a remote reload loses to local intent).
        if (pendingRef.current || savingHashRef.current) return;
        if (hash === savedHashRef.current) return;
        savedHashRef.current = hash;
        innerEditor.commands.setContent(protectUnknown(nextBlocks, knownTypes) as JSONContent, {
          emitUpdate: false,
        });
        setSaveState("saved");
      } catch {
        // The canonical document may be gone; keep showing local content.
      }
    });
  }, [innerEditor, syncId, knownTypes]);

  useEffect(() => {
    return () => {
      if (timerRef.current === null) return;
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
      const pending = pendingRef.current;
      if (pending) {
        void WorkspaceService.saveSyncedBlock(syncId, pending.blocks).catch(() => undefined);
      }
    };
  }, [syncId]);

  return (
    <NodeViewWrapper
      as="div"
      data-type="synced-block"
      className={`synced-block${selected ? " is-selected" : ""}`}
      contentEditable={false}
    >
      <div className="synced-block-header">
        <div className="synced-block-title">
          <Repeat className="h-3.5 w-3.5" />
          <span>Synced block</span>
        </div>
        {loadState === "ready" && (
          <span className={`synced-block-status is-${saveState}`}>
            {saveState === "saving" ? (
              <Loader2 className="h-3 w-3 animate-spin" />
            ) : saveState === "error" ? (
              <AlertTriangle className="h-3 w-3" />
            ) : (
              <Check className="h-3 w-3" />
            )}
            {SAVE_LABEL[saveState]}
          </span>
        )}
      </div>

      {loadState === "loading" && (
        <div className="synced-block-placeholder">
          <Loader2 className="h-3.5 w-3.5 animate-spin" />
          Loading synced block…
        </div>
      )}

      {loadState === "error" && (
        <div className="synced-block-placeholder is-error">
          <AlertTriangle className="h-3.5 w-3.5 shrink-0" />
          <span className="min-w-0 flex-1 break-words">{loadError || "Could not load this synced block."}</span>
          <button
            type="button"
            className="synced-block-retry"
            onClick={() => setRetryToken((token) => token + 1)}
          >
            Retry
          </button>
        </div>
      )}

      <EditorContent
        editor={innerEditor}
        className="synced-block-editor"
        hidden={loadState !== "ready"}
      />
    </NodeViewWrapper>
  );
}
