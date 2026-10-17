import React, { useState } from "react";
import { NodeViewWrapper, NodeViewContent, type NodeViewProps } from "@tiptap/react";
import { Copy, Check } from "lucide-react";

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
      console.error("Failed to copy code to clipboard:", err);
    }
  };

  return (
    <NodeViewWrapper className="relative my-4 rounded-lg border border-[var(--border)] bg-[#f8f9fa] dark:bg-[#1f2428] font-mono text-xs overflow-hidden group">
      <div className="flex items-center justify-between px-3 py-1.5 bg-[#f0f2f5] dark:bg-[#161b22] border-b border-[var(--border)] text-[var(--muted)] select-none">
        <select
          value={language}
          onChange={(e) => updateAttributes({ language: e.target.value })}
          className="bg-transparent border-none text-xs text-[var(--muted)] hover:text-[var(--foreground)] focus:outline-none cursor-pointer"
        >
          {POPULAR_LANGUAGES.map((lang) => (
            <option key={lang.value} value={lang.value} className="bg-[var(--card)] text-[var(--foreground)]">
              {lang.label}
            </option>
          ))}
        </select>

        <button
          onClick={handleCopy}
          className="flex items-center gap-1 text-[11px] hover:text-[var(--foreground)] px-2 py-0.5 rounded transition-colors cursor-pointer"
          title="Copy code"
          type="button"
        >
          {copied ? (
            <>
              <Check className="w-3.5 h-3.5 text-green-500" />
              <span className="text-green-500">Copied!</span>
            </>
          ) : (
            <>
              <Copy className="w-3.5 h-3.5" />
              <span>Copy</span>
            </>
          )}
        </button>
      </div>

      <pre className="p-4 overflow-x-auto text-sm leading-relaxed text-[var(--foreground)] font-mono">
        <NodeViewContent />
      </pre>
    </NodeViewWrapper>
  );
}
