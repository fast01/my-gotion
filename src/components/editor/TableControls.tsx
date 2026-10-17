import React from "react";
import type { Editor } from "@tiptap/react";
import { BubbleMenu } from "@tiptap/react/menus";
import { CellSelection } from "@tiptap/pm/tables";

function activeTableElement(editor: Editor): HTMLElement | null {
  const { $from } = editor.state.selection;
  for (let d = $from.depth; d > 0; d--) {
    if ($from.node(d).type.name === "table") {
      const dom = editor.view.nodeDOM($from.before(d));
      return dom instanceof HTMLElement ? dom : null;
    }
  }
  return null;
}

const buttonClass =
  "h-7 whitespace-nowrap rounded-[var(--radius-sm)] px-2 text-[11.5px] font-medium text-[var(--foreground-soft)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]";

const dangerClass =
  "h-7 whitespace-nowrap rounded-[var(--radius-sm)] px-2 text-[11.5px] font-medium text-[var(--danger)] transition-colors hover:bg-[var(--sidebar-hover)]";

/** Row/column add and delete controls floating above the table that holds the caret. */
export function TableControls({ editor }: { editor: Editor }) {
  const run = (fn: (chain: ReturnType<Editor["chain"]>) => ReturnType<Editor["chain"]>) => () =>
    fn(editor.chain().focus()).run();

  return (
    <BubbleMenu
      editor={editor}
      pluginKey="tableControls"
      options={{ placement: "top-start", offset: 6 }}
      getReferencedVirtualElement={() => {
        const el = activeTableElement(editor);
        return el ? { getBoundingClientRect: () => el.getBoundingClientRect(), contextElement: el } : null;
      }}
      shouldShow={({ editor: e, state }) =>
        e.isEditable && e.isActive("table") && (state.selection.empty || state.selection instanceof CellSelection)
      }
      onMouseDown={(e) => e.preventDefault()}
      className="flex items-center gap-0.5 rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--elevated)] p-1 shadow-[var(--shadow-md)]"
    >
      <button type="button" className={buttonClass} onClick={run((c) => c.addRowBefore())}>
        Row above
      </button>
      <button type="button" className={buttonClass} onClick={run((c) => c.addRowAfter())}>
        Row below
      </button>
      <button type="button" className={dangerClass} onClick={run((c) => c.deleteRow())}>
        Delete row
      </button>
      <span className="mx-0.5 h-4 w-px bg-[var(--border)]" />
      <button type="button" className={buttonClass} onClick={run((c) => c.addColumnBefore())}>
        Col left
      </button>
      <button type="button" className={buttonClass} onClick={run((c) => c.addColumnAfter())}>
        Col right
      </button>
      <button type="button" className={dangerClass} onClick={run((c) => c.deleteColumn())}>
        Delete col
      </button>
      <span className="mx-0.5 h-4 w-px bg-[var(--border)]" />
      <button type="button" className={buttonClass} onClick={run((c) => c.toggleHeaderRow())}>
        Header row
      </button>
      <button type="button" className={dangerClass} onClick={run((c) => c.deleteTable())}>
        Delete table
      </button>
    </BubbleMenu>
  );
}
