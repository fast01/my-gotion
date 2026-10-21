import { useCallback, useEffect, useRef, useState } from "react";
import { AlertCircle, Check, Loader2, XCircle } from "lucide-react";
import { WorkspaceService, events, type TaskProgress } from "../../lib/api";
import { useToast } from "../ui/Toast";
import { errorText } from "./DialogShell";

/** The backend reports completion as "completed"; "done" is accepted as well. */
export function isTaskSuccessful(task: TaskProgress): boolean {
  return task.status === "completed" || task.status === "done";
}

export function isTaskFailed(task: TaskProgress): boolean {
  return task.status === "failed" || task.status === "error";
}

export function isTaskCancelled(task: TaskProgress): boolean {
  return task.status === "cancelled";
}

export interface TaskRunner {
  task: TaskProgress | null;
  starting: boolean;
  running: boolean;
  cancelling: boolean;
  start: (run: () => Promise<string>) => Promise<void>;
  cancel: () => void;
  reset: () => void;
}

/**
 * useTaskRunner starts a backend task, follows its task_progress events, and
 * turns terminal failures into toasts. Completed tasks are left to the caller
 * so each dialog can show its own result path.
 */
export function useTaskRunner(label: string): TaskRunner {
  const toast = useToast();
  const [task, setTask] = useState<TaskProgress | null>(null);
  const [starting, setStarting] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const taskID = useRef<string | null>(null);
  const notified = useRef<string | null>(null);
  const gotEvent = useRef(false);

  const announce = useCallback(
    (progress: TaskProgress) => {
      if (notified.current === progress.id) return;
      if (isTaskFailed(progress)) {
        notified.current = progress.id;
        toast.show(`${label} failed`, {
          tone: "error",
          detail: progress.error || progress.message,
          duration: 12000,
        });
      } else if (isTaskCancelled(progress)) {
        notified.current = progress.id;
        toast.show(`${label} cancelled`, { tone: "info" });
      }
    },
    [label, toast],
  );

  const announceRef = useRef(announce);
  announceRef.current = announce;

  useEffect(() => {
    const off = events.taskProgress.on((progress) => {
      if (progress.id !== taskID.current) return;
      gotEvent.current = true;
      setTask(progress);
      if (progress.status !== "running") setCancelling(false);
      announceRef.current(progress);
    });
    return off;
  }, []);

  const reset = useCallback(() => {
    taskID.current = null;
    notified.current = null;
    gotEvent.current = false;
    setTask(null);
    setStarting(false);
    setCancelling(false);
  }, []);

  const start = useCallback(
    async (run: () => Promise<string>) => {
      reset();
      setStarting(true);
      try {
        const id = await run();
        taskID.current = id;
        setTask({
          id,
          kind: "",
          status: "running",
          percent: 0,
          message: "Starting…",
          startedAt: Date.now(),
        });
        // The first progress event can arrive before the ID does; seed from the
        // task registry so a task that already failed is not left spinning.
        try {
          const snapshot = (await WorkspaceService.listRecentTasks()).find((item) => item.id === id);
          // A live event is newer than the registry snapshot.
          if (snapshot && !gotEvent.current) {
            setTask(snapshot);
            if (snapshot.status !== "running") setCancelling(false);
            announceRef.current(snapshot);
          }
        } catch {
          // Progress events still arrive; this seed is best effort.
        }
      } catch (err) {
        toast.show(`${label} could not start`, { tone: "error", detail: errorText(err) });
      } finally {
        setStarting(false);
      }
    },
    [label, reset, toast],
  );

  const cancel = useCallback(() => {
    const id = taskID.current;
    if (!id) return;
    setCancelling(true);
    void WorkspaceService.cancelTask(id).catch((err) => {
      setCancelling(false);
      toast.show("Could not cancel the task", { tone: "error", detail: errorText(err) });
    });
  }, [toast]);

  return {
    task,
    starting,
    running: starting || task?.status === "running",
    cancelling,
    start,
    cancel,
    reset,
  };
}

export function TaskProgressBar({
  task,
  cancelling = false,
  onCancel,
}: {
  task: TaskProgress | null;
  cancelling?: boolean;
  onCancel?: () => void;
}) {
  if (!task) return null;

  const failed = isTaskFailed(task);
  const cancelled = isTaskCancelled(task);
  const done = isTaskSuccessful(task);
  const running = task.status === "running";
  const percent = Math.max(0, Math.min(100, Math.round(task.percent)));
  const message = failed
    ? task.error || task.message || "Failed"
    : task.message || (done ? "Completed" : running ? "Working…" : "Cancelled");

  return (
    <div className="space-y-2 rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--background-subtle)] px-3 py-2.5">
      <div className="flex items-center gap-2 text-[11.5px]">
        {failed ? (
          <AlertCircle className="h-3.5 w-3.5 shrink-0 text-[var(--danger)]" />
        ) : cancelled ? (
          <XCircle className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
        ) : done ? (
          <Check className="h-3.5 w-3.5 shrink-0 text-[var(--success)]" />
        ) : (
          <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin text-[var(--accent)]" />
        )}
        <span
          className={`min-w-0 flex-1 break-words ${failed ? "text-[var(--danger)]" : "text-[var(--foreground-soft)]"}`}
        >
          {message}
        </span>
        <span className="shrink-0 font-mono tabular-nums text-[var(--muted)]">{percent}%</span>
      </div>

      <div
        className="h-1.5 overflow-hidden rounded-full bg-[var(--border)]"
        role="progressbar"
        aria-valuenow={percent}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-label={message}
      >
        <div
          className={`h-full rounded-full transition-[width] duration-300 ${
            failed
              ? "bg-[var(--danger)]"
              : cancelled
                ? "bg-[var(--muted-faint)]"
                : "bg-[var(--accent)]"
          }`}
          style={{ width: `${percent}%` }}
        />
      </div>

      {running && onCancel && (
        <div className="flex justify-end">
          <button
            type="button"
            onClick={onCancel}
            disabled={cancelling}
            className="rounded-[var(--radius-sm)] border border-[var(--border)] px-2 py-1 text-[10.5px] font-medium text-[var(--muted)] transition-colors hover:border-[var(--danger)] hover:text-[var(--danger)] disabled:opacity-40"
          >
            {cancelling ? "Cancelling…" : "Cancel task"}
          </button>
        </div>
      )}
    </div>
  );
}
