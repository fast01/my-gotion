import { useEffect, useRef, useState } from "react";
import { AlertTriangle, ArchiveRestore } from "lucide-react";
import { WorkspaceService } from "../../lib/api";
import { useToast } from "../ui/Toast";
import {
  DialogShell,
  Field,
  GHOST_BUTTON_CLASS,
  INPUT_CLASS,
  PRIMARY_BUTTON_CLASS,
  ResultPath,
} from "./DialogShell";
import { TaskProgressBar, isTaskSuccessful, useTaskRunner } from "./TaskProgressBar";

interface RestoreDialogProps {
  open: boolean;
  onClose: () => void;
  /** Called once after a restore replaced the workspace. */
  onRestored?: () => void;
}

export function RestoreDialog({ open, onClose, onRestored }: RestoreDialogProps) {
  const toast = useToast();
  const { task, running, cancelling, start, cancel, reset } = useTaskRunner("Restore");
  const [zipPath, setZipPath] = useState("");
  const [confirming, setConfirming] = useState(false);
  const restoredTask = useRef<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setZipPath("");
    setConfirming(false);
    restoredTask.current = null;
    reset();
  }, [open, reset]);

  const succeeded = task ? isTaskSuccessful(task) : false;

  useEffect(() => {
    if (!succeeded || !task) return;
    if (restoredTask.current === task.id) return;
    restoredTask.current = task.id;
    toast.show("Workspace restored", { tone: "success" });
    onRestored?.();
  }, [succeeded, task, toast, onRestored]);

  const beginRestore = () => {
    setConfirming(false);
    void start(() => WorkspaceService.startRestore(zipPath.trim()));
  };

  const canRestore = zipPath.trim().length > 0 && !running;

  return (
    <DialogShell
      open={open}
      title="Restore from backup"
      subtitle="Replace this workspace with an earlier backup"
      icon={<ArchiveRestore className="h-4 w-4" />}
      dismissible={!running}
      onClose={onClose}
    >
      <div className="space-y-3 px-4 py-4 text-[12px]">
        <Field
          label="Backup archive"
          hint="Absolute path to a workspace-backup-*.zip created by Backup. The archive is validated before anything is replaced."
        >
          <input
            type="text"
            value={zipPath}
            onChange={(event) => {
              setZipPath(event.target.value);
              setConfirming(false);
            }}
            disabled={running}
            spellCheck={false}
            placeholder="~/Downloads/MyGotion/workspace-backup-20261018-153000.zip"
            className={INPUT_CLASS}
          />
        </Field>

        {confirming && !succeeded && (
          <div className="space-y-2 rounded-[var(--radius-md)] border border-[var(--danger)] bg-[rgba(212,67,51,0.07)] px-3 py-2.5">
            <div className="flex items-start gap-2">
              <AlertTriangle className="mt-px h-4 w-4 shrink-0 text-[var(--danger)]" />
              <div className="min-w-0 text-[11.5px] leading-relaxed text-[var(--foreground-soft)]">
                <span className="font-medium text-[var(--danger)]">Replace the current workspace?</span>{" "}
                Every page, database, and asset will be replaced by the contents of the archive. This cannot
                be undone.
              </div>
            </div>
            <div className="flex justify-end gap-1.5">
              <button type="button" onClick={() => setConfirming(false)} className={GHOST_BUTTON_CLASS}>
                Keep current data
              </button>
              <button
                type="button"
                onClick={beginRestore}
                className="rounded-[var(--radius-sm)] bg-[var(--danger)] px-3 py-1.5 text-[11.5px] font-medium text-white transition-opacity hover:opacity-90"
              >
                Replace workspace
              </button>
            </div>
          </div>
        )}

        <TaskProgressBar task={task} cancelling={cancelling} onCancel={cancel} />

        {succeeded && task?.dest && <ResultPath label="Restored from" path={task.dest} />}
      </div>

      <div className="flex items-center justify-between gap-2 border-t border-[var(--border)] px-4 py-2.5">
        <button type="button" onClick={onClose} disabled={running} className={GHOST_BUTTON_CLASS}>
          {succeeded ? "Close" : "Cancel"}
        </button>
        {succeeded ? (
          <button type="button" onClick={onClose} className={PRIMARY_BUTTON_CLASS}>
            Done
          </button>
        ) : (
          <button
            type="button"
            onClick={() => setConfirming(true)}
            disabled={!canRestore || confirming}
            className={PRIMARY_BUTTON_CLASS}
          >
            {running ? "Restoring…" : "Restore…"}
          </button>
        )}
      </div>
    </DialogShell>
  );
}
