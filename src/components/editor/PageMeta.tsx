import React, { useState } from "react";
import { Image, Smile, X } from "lucide-react";

const ICONS = [
  "📝", "📄", "📚", "💡", "🔥", "✅", "🎯", "🚀", "🧠", "📊",
  "🗂️", "⚙️", "🌱", "🎨", "🧩", "🔖", "📌", "🍀", "☕", "🌙",
];

const COVERS = [
  "linear-gradient(135deg, #667eea 0%, #764ba2 100%)",
  "linear-gradient(135deg, #f093fb 0%, #f5576c 100%)",
  "linear-gradient(135deg, #4facfe 0%, #00f2fe 100%)",
  "linear-gradient(135deg, #43e97b 0%, #38f9d7 100%)",
  "linear-gradient(135deg, #fa709a 0%, #fee140 100%)",
  "linear-gradient(135deg, #30cfd0 0%, #330867 100%)",
  "linear-gradient(135deg, #a8edea 0%, #fed6e3 100%)",
  "linear-gradient(135deg, #ff9a9e 0%, #fecfef 100%)",
];

interface PageMetaProps {
  icon?: string;
  cover?: string;
  onChange: (icon: string, cover: string) => void;
}

/** PageCover renders the banner and its edit controls. */
export function PageCover({ icon, cover, onChange }: PageMetaProps) {
  const [open, setOpen] = useState(false);

  if (!cover) {
    return (
      <div className="group/cover mb-1 flex h-6 items-center">
        <button
          type="button"
          onClick={() => setOpen(true)}
          className="flex items-center gap-1 rounded-[var(--radius-sm)] px-1.5 py-0.5 text-[11px] text-[var(--muted-faint)] opacity-0 transition-opacity hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)] group-hover/cover:opacity-100"
        >
          <Image className="h-3 w-3" />
          Add cover
        </button>
        {open && (
          <CoverPopover
            value={cover}
            onChange={(next) => {
              onChange(icon ?? "", next);
              setOpen(false);
            }}
            onClose={() => setOpen(false)}
          />
        )}
      </div>
    );
  }

  return (
    <div className="group/cover relative mb-4">
      <div
        className="h-36 w-full rounded-[var(--radius-lg)]"
        style={{ background: cover }}
        role="img"
        aria-label="Page cover"
      />
      <div className="absolute right-2 top-2 flex items-center gap-1 rounded-[var(--radius-md)] bg-[var(--background)]/90 p-0.5 opacity-0 shadow-[var(--shadow-sm)] backdrop-blur transition-opacity group-hover/cover:opacity-100">
        <button
          type="button"
          onClick={() => setOpen(true)}
          className="rounded-[var(--radius-sm)] px-1.5 py-1 text-[11px] text-[var(--muted)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
        >
          Change cover
        </button>
        <button
          type="button"
          onClick={() => onChange(icon ?? "", "")}
          title="Remove cover"
          className="rounded-[var(--radius-sm)] p-1 text-[var(--muted)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--danger)]"
        >
          <X className="h-3 w-3" />
        </button>
      </div>
      {open && (
        <CoverPopover
          value={cover}
          onChange={(next) => {
            onChange(icon ?? "", next);
            setOpen(false);
          }}
          onClose={() => setOpen(false)}
        />
      )}
    </div>
  );
}

function CoverPopover({
  value,
  onChange,
  onClose,
}: {
  value?: string;
  onChange: (next: string) => void;
  onClose: () => void;
}) {
  return (
    <>
      <div className="fixed inset-0 z-30" onClick={onClose} />
      <div className="absolute left-0 top-7 z-40 w-64 rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--elevated)] p-2.5 shadow-[var(--shadow-lg)]">
        <div className="mb-1.5 text-[10.5px] font-semibold uppercase tracking-[0.06em] text-[var(--muted)]">
          Gradient
        </div>
        <div className="grid grid-cols-4 gap-1.5">
          {COVERS.map((c) => (
            <button
              key={c}
              type="button"
              onClick={() => onChange(c)}
              className={`h-9 rounded-[var(--radius-sm)] ring-offset-1 transition-shadow hover:ring-2 hover:ring-[var(--accent)] ${
                value === c ? "ring-2 ring-[var(--accent)]" : ""
              }`}
              style={{ background: c }}
              aria-label="Set cover"
            />
          ))}
        </div>
      </div>
    </>
  );
}

/** PageIconPicker renders the page emoji, or an "Add icon" affordance when empty. */
export function PageIconPicker({ icon, cover, onChange }: PageMetaProps) {
  const [open, setOpen] = useState(false);

  return (
    <div className="relative shrink-0 pt-1">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        title={icon ? "Change icon" : "Add icon"}
        className={`flex h-8 w-8 items-center justify-center rounded-[var(--radius-sm)] transition-colors hover:bg-[var(--sidebar-hover)] ${
          icon ? "text-[24px] leading-none" : "text-[var(--muted-faint)]"
        }`}
      >
        {icon || <Smile className="h-4 w-4 opacity-0 transition-opacity group-hover/page:opacity-100" />}
      </button>

      {open && (
        <>
          <div className="fixed inset-0 z-30" onClick={() => setOpen(false)} />
          <div className="absolute left-0 top-9 z-40 w-56 rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--elevated)] p-2 shadow-[var(--shadow-lg)]">
            <div className="grid grid-cols-8 gap-0.5">
              {ICONS.map((e) => (
                <button
                  key={e}
                  type="button"
                  onClick={() => {
                    onChange(e, cover ?? "");
                    setOpen(false);
                  }}
                  className="flex h-6 w-6 items-center justify-center rounded-[3px] text-[16px] leading-none transition-colors hover:bg-[var(--sidebar-hover)]"
                >
                  {e}
                </button>
              ))}
            </div>
            {icon && (
              <button
                type="button"
                onClick={() => {
                  onChange("", cover ?? "");
                  setOpen(false);
                }}
                className="mt-1 flex w-full items-center gap-1 rounded-[var(--radius-sm)] px-1.5 py-1 text-[11px] text-[var(--muted)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--danger)]"
              >
                <X className="h-3 w-3" /> Remove icon
              </button>
            )}
          </div>
        </>
      )}
    </div>
  );
}
