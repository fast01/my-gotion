import { useEffect, useState } from "react";
import { HardDriveDownload } from "lucide-react";
import { WorkspaceService } from "../../lib/api";
import {
  DialogShell,
  Field,
  GHOST_BUTTON_CLASS,
  INPUT_CLASS,
  PRIMARY_BUTTON_CLASS,
  ResultPath,
} from "./DialogShell";
import { TaskProgressBar, isTaskSuccessful, useTaskRunner } from "./TaskProgressBar";

interface BackupDialogProps {
  open: boolean;
  onClose: () => void;
}

export function BackupDialog({ open, onClose }: BackupDialogProps) {
  const { task, running, cancelling, start, cancel, reset } = useTaskRunner("Backup");
  const [destDir, setDestDir] = useState("");

  useEffect(() => {
    if (!open) return;
    setDestDir("");
    reset();
  }, [open, reset]);

  const succeeded = task ? isTaskSuccessful(task) : false;

  const handleStart = () => {
    void start(() => WorkspaceService.startBackup(destDir.trim()));
  };

  return (
    <DialogShell
      open={open}
      title="Back up workspace"
      subtitle="A ZIP with everything needed to restore"
      icon={<HardDriveDownload className="h-4 w-4" />}
      onClose={onClose}
    >
      <div className="space-y-3 px-4 py-4 text-[12px]">
        <div className="rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--background-subtle)] px-2.5 py-2 text-[11.5px] leading-relaxed text-[var(--muted)]">
          Pages, databases, assets, and the sync configuration are included. Caches, sync metadata, and
          conflict copies are skipped.
        </div>

        <Field
          label="Destination folder"
          hint="Absolute path outside the workspace data folder. Leave empty for the default ~/Downloads/MyGotion/<timestamp> folder."
        >
          <input
            type="text"
            value={destDir}
            onChange={(event) => setDestDir(event.target.value)}
            disabled={running}
            spellCheck={false}
            placeholder="~/Downloads/MyGotion/<timestamp>"
            className={INPUT_CLASS}
          />
        </Field>

        <TaskProgressBar task={task} cancelling={cancelling} onCancel={cancel} />

        {succeeded && task?.dest && <ResultPath label="Backup saved to" path={task.dest} />}
      </div>

      <div className="flex items-center justify-between gap-2 border-t border-[var(--border)] px-4 py-2.5">
        <button type="button" onClick={onClose} className={GHOST_BUTTON_CLASS}>
          {succeeded ? "Close" : "Cancel"}
        </button>
        <button
          type="button"
          onClick={handleStart}
          disabled={running}
          className={PRIMARY_BUTTON_CLASS}
        >
          {running ? "Backing up…" : succeeded ? "Back up again" : "Start backup"}
        </button>
      </div>
    </DialogShell>
  );
}
