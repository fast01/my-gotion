import React, { useEffect, useRef, useState } from "react";
import { NodeViewWrapper, type NodeViewProps } from "@tiptap/react";
import { Bookmark, Globe, Link2, X } from "lucide-react";

export interface LinkCardAttrs {
  url: string;
  title: string;
  description: string;
  icon: string;
}

export function isHttpUrl(url: unknown): url is string {
  if (typeof url !== "string") return false;
  try {
    const parsed = new URL(url);
    return parsed.protocol === "http:" || parsed.protocol === "https:";
  } catch {
    return false;
  }
}

function hostOf(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}

function LinkCard({ attrs, label }: { attrs: LinkCardAttrs; label: string }) {
  const title = attrs.title || attrs.url || "Untitled link";
  const host = hostOf(attrs.url);
  return (
    <button
      type="button"
      className="link-card"
      onClick={() => {
        if (isHttpUrl(attrs.url)) window.open(attrs.url, "_blank", "noopener,noreferrer");
      }}
      title={attrs.url}
    >
      <span className="link-card-icon">
        {attrs.icon ? <span>{attrs.icon}</span> : <Globe className="h-4 w-4" />}
      </span>
      <span className="link-card-body">
        <span className="link-card-title">{title}</span>
        <span className="link-card-host">{host}</span>
        {attrs.description && <span className="link-card-description">{attrs.description}</span>}
      </span>
      <span className="link-card-kind">{label}</span>
    </button>
  );
}

export function BookmarkNode({ node }: NodeViewProps) {
  const attrs: LinkCardAttrs = {
    url: String(node.attrs.url ?? ""),
    title: String(node.attrs.title ?? ""),
    description: String(node.attrs.description ?? ""),
    icon: String(node.attrs.icon ?? ""),
  };
  return (
    <NodeViewWrapper as="div" data-type="bookmark" className="bookmark-block" contentEditable={false}>
      <LinkCard attrs={attrs} label="Bookmark" />
    </NodeViewWrapper>
  );
}

export function EmbedNode({ node, selected }: NodeViewProps) {
  const attrs: LinkCardAttrs = {
    url: String(node.attrs.url ?? ""),
    title: String(node.attrs.title ?? ""),
    description: String(node.attrs.description ?? ""),
    icon: String(node.attrs.icon ?? ""),
  };
  const embeddable = isHttpUrl(attrs.url);
  const title = attrs.title || hostOf(attrs.url) || "Embedded page";
  return (
    <NodeViewWrapper
      as="div"
      data-type="embed"
      className={`embed-block${selected ? " is-selected" : ""}`}
      contentEditable={false}
    >
      {embeddable ? (
        <iframe
          src={attrs.url}
          title={title}
          className="embed-frame"
          sandbox="allow-scripts allow-same-origin allow-popups"
          referrerPolicy="no-referrer"
          loading="lazy"
        />
      ) : (
        <LinkCard attrs={attrs} label="Link" />
      )}
    </NodeViewWrapper>
  );
}

interface BookmarkInsertDialogProps {
  kind: "bookmark" | "embed";
  onCancel: () => void;
  onSubmit: (attrs: LinkCardAttrs) => void;
}

export function BookmarkInsertDialog({ kind, onCancel, onSubmit }: BookmarkInsertDialogProps) {
  const [url, setUrl] = useState("");
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [error, setError] = useState("");
  const urlRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    urlRef.current?.focus();
  }, []);

  const submit = () => {
    const trimmed = url.trim();
    if (!isHttpUrl(trimmed)) {
      setError("Enter a valid http(s) URL.");
      return;
    }
    onSubmit({ url: trimmed, title: title.trim(), description: description.trim(), icon: "" });
  };

  return (
    <div
      className="fixed inset-0 z-[60] flex items-center justify-center bg-black/35 p-4"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onCancel();
      }}
      onKeyDown={(event) => {
        if (event.key === "Escape") onCancel();
      }}
    >
      <div className="w-full max-w-md rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--elevated)] p-5 shadow-[var(--shadow-lg)]">
        <div className="mb-4 flex items-center justify-between">
          <div className="flex items-center gap-2 text-[14px] font-semibold text-[var(--foreground)]">
            {kind === "bookmark" ? <Bookmark className="h-4 w-4" /> : <Link2 className="h-4 w-4" />}
            {kind === "bookmark" ? "Add bookmark" : "Add embed"}
          </div>
          <button
            type="button"
            onClick={onCancel}
            className="rounded-[var(--radius-sm)] p-1 text-[var(--muted)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            aria-label="Close"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <label className="mb-1 block text-[11.5px] font-medium text-[var(--muted)]">URL</label>
        <input
          ref={urlRef}
          type="url"
          value={url}
          onChange={(event) => {
            setUrl(event.target.value);
            setError("");
          }}
          onKeyDown={(event) => {
            if (event.key === "Enter") submit();
          }}
          placeholder="https://example.com"
          className="mb-3 w-full rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2.5 py-1.5 text-[13px] text-[var(--foreground)] outline-none focus:border-[var(--accent)]"
        />

        <label className="mb-1 block text-[11.5px] font-medium text-[var(--muted)]">
          Title <span className="text-[var(--muted-faint)]">(optional)</span>
        </label>
        <input
          type="text"
          value={title}
          onChange={(event) => setTitle(event.target.value)}
          className="mb-3 w-full rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2.5 py-1.5 text-[13px] text-[var(--foreground)] outline-none focus:border-[var(--accent)]"
        />

        <label className="mb-1 block text-[11.5px] font-medium text-[var(--muted)]">
          Description <span className="text-[var(--muted-faint)]">(optional)</span>
        </label>
        <textarea
          value={description}
          onChange={(event) => setDescription(event.target.value)}
          rows={2}
          className="mb-3 w-full resize-none rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2.5 py-1.5 text-[13px] text-[var(--foreground)] outline-none focus:border-[var(--accent)]"
        />

        {error && <p className="mb-3 text-[12px] text-[var(--danger)]">{error}</p>}

        <div className="flex justify-end gap-2">
          <button
            type="button"
            onClick={onCancel}
            className="rounded-[var(--radius-sm)] border border-[var(--border)] px-3 py-1.5 text-[12.5px] text-[var(--foreground-soft)] hover:bg-[var(--sidebar-hover)]"
          >
            Cancel
          </button>
          <button
            type="button"
            onClick={submit}
            disabled={url.trim().length === 0}
            className="rounded-[var(--radius-sm)] bg-[var(--accent)] px-3 py-1.5 text-[12.5px] font-medium text-white hover:opacity-90 disabled:opacity-40"
          >
            Insert
          </button>
        </div>
      </div>
    </div>
  );
}
