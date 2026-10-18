import React from "react";
import { NodeViewWrapper, type NodeViewProps } from "@tiptap/react";
import { Lock } from "lucide-react";

interface UnknownRaw {
  type?: string;
}

export function UnknownBlockNode({ node, selected }: NodeViewProps) {
  const raw = node.attrs.raw as UnknownRaw | null | undefined;
  const typeName = typeof raw?.type === "string" ? raw.type : "unknown";

  return (
    <NodeViewWrapper
      as="div"
      data-type="unknown-block"
      data-unknown-type={typeName}
      className={`unknown-block${selected ? " is-selected" : ""}`}
      contentEditable={false}
    >
      <span className="unknown-block-icon">
        <Lock className="h-3.5 w-3.5" />
      </span>
      <span className="unknown-block-body">
        <span className="unknown-block-type">{typeName}</span>
        <span className="unknown-block-note">This block was created by a newer version and is preserved as-is.</span>
      </span>
      <span className="unknown-block-badge">Read-only</span>
    </NodeViewWrapper>
  );
}
