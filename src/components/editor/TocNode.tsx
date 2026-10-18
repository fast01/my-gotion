import React, { useEffect, useState } from "react";
import { ListTree } from "lucide-react";
import { NodeViewWrapper, type NodeViewProps } from "@tiptap/react";
import type { Node as PMNode } from "@tiptap/pm/model";

interface HeadingEntry {
  level: number;
  text: string;
  id: string;
  pos: number;
}

function headingAnchor(text: string, index: number): string {
  const slug = text
    .toLowerCase()
    .trim()
    .replace(/[^\p{L}\p{N}]+/gu, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 48);
  return `${slug || "section"}-${index}`;
}

function collectHeadings(doc: PMNode): HeadingEntry[] {
  const headings: HeadingEntry[] = [];
  doc.descendants((node, pos) => {
    if (node.type.name !== "heading") return;
    const level = Number(node.attrs.level ?? 1);
    if (level < 1 || level > 3) return;
    headings.push({
      level,
      text: node.textContent || "Untitled heading",
      id: typeof node.attrs.id === "string" ? node.attrs.id : "",
      pos,
    });
  });
  return headings;
}

export function TocNode({ editor }: NodeViewProps) {
  const [headings, setHeadings] = useState<HeadingEntry[]>([]);

  useEffect(() => {
    const sync = () => {
      const next = collectHeadings(editor.state.doc);
      next.forEach((heading, index) => {
        const dom = editor.view.nodeDOM(heading.pos);
        if (dom instanceof HTMLElement && !dom.id) {
          dom.id = heading.id || headingAnchor(heading.text, index);
        }
      });
      setHeadings(next);
    };
    sync();
    editor.on("update", sync);
    return () => {
      editor.off("update", sync);
    };
  }, [editor]);

  const jump = (heading: HeadingEntry) => {
    const byId = heading.id ? document.getElementById(heading.id) : null;
    const fallback = editor.view.nodeDOM(heading.pos);
    const target = byId ?? (fallback instanceof HTMLElement ? fallback : null);
    target?.scrollIntoView({ behavior: "smooth", block: "start" });
  };

  return (
    <NodeViewWrapper
      as="nav"
      data-type="table-of-contents"
      className="toc-block"
      contentEditable={false}
    >
      <div className="toc-header">
        <ListTree className="h-3.5 w-3.5" />
        <span>Table of contents</span>
      </div>
      {headings.length === 0 ? (
        <p className="toc-empty">Add headings to build a table of contents.</p>
      ) : (
        <ul className="toc-list">
          {headings.map((heading, index) => (
            <li key={`${heading.id || heading.pos}-${index}`} className={`toc-item toc-level-${heading.level}`}>
              <button type="button" className="toc-link" onClick={() => jump(heading)}>
                {heading.text}
              </button>
            </li>
          ))}
        </ul>
      )}
    </NodeViewWrapper>
  );
}
