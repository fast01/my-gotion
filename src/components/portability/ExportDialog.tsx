import { useEffect, useState, type ReactNode } from "react";
import { FileArchive, FileCode2, FileDown, Package } from "lucide-react";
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

export type ExportKind = "page-markdown" | "page-html" | "subtree-zip" | "workspace-zip";
const KIND_OPTIONS: { value: ExportKind; label: string; icon: ReactNode; pageOnly: boolean }[] = [
  { value: "page-markdown", label: "Markdown", icon: <FileDown className="h-3.5 w-3.5" />, pageOnly: true },
  { value: "page-html", label: "HTML", icon: <FileCode2 className="h-3.5 w-3.5" />, pageOnly: true },
  { value: "subtree-zip", label: "Page ZIP", icon: <FileArchive className="h-3.5 w-3.5" />, pageOnly: true },
  { value: "workspace-zip", label: "Workspace ZIP", icon: <Package className="h-3.5 w-3.5" />, pageOnly: false },
];

const KIND_DESCRIPTION: Record<ExportKind, string> = {
  "page-markdown":
    "One Markdown file with the page content. Referenced images are copied to an assets/ folder next to it.",
  "page-html":
    "A single standalone HTML file with images embedded as data URIs, so it opens without the app.",
  "subtree-zip":
    "A ZIP containing Markdown files for the page and every subpage, together with the assets they use.",
  "workspace-zip":
    "A ZIP containing every page and database as Markdown, plus all referenced assets and sync settings.",
};

interface ExportDialogProps {
  open: boolean;
  initialKind: ExportKind;
  pageId: string | null;
  pageTitle: string;
  onClose: () => void;
}

export function ExportDialog({ open, initialKind, pageId, pageTitle, onClose }: ExportDialogProps) {
  const { task, running, cancelling, start, cancel, reset } = useTaskRunner("Export");
  const [kind, setKind] = useState<ExportKind>(initialKind);
  const [destDir, setDestDir] = useState("");

  useEffect(() => {
    if (!open) return;
    setKind(pageId ? initialKind : "workspace-zip");
    setDestDir("");
    reset();
  }, [open, initialKind, pageId, reset]);

  const succeeded = task ? isTaskSuccessful(task) : false;
  const canStart = !running && (kind === "workspace-zip" || Boolean(pageId));

  const handleStart = () => {
    void start(() =>
      WorkspaceService.startExport({
        kind,
        pageId: kind === "workspace-zip" ? "" : (pageId ?? ""),
        destDir: destDir.trim(),
        inlineAssets: kind === "page-html",
      }),
    );
  };

  return (
    <DialogShell
      open={open}
      title="Export"
      subtitle="Save a copy outside MyGotion"
      icon={<FileDown className="h-4 w-4" />}
      onClose={onClose}
    >
      <div className="space-y-3 px-4 py-4 text-[12px]">
        <Field label="Format">
          <div className="grid grid-cols-2 gap-1.5">
            {KIND_OPTIONS.map((option) => {
              const disabled = option.pageOnly && !pageId;
              const active = kind === option.value;
              return (
                <button
                  key={option.value}
                  type="button"
                  disabled={disabled || running}
                  aria-pressed={active}
                  onClick={() => setKind(option.value)}
                  className={`flex items-center gap-1.5 rounded-[var(--radius-sm)] border px-2 py-1.5 text-left text-[11.5px] font-medium transition-colors disabled:opacity-40 ${
                    active
                      ? "border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--foreground)]"
                      : "border-[var(--border)] text-[var(--muted)] hover:border-[var(--border-strong)] hover:text-[var(--foreground)]"
                  }`}
                >
                  {option.icon}
                  <span className="truncate">{option.label}</span>
                </button>
              );
            })}
          </div>
        </Field>

        <div className="rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--background-subtle)] px-2.5 py-2 text-[11.5px] leading-relaxed text-[var(--muted)]">
          {KIND_DESCRIPTION[kind]}
          {kind !== "workspace-zip" && pageId && (
            <>
              {" "}
              Page: <span className="text-[var(--foreground-soft)]">{pageTitle || "Untitled"}</span>
            </>
          )}
          {kind !== "workspace-zip" && !pageId && (
            <span className="block text-[var(--muted-faint)]">Open a page to export it.</span>
          )}
        </div>

        <Field
          label="Destination folder"
          hint="Absolute path, created if missing. Leave empty for the default ~/Downloads/MyGotion/<timestamp> folder."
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

        {succeeded && task?.dest && <ResultPath label="Saved to" path={task.dest} />}
      </div>

      <div className="flex items-center justify-between gap-2 border-t border-[var(--border)] px-4 py-2.5">
        <button type="button" onClick={onClose} className={GHOST_BUTTON_CLASS}>
          {succeeded ? "Close" : "Cancel"}
        </button>
        <button
          type="button"
          onClick={handleStart}
          disabled={!canStart}
          className={PRIMARY_BUTTON_CLASS}
        >
          {running ? "Exporting…" : succeeded ? "Export again" : "Start export"}
        </button>
      </div>
    </DialogShell>
  );
}
