import React from "react";
import { NodeViewWrapper, type NodeViewProps } from "@tiptap/react";
import { FileText } from "lucide-react";

export function PageLinkNode({ node, extension, selected }: NodeViewProps) {
  const id = node.attrs.id as string;
  const title = (node.attrs.title as string) || "Untitled";
  const onNavigate = extension.options.onNavigate as ((id: string) => void) | undefined;

  return (
    <NodeViewWrapper
      as="span"
      data-type="page-link"
      data-id={id}
      className={`page-link${selected ? " is-selected" : ""}`}
      contentEditable={false}
      onClick={(e: React.MouseEvent) => {
        e.preventDefault();
        onNavigate?.(id);
      }}
    >
      <FileText className="page-link-icon" />
      <span className="page-link-title">{title}</span>
    </NodeViewWrapper>
  );
}
