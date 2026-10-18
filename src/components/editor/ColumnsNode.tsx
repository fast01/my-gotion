import React from "react";
import { NodeViewContent, NodeViewWrapper, type NodeViewProps } from "@tiptap/react";
import type { Editor, Range } from "@tiptap/core";
import { Columns3, Plus, X } from "lucide-react";

const MIN_COLUMNS = 2;
const MAX_COLUMNS = 5;

function distributeWidths(editor: Editor, listPos: number) {
  const list = editor.state.doc.nodeAt(listPos);
  if (!list || list.type.name !== "columnList") return;
  const width = Math.round(100 / list.childCount);
  const tr = editor.state.tr;
  let offset = listPos + 1;
  for (let index = 0; index < list.childCount; index++) {
    const column = list.child(index);
    if (column.attrs.width !== width) {
      tr.setNodeMarkup(offset, undefined, { ...column.attrs, width });
    }
    offset += column.nodeSize;
  }
  if (tr.docChanged) {
    editor.view.dispatch(tr);
  }
}

export function ColumnListNode({ node, editor, getPos }: NodeViewProps) {
  const count = node.childCount;

  const addColumn = () => {
    const pos = getPos();
    if (typeof pos !== "number" || count >= MAX_COLUMNS) return;
    const columnType = editor.schema.nodes.column;
    if (!columnType) return;
    const width = Math.round(100 / (count + 1));
    const column = columnType.createAndFill({ width });
    if (!column) return;
    const tr = editor.state.tr.insert(pos + node.nodeSize - 1, column);
    editor.view.dispatch(tr);
    distributeWidths(editor, pos);
  };

  return (
    <NodeViewWrapper as="div" data-type="column-list" className="column-list">
      <NodeViewContent className="column-list-content" />
      <div className="column-list-actions" contentEditable={false}>
        <span className="column-list-count">
          <Columns3 className="h-3 w-3" />
          {count} columns
        </span>
        <button
          type="button"
          onClick={addColumn}
          disabled={count >= MAX_COLUMNS}
          className="column-add"
          title={count >= MAX_COLUMNS ? "A row supports at most 5 columns" : "Add column"}
        >
          <Plus className="h-3 w-3" />
          Add column
        </button>
      </div>
    </NodeViewWrapper>
  );
}

export function ColumnNode({ node, editor, getPos }: NodeViewProps) {
  const width = Number(node.attrs.width);

  const removeColumn = () => {
    const pos = getPos();
    if (typeof pos !== "number") return;
    const $pos = editor.state.doc.resolve(pos);
    const list = $pos.parent;
    if (list.type.name !== "columnList" || list.childCount <= MIN_COLUMNS) return;
    const listPos = $pos.before($pos.depth);
    editor.view.dispatch(editor.state.tr.delete(pos, pos + node.nodeSize));
    distributeWidths(editor, listPos);
  };

  return (
    <NodeViewWrapper
      as="div"
      data-type="column"
      className="column"
      style={{ flexGrow: Number.isFinite(width) && width > 0 ? width : 1 }}
    >
      <div className="column-actions" contentEditable={false}>
        <button type="button" onClick={removeColumn} className="column-remove" title="Remove column">
          <X className="h-3 w-3" />
        </button>
      </div>
      <NodeViewContent className="column-content" />
    </NodeViewWrapper>
  );
}

export function insertColumns(editor: Editor, range: Range, count = 2) {
  const columns = Math.min(MAX_COLUMNS, Math.max(MIN_COLUMNS, count));
  const width = Math.round(100 / columns);
  editor
    .chain()
    .focus()
    .deleteRange(range)
    .insertContent({
      type: "columnList",
      content: Array.from({ length: columns }, () => ({
        type: "column",
        attrs: { width },
        content: [{ type: "paragraph" }],
      })),
    })
    .run();
}
