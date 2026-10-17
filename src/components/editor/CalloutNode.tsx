import React, { useState } from "react";
import { NodeViewWrapper, NodeViewContent, type NodeViewProps } from "@tiptap/react";

const EMOJI_OPTIONS = ["💡", "📌", "⚠️", "🚨", "✅", "ℹ️", "🔥", "📝"];

const COLOR_CLASSES: Record<string, string> = {
  default: "bg-[var(--sidebar-bg)] border-[var(--border)]",
  blue: "bg-blue-50/70 border-blue-200 dark:bg-blue-950/30 dark:border-blue-800/50",
  green: "bg-emerald-50/70 border-emerald-200 dark:bg-emerald-950/30 dark:border-emerald-800/50",
  amber: "bg-amber-50/70 border-amber-200 dark:bg-amber-950/30 dark:border-amber-800/50",
  red: "bg-red-50/70 border-red-200 dark:bg-red-950/30 dark:border-red-800/50",
};

export function CalloutNode({ node, updateAttributes }: NodeViewProps) {
  const [showPicker, setShowPicker] = useState(false);
  const icon = (node.attrs.icon as string) || "💡";
  const color = (node.attrs.color as string) || "default";

  const colorClass = COLOR_CLASSES[color] || COLOR_CLASSES.default;

  return (
    <NodeViewWrapper className={`relative my-4 flex items-start gap-3 p-4 rounded-lg border ${colorClass} transition-colors`}>
      <div className="relative shrink-0 select-none">
        <button
          type="button"
          onClick={() => setShowPicker(!showPicker)}
          className="text-xl hover:scale-110 active:scale-95 transition-transform flex items-center justify-center w-8 h-8 rounded hover:bg-black/5 dark:hover:bg-white/10 cursor-pointer"
          title="Change icon"
        >
          {icon}
        </button>

        {showPicker && (
          <div className="absolute top-10 left-0 z-30 p-2 bg-[var(--card)] border border-[var(--border)] rounded-lg shadow-lg flex gap-1 items-center">
            {EMOJI_OPTIONS.map((e) => (
              <button
                key={e}
                type="button"
                className="text-lg hover:scale-125 transition-transform p-1 rounded hover:bg-black/5 dark:hover:bg-white/10 cursor-pointer"
                onClick={() => {
                  updateAttributes({ icon: e });
                  setShowPicker(false);
                }}
              >
                {e}
              </button>
            ))}
          </div>
        )}
      </div>

      <div className="flex-1 min-w-0 pt-0.5 leading-relaxed text-[var(--foreground)]">
        <NodeViewContent />
      </div>
    </NodeViewWrapper>
  );
}
