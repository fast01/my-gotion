import React, { useEffect, useState } from "react";
import { NodeViewWrapper, type NodeViewProps } from "@tiptap/react";
import DOMPurify from "dompurify";
import type { Mermaid } from "mermaid";
import { AlertTriangle, Code2, Workflow } from "lucide-react";

let mermaidPromise: Promise<Mermaid> | null = null;
let renderSequence = 0;

/**
 * Mermaid is a large dependency: load it the first time a diagram is
 * actually rendered, then reuse the configured instance.
 */
function loadMermaid(): Promise<Mermaid> {
  if (!mermaidPromise) {
    mermaidPromise = import("mermaid").then((module) => {
      const mermaid = module.default;
      mermaid.initialize({
        startOnLoad: false,
        securityLevel: "strict",
        theme: "default",
        // SVG <text> labels keep the diagram intact after sanitizing with the
        // DOMPurify SVG profile (foreignObject HTML would be stripped).
        flowchart: { htmlLabels: false },
        class: { htmlLabels: false },
      });
      return mermaid;
    });
  }
  return mermaidPromise;
}

type MermaidView = "diagram" | "source";

export function MermaidNode({ node, updateAttributes, selected }: NodeViewProps) {
  const code = String(node.attrs.code ?? "");
  const caption = String(node.attrs.caption ?? "");
  const [view, setView] = useState<MermaidView>(code.trim() ? "diagram" : "source");
  const [svg, setSvg] = useState("");
  const [error, setError] = useState("");
  const [rendering, setRendering] = useState(false);

  useEffect(() => {
    if (!code.trim()) {
      setSvg("");
      setError("");
      setRendering(false);
      return;
    }
    let cancelled = false;
    setRendering(true);
    const timer = window.setTimeout(async () => {
      const id = `mermaid-diagram-${++renderSequence}`;
      try {
        const mermaid = await loadMermaid();
        const result = await mermaid.render(id, code);
        if (cancelled) return;
        setSvg(DOMPurify.sanitize(result.svg, { USE_PROFILES: { svg: true, svgFilters: true } }));
        setError("");
      } catch (err) {
        if (cancelled) return;
        // Mermaid leaves a measurement node behind when parsing fails.
        document.getElementById(id)?.remove();
        document.getElementById(`d${id}`)?.remove();
        setSvg("");
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        if (!cancelled) setRendering(false);
      }
    }, 180);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [code]);

  const showSource = view === "source";

  return (
    <NodeViewWrapper
      as="div"
      data-type="mermaid"
      className={`mermaid-block${selected ? " is-selected" : ""}`}
      contentEditable={false}
    >
      <div className="mermaid-header">
        <div className="mermaid-title">
          <Workflow className="h-3.5 w-3.5" />
          <span>Mermaid diagram</span>
          {rendering && <span className="mermaid-status">Rendering…</span>}
        </div>
        <div className="mermaid-tabs" role="tablist" aria-label="Diagram view">
          <button
            type="button"
            role="tab"
            aria-selected={!showSource}
            className={`mermaid-tab${!showSource ? " is-active" : ""}`}
            onClick={() => setView("diagram")}
          >
            <Workflow className="h-3 w-3" />
            Diagram
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={showSource}
            className={`mermaid-tab${showSource ? " is-active" : ""}`}
            onClick={() => setView("source")}
          >
            <Code2 className="h-3 w-3" />
            Source
          </button>
        </div>
      </div>

      {showSource ? (
        <textarea
          value={code}
          onChange={(event) => updateAttributes({ code: event.target.value })}
          rows={Math.min(18, Math.max(4, code.split("\n").length + 1))}
          spellCheck={false}
          placeholder={"graph TD\n  A[Start] --> B{Decision}"}
          className="mermaid-source-input"
          aria-label="Mermaid source"
        />
      ) : error ? (
        <div className="mermaid-error">
          <div className="mermaid-error-message">
            <AlertTriangle className="h-3.5 w-3.5 shrink-0" />
            <span>{error}</span>
          </div>
          <pre className="mermaid-error-source">{code}</pre>
          <button type="button" className="mermaid-error-action" onClick={() => setView("source")}>
            Fix source
          </button>
        </div>
      ) : svg ? (
        <div className="mermaid-diagram" dangerouslySetInnerHTML={{ __html: svg }} />
      ) : (
        <div className="mermaid-empty">
          {rendering ? "Rendering diagram…" : "Add diagram source to render a chart."}
        </div>
      )}

      <input
        value={caption}
        onChange={(event) => updateAttributes({ caption: event.target.value })}
        placeholder="Add a caption"
        className="mermaid-caption-input"
        aria-label="Diagram caption"
      />
    </NodeViewWrapper>
  );
}
