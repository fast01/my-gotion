import React from "react";
import { NodeViewWrapper, type NodeViewProps } from "@tiptap/react";
import type { Editor, Range } from "@tiptap/core";
import { FileText, Music, Video } from "lucide-react";
import { WorkspaceService } from "../../lib/api";
import { log } from "../../lib/logger";

export type MediaKind = "pdf" | "video" | "audio";

const ACCEPT_BY_KIND: Record<MediaKind, string> = {
  pdf: "application/pdf",
  video: "video/*",
  audio: "audio/*",
};

export function pickAndInsertMedia(editor: Editor, range: Range, kind: MediaKind) {
  const input = document.createElement("input");
  input.type = "file";
  input.accept = ACCEPT_BY_KIND[kind];
  input.onchange = () => {
    const file = input.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = async () => {
      const base64 = reader.result as string;
      try {
        const url = await WorkspaceService.uploadAsset(file.name, base64);
        editor
          .chain()
          .focus()
          .deleteRange(range)
          .insertContent({ type: kind, attrs: { src: url, name: file.name } })
          .run();
      } catch (err) {
        log.error("editor", "Failed to upload media", err, { kind });
      }
    };
    reader.readAsDataURL(file);
  };
  input.click();
}

export function PdfNode({ node, selected }: NodeViewProps) {
  const src = String(node.attrs.src ?? "");
  const name = String(node.attrs.name ?? "Document.pdf");
  return (
    <NodeViewWrapper
      as="div"
      data-type="pdf"
      className={`pdf-block${selected ? " is-selected" : ""}`}
      contentEditable={false}
    >
      <div className="media-header">
        <FileText className="h-3.5 w-3.5" />
        <span className="media-name">{name}</span>
      </div>
      {src ? <iframe src={src} title={name} className="pdf-frame" /> : <div className="media-missing">Missing file</div>}
    </NodeViewWrapper>
  );
}

export function VideoNode({ node, selected }: NodeViewProps) {
  const src = String(node.attrs.src ?? "");
  const name = String(node.attrs.name ?? "Video");
  return (
    <NodeViewWrapper
      as="div"
      data-type="video"
      className={`video-block${selected ? " is-selected" : ""}`}
      contentEditable={false}
    >
      <div className="media-header">
        <Video className="h-3.5 w-3.5" />
        <span className="media-name">{name}</span>
      </div>
      {src ? <video src={src} controls preload="metadata" className="media-video" /> : <div className="media-missing">Missing file</div>}
    </NodeViewWrapper>
  );
}

export function AudioNode({ node, selected }: NodeViewProps) {
  const src = String(node.attrs.src ?? "");
  const name = String(node.attrs.name ?? "Audio");
  return (
    <NodeViewWrapper
      as="div"
      data-type="audio"
      className={`audio-block${selected ? " is-selected" : ""}`}
      contentEditable={false}
    >
      <div className="media-header">
        <Music className="h-3.5 w-3.5" />
        <span className="media-name">{name}</span>
      </div>
      {src ? <audio src={src} controls preload="metadata" className="media-audio" /> : <div className="media-missing">Missing file</div>}
    </NodeViewWrapper>
  );
}
