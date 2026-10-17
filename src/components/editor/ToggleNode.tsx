import React from "react";
import { NodeViewWrapper, NodeViewContent, type NodeViewProps } from "@tiptap/react";
import { ChevronRight } from "lucide-react";

export function ToggleNode({ node, updateAttributes, editor }: NodeViewProps) {
  const open = node.attrs.open !== false;

  return (
    <NodeViewWrapper className="toggle-block" data-open={open ? "true" : "false"}>
      <button
        type="button"
        contentEditable={false}
        disabled={!editor.isEditable}
        onMouseDown={(e) => e.preventDefault()}
        onClick={() => updateAttributes({ open: !open })}
        className="toggle-arrow"
        title={open ? "Collapse" : "Expand"}
      >
        <ChevronRight className="h-3.5 w-3.5" />
      </button>
      <NodeViewContent className="toggle-body" />
    </NodeViewWrapper>
  );
}
