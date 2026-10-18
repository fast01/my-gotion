import React, { useEffect, useRef, useState } from "react";
import { InputRule, type Editor, type Range } from "@tiptap/core";
import { BlockMath, InlineMath } from "@tiptap/extension-mathematics";
import { Sigma, X } from "lucide-react";
import "katex/dist/katex.min.css";

export type MathKind = "inline" | "block";

export interface MathEditRequest {
  editor: Editor;
  pos: number;
  kind: MathKind;
  latex: string;
}

let mathEditListener: ((request: MathEditRequest) => void) | null = null;

/** Lets the page editor own the formula dialog without a global store. */
export function setMathEditListener(listener: (request: MathEditRequest) => void) {
  mathEditListener = listener;
  return () => {
    if (mathEditListener === listener) mathEditListener = null;
  };
}

/**
 * `$latex$` becomes an inline node. The pattern ends at the caret, so typing
 * the closing dollar converts the expression just before it.
 */
const inlineMathInputRule = new InputRule({
  find: /\$([^$\n]+)\$$/,
  handler: ({ state, range, match }) => {
    const latex = match[1];
    if (!latex) return;
    const { tr } = state;
    const mathType = state.schema.nodes.inlineMath;
    if (!mathType) return;
    tr.replaceWith(range.from, range.to, mathType.create({ latex }));
  },
});

/** `$$latex$$` at the start of an empty paragraph becomes a block node. */
const blockMathInputRule = new InputRule({
  find: /^\$\$([^$\n]+)\$\$$/,
  handler: ({ state, range, match }) => {
    const latex = match[1];
    if (!latex) return;
    const { tr } = state;
    const $from = state.doc.resolve(range.from);
    if ($from.depth === 0 || !$from.parent.isTextblock) return;
    const start = $from.before();
    const end = $from.after();
    const mathType = state.schema.nodes.blockMath;
    if (!mathType) return;
    tr.replaceWith(start, end, mathType.create({ latex }));
  },
});

/**
 * The stock extension ships `$$..$$` for inline math and `$$$..$$$` for block
 * math. The app uses the conventional `$..$` / `$$..$$`, so both nodes replace
 * the input rules while keeping the package node views and commands.
 */
export const InlineMathNode = InlineMath.extend({
  addInputRules() {
    return [inlineMathInputRule];
  },
});

export const BlockMathNode = BlockMath.extend({
  addInputRules() {
    return [blockMathInputRule];
  },
});

interface InsertMathOptions {
  editor: Editor;
  range: Range;
  kind: MathKind;
}

/** Replaces the slash query with an empty math node and opens its editor. */
export function insertMath({ editor, range, kind }: InsertMathOptions) {
  editor.chain().focus().deleteRange(range).run();
  const { $from } = editor.state.selection;
  if (kind === "inline") {
    const pos = $from.pos;
    editor.chain().focus().insertContentAt(pos, { type: "inlineMath", attrs: { latex: "" } }).run();
    mathEditListener?.({ editor, pos, kind, latex: "" });
    return;
  }

  const paragraphStart = $from.before();
  const paragraphEnd = $from.after();
  const replaceParagraph = $from.parent.content.size === 0;
  let pos = -1;
  editor
    .chain()
    .focus()
    .command(({ tr, state }) => {
      const mathType = state.schema.nodes.blockMath;
      const paragraphType = state.schema.nodes.paragraph;
      if (!mathType || !paragraphType) return false;
      const math = mathType.create({ latex: "" });
      const paragraph = paragraphType.create();
      pos = replaceParagraph ? paragraphStart : paragraphEnd;
      if (replaceParagraph) tr.replaceWith(paragraphStart, paragraphEnd, [math, paragraph]);
      else tr.insert(paragraphEnd, [math, paragraph]);
      return true;
    })
    .run();
  if (pos < 0) return;
  mathEditListener?.({ editor, pos, kind, latex: "" });
}

interface MathEditDialogProps {
  kind: MathKind;
  initialLatex: string;
  onCancel: () => void;
  onSubmit: (latex: string) => void;
}

export function MathEditDialog({ kind, initialLatex, onCancel, onSubmit }: MathEditDialogProps) {
  const [latex, setLatex] = useState(initialLatex);
  const inputRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    const input = inputRef.current;
    if (!input) return;
    input.focus();
    input.setSelectionRange(input.value.length, input.value.length);
  }, []);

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
            <Sigma className="h-4 w-4" />
            {kind === "inline" ? "Inline formula" : "Formula block"}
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

        <label className="mb-1 block text-[11.5px] font-medium text-[var(--muted)]">LaTeX</label>
        <textarea
          ref={inputRef}
          value={latex}
          onChange={(event) => setLatex(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
              event.preventDefault();
              onSubmit(latex);
            }
          }}
          rows={3}
          spellCheck={false}
          placeholder="E = mc^2"
          className="mb-1 w-full resize-none rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2.5 py-1.5 font-mono text-[13px] text-[var(--foreground)] outline-none focus:border-[var(--accent)]"
        />
        <p className="mb-4 text-[11.5px] text-[var(--muted-faint)]">
          Type <code>$…$</code> inline or <code>$$…$$</code> at the start of a line for a block.
        </p>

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
            onClick={() => onSubmit(latex)}
            disabled={latex.trim().length === 0}
            className="rounded-[var(--radius-sm)] bg-[var(--accent)] px-3 py-1.5 text-[12.5px] font-medium text-white hover:opacity-90 disabled:opacity-40"
          >
            Done
          </button>
        </div>
      </div>
    </div>
  );
}
