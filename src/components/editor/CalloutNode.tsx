import React, { useState } from "react";
import { NodeViewWrapper, NodeViewContent, type NodeViewProps } from "@tiptap/react";

const EMOJI_OPTIONS = ["💡", "📌", "⚠️", "🚨", "✅", "ℹ️", "🔥", "📝"];

interface CalloutPalette {
  bg: string;
  border: string;
}

const DEFAULT_PALETTE: CalloutPalette = {
  bg: "var(--background-subtle)",
  border: "var(--border)",
};

const COLOR_STYLES: Record<string, CalloutPalette> = {
  default: DEFAULT_PALETTE,
  blue: { bg: "rgba(35,131,226,0.07)", border: "rgba(35,131,226,0.26)" },
  green: { bg: "rgba(26,158,95,0.08)", border: "rgba(26,158,95,0.26)" },
  amber: { bg: "rgba(204,139,30,0.09)", border: "rgba(204,139,30,0.28)" },
  red: { bg: "rgba(212,67,51,0.07)", border: "rgba(212,67,51,0.26)" },
};

export function CalloutNode({ node, updateAttributes }: NodeViewProps) {
  const [showPicker, setShowPicker] = useState(false);
  const icon = (node.attrs.icon as string) || "💡";
  const color = (node.attrs.color as string) || "default";
  const palette = COLOR_STYLES[color] ?? DEFAULT_PALETTE;

  return (
    <NodeViewWrapper
      className="relative my-5 flex items-start gap-3 rounded-[var(--radius-lg)] border p-4 transition-colors"
      style={{ backgroundColor: palette.bg, borderColor: palette.border }}
    >
      <div className="relative shrink-0 select-none">
        <button
          type="button"
          onClick={() => setShowPicker(!showPicker)}
          className="flex h-7 w-7 items-center justify-center rounded-[var(--radius-sm)] text-[17px] leading-none transition-transform hover:scale-105 active:scale-95"
          title="Change icon"
        >
          {icon}
        </button>

        {showPicker && (
          <>
            <div className="fixed inset-0 z-20" onClick={() => setShowPicker(false)} />
            <div className="absolute left-0 top-9 z-30 flex items-center gap-0.5 rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--elevated)] p-1.5 shadow-[var(--shadow-md)]">
              {EMOJI_OPTIONS.map((e) => (
                <button
                  key={e}
                  type="button"
                  className="rounded p-1 text-[15px] transition-transform hover:scale-110 hover:bg-black/5 dark:hover:bg-white/10"
                  onClick={() => {
                    updateAttributes({ icon: e });
                    setShowPicker(false);
                  }}
                >
                  {e}
                </button>
              ))}
            </div>
          </>
        )}
      </div>

      <div className="min-w-0 flex-1 pt-0.5 text-[var(--foreground)]">
        <NodeViewContent />
      </div>
    </NodeViewWrapper>
  );
}
