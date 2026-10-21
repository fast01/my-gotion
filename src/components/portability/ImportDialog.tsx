import { useEffect, useRef, useState } from "react";
import { FileText, Loader2, Upload, X } from "lucide-react";
import { WorkspaceService, type MarkdownFile, type PageDoc } from "../../lib/api";
import { useToast } from "../ui/Toast";
import {
  DialogShell,
  Field,
  GHOST_BUTTON_CLASS,
  PRIMARY_BUTTON_CLASS,
  SECONDARY_BUTTON_CLASS,
  errorText,
} from "./DialogShell";

interface PickedFile extends MarkdownFile {
  size: number;
}

interface ImportDialogProps {
  open: boolean;
  parentId: string | null;
  parentTitle: string;
  onClose: () => void;
  onImported: (pages: PageDoc[]) => void;
}

export function ImportDialog({
  open,
  parentId,
  parentTitle,
  onClose,
  onImported,
}: ImportDialogProps) {
  const toast = useToast();
  const inputRef = useRef<HTMLInputElement | null>(null);
  const [files, setFiles] = useState<PickedFile[]>([]);
  const [reading, setReading] = useState(false);
  const [importing, setImporting] = useState(false);

  useEffect(() => {
    if (!open) return;
    setFiles([]);
    setReading(false);
    setImporting(false);
    if (inputRef.current) inputRef.current.value = "";
  }, [open]);

  const pickFiles = async (fileList: FileList | null) => {
    if (!fileList || fileList.length === 0) return;
    setReading(true);
    const picked: PickedFile[] = [];
    for (const file of Array.from(fileList)) {
      try {
        picked.push({ name: file.name, content: await file.text(), size: file.size });
      } catch (err) {
        toast.show(`Could not read ${file.name}`, { tone: "error", detail: errorText(err) });
      }
    }
    setReading(false);
    // Reset so choosing the same file again still fires a change event.
    if (inputRef.current) inputRef.current.value = "";
    if (picked.length > 0) setFiles((previous) => [...previous, ...picked]);
  };

  const handleImport = async () => {
    if (files.length === 0 || importing || reading) return;
    setImporting(true);
    try {
      const created = await WorkspaceService.importMarkdown(
        parentId ?? "",
        files.map(({ name, content }) => ({ name, content })),
      );
      if (created.length === 0) {
        toast.show("No pages were imported", { tone: "info" });
      } else {
        toast.show(`${created.length} page${created.length === 1 ? "" : "s"} imported`, {
          tone: "success",
        });
      }
      onImported(created);
      onClose();
    } catch (err) {
      toast.show("Could not import Markdown", { tone: "error", detail: errorText(err) });
    } finally {
      setImporting(false);
    }
  };

  return (
    <DialogShell
      open={open}
      title="Import Markdown"
      subtitle={parentId ? `New subpages of “${parentTitle || "Untitled"}”` : "New pages at the workspace root"}
      icon={<Upload className="h-4 w-4" />}
      dismissible={!importing}
      onClose={onClose}
    >
      <div className="space-y-3 px-4 py-4 text-[12px]">
        <div className="rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--background-subtle)] px-2.5 py-2 text-[11.5px] leading-relaxed text-[var(--muted)]">
          Every file becomes a new page with fresh IDs. The first H1 or the file name is used as the
          title; images keep their original links.
        </div>

        <Field label="Markdown files">
          <input
            ref={inputRef}
            type="file"
            multiple
            accept=".md,.markdown,text/markdown"
            className="hidden"
            onChange={(event) => {
              void pickFiles(event.target.files);
            }}
          />
          <button
            type="button"
            onClick={() => inputRef.current?.click()}
            disabled={reading || importing}
            className={`${SECONDARY_BUTTON_CLASS} flex w-full items-center justify-center gap-1.5 py-2`}
          >
            {reading ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Upload className="h-3.5 w-3.5" />
            )}
            <span>{reading ? "Reading files…" : "Choose Markdown files"}</span>
          </button>
        </Field>

        {files.length > 0 && (
          <div className="space-y-1">
            <span className="block text-[11px] font-medium text-[var(--muted)]">
              {files.length} file{files.length === 1 ? "" : "s"} selected
            </span>
            <ul className="max-h-44 space-y-1 overflow-y-auto">
              {files.map((file, index) => (
                <li
                  key={`${file.name}-${index}`}
                  className="flex items-center gap-2 rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1.5"
                >
                  <FileText className="h-3.5 w-3.5 shrink-0 text-[var(--muted)]" />
                  <span className="min-w-0 flex-1 truncate text-[11.5px] text-[var(--foreground-soft)]">
                    {file.name}
                  </span>
                  <span className="shrink-0 text-[10.5px] tabular-nums text-[var(--muted)]">
                    {formatSize(file.size)}
                  </span>
                  <button
                    type="button"
                    onClick={() => setFiles((previous) => previous.filter((_, i) => i !== index))}
                    disabled={importing}
                    className="shrink-0 rounded-[3px] p-0.5 text-[var(--muted-faint)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--danger)] disabled:opacity-40"
                    title="Remove"
                  >
                    <X className="h-3 w-3" />
                  </button>
                </li>
              ))}
            </ul>
          </div>
        )}
      </div>

      <div className="flex items-center justify-between gap-2 border-t border-[var(--border)] px-4 py-2.5">
        <button type="button" onClick={onClose} disabled={importing} className={GHOST_BUTTON_CLASS}>
          Cancel
        </button>
        <button
          type="button"
          onClick={() => {
            void handleImport();
          }}
          disabled={files.length === 0 || reading || importing}
          className={`${PRIMARY_BUTTON_CLASS} flex items-center gap-1.5`}
        >
          {importing && <Loader2 className="h-3 w-3 animate-spin" />}
          <span>
            {importing
              ? "Importing…"
              : files.length === 0
                ? "Import"
                : `Import ${files.length} ${files.length === 1 ? "file" : "files"}`}
          </span>
        </button>
      </div>
    </DialogShell>
  );
}

function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
