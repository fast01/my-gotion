import React, { useState } from "react";
import { NodeViewWrapper, NodeViewContent, type NodeViewProps } from "@tiptap/react";
import { Copy, Check } from "lucide-react";
import { log } from "../../lib/logger";

const POPULAR_LANGUAGES = [
  { label: "Plain Text", value: "text" },
  { label: "JavaScript", value: "javascript" },
  { label: "TypeScript", value: "typescript" },
  { label: "Go", value: "go" },
  { label: "Python", value: "python" },
  { label: "JSON", value: "json" },
  { label: "HTML", value: "html" },
  { label: "CSS", value: "css" },
  { label: "Bash", value: "bash" },
  { label: "Markdown", value: "markdown" },
  { label: "SQL", value: "sql" },
  { label: "Rust", value: "rust" },
];

export function CodeBlockNode({ node, updateAttributes }: NodeViewProps) {
  const [copied, setCopied] = useState(false);
  const language = (node.attrs.language as string) || "text";

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(node.textContent);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch (err) {
      log.error("editor", "Failed to copy code to clipboard", err);
    }
  };

  return (
    <NodeViewWrapper className="group relative my-5 overflow-hidden rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--background-subtle)]">
      <div className="flex select-none items-center justify-between border-b border-[var(--border)] bg-[var(--sidebar-bg)] px-3 py-1.5">
        <select
          value={language}
          onChange={(e) => updateAttributes({ language: e.target.value })}
          className="cursor-pointer border-none bg-transparent font-mono text-[11px] text-[var(--muted)] outline-none transition-colors hover:text-[var(--foreground)]"
        >
          {POPULAR_LANGUAGES.map((lang) => (
            <option
              key={lang.value}
              value={lang.value}
              className="bg-[var(--card)] text-[var(--foreground)]"
            >
              {lang.label}
            </option>
          ))}
        </select>

        <button
          type="button"
          onClick={handleCopy}
          title="Copy code"
          className="flex items-center gap-1 rounded px-1.5 py-0.5 text-[11px] text-[var(--muted)] opacity-0 transition-all hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)] focus-visible:opacity-100 group-hover:opacity-100"
        >
          {copied ? (
            <>
              <Check className="h-3 w-3 text-[var(--success)]" />
              <span className="text-[var(--success)]">Copied</span>
            </>
          ) : (
            <>
              <Copy className="h-3 w-3" />
              <span>Copy</span>
            </>
          )}
        </button>
      </div>

      <pre className="overflow-x-auto p-4 font-mono text-[13px] leading-[1.6] text-[var(--foreground)]">
        <NodeViewContent />
      </pre>
    </NodeViewWrapper>
  );
}
