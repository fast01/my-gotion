import React, { useEffect, useState } from "react";
import { Check, Copy, X } from "lucide-react";
import { useToast } from "../ui/Toast";

/** errorText turns a rejected mygo call into the message the backend sent. */
export function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

interface DialogShellProps {
  open: boolean;
  title: string;
  subtitle?: string;
  icon?: React.ReactNode;
  /** dismissible=false locks the dialog while a destructive task runs. */
  dismissible?: boolean;
  onClose: () => void;
  children: React.ReactNode;
}

export function DialogShell({
  open,
  title,
  subtitle,
  icon,
  dismissible = true,
  onClose,
  children,
}: DialogShellProps) {
  useEffect(() => {
    if (!open || !dismissible) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, dismissible, onClose]);

  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex select-none items-center justify-center bg-[rgba(15,15,15,0.4)] px-4 backdrop-blur-[2px]"
      onClick={() => {
        if (dismissible) onClose();
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        onClick={(event) => event.stopPropagation()}
        className="max-h-[calc(100vh-4rem)] w-full max-w-[28rem] overflow-y-auto rounded-[var(--radius-xl)] border border-[var(--border)] bg-[var(--elevated)] shadow-[var(--shadow-lg)]"
      >
        <div className="flex items-center justify-between border-b border-[var(--border)] px-4 py-3">
          <div className="flex min-w-0 items-center gap-2">
            {icon && <span className="shrink-0 text-[var(--accent)]">{icon}</span>}
            <div className="min-w-0">
              <div className="truncate text-[13px] font-semibold text-[var(--foreground)]">{title}</div>
              {subtitle && (
                <div className="truncate text-[11px] leading-tight text-[var(--muted)]">{subtitle}</div>
              )}
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            disabled={!dismissible}
            className="shrink-0 rounded-[var(--radius-sm)] p-1 text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)] disabled:opacity-40"
            aria-label="Close"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>

        {children}
      </div>
    </div>
  );
}

export function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: React.ReactNode;
}) {
  return (
    <label className="block space-y-1">
      <span className="block text-[11px] font-medium text-[var(--muted)]">{label}</span>
      {children}
      {hint && <span className="block text-[10.5px] leading-relaxed text-[var(--muted-faint)]">{hint}</span>}
    </label>
  );
}

/** ResultPath shows the path a task finished at, with a copy button. */
export function ResultPath({ label, path }: { label: string; path: string }) {
  const toast = useToast();
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    setCopied(false);
  }, [path]);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(path);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1600);
    } catch (err) {
      toast.show("Could not copy the path", { tone: "error", detail: errorText(err) });
    }
  };

  return (
    <div className="space-y-1">
      <span className="block text-[11px] font-medium text-[var(--muted)]">{label}</span>
      <div className="flex items-start gap-1.5">
        <code className="min-w-0 flex-1 select-text break-all rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1.5 font-mono text-[11px] leading-relaxed text-[var(--foreground-soft)]">
          {path}
        </code>
        <button
          type="button"
          onClick={copy}
          className="flex shrink-0 items-center gap-1 rounded-[var(--radius-sm)] border border-[var(--border)] px-2 py-1.5 text-[11px] font-medium text-[var(--foreground-soft)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--foreground)]"
          title="Copy path"
        >
          {copied ? <Check className="h-3 w-3 text-[var(--success)]" /> : <Copy className="h-3 w-3" />}
          <span>{copied ? "Copied" : "Copy"}</span>
        </button>
      </div>
    </div>
  );
}

export const INPUT_CLASS =
  "w-full rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1.5 font-mono text-[12px] outline-none transition-colors placeholder:text-[var(--muted-faint)] focus:border-[var(--accent)]";

export const PRIMARY_BUTTON_CLASS =
  "rounded-[var(--radius-sm)] bg-[var(--accent)] px-3 py-1.5 text-[11.5px] font-medium text-[var(--accent-contrast)] transition-opacity hover:opacity-90 disabled:opacity-60";

export const SECONDARY_BUTTON_CLASS =
  "rounded-[var(--radius-sm)] border border-[var(--border)] px-2.5 py-1.5 text-[11.5px] font-medium text-[var(--foreground-soft)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--foreground)] disabled:opacity-40";

export const GHOST_BUTTON_CLASS =
  "rounded-[var(--radius-sm)] px-2.5 py-1.5 text-[11.5px] text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)] disabled:opacity-40";
