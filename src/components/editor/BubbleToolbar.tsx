import React, { useEffect, useRef, useState } from "react";
import type { Editor } from "@tiptap/react";
import { BubbleMenu } from "@tiptap/react/menus";
import { TextSelection } from "@tiptap/pm/state";
import { CellSelection } from "@tiptap/pm/tables";
import { Bold, Italic, Underline, Strikethrough, Code, Link as LinkIcon, Highlighter, Check, X } from "lucide-react";

const ALLOWED_URL = /^(https?|mailto):/i;
const HAS_SCHEME = /^[a-z][a-z0-9+.-]*:/i;

/** Normalizes user input to an http/https/mailto URL, or null when it isn't one. */
export function normalizeLinkUrl(input: string): string | null {
  const raw = input.trim();
  if (!raw) return null;
  const url = HAS_SCHEME.test(raw) ? raw : `https://${raw}`;
  return ALLOWED_URL.test(url) ? url : null;
}

const buttonClass = (active: boolean) =>
  `flex h-7 w-7 items-center justify-center rounded-[var(--radius-sm)] transition-colors ${
    active
      ? "bg-[var(--accent-soft)] text-[var(--accent)]"
      : "text-[var(--foreground-soft)] hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
  }`;

const menuClass =
  "flex items-center gap-0.5 rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--elevated)] p-1 shadow-[var(--shadow-md)]";

export function BubbleToolbar({ editor }: { editor: Editor }) {
  const [linkOpen, setLinkOpen] = useState(false);
  const [url, setUrl] = useState("");
  const [error, setError] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (linkOpen) inputRef.current?.focus();
  }, [linkOpen]);

  const openLink = () => {
    setUrl((editor.getAttributes("link").href as string | undefined) ?? "");
    setError(false);
    setLinkOpen(true);
  };

  const closeLink = () => {
    setLinkOpen(false);
    editor.chain().focus().run();
  };

  const applyLink = () => {
    if (url.trim() === "") {
      editor.chain().focus().extendMarkRange("link").unsetLink().run();
      setLinkOpen(false);
      return;
    }
    const href = normalizeLinkUrl(url);
    if (!href) {
      setError(true);
      return;
    }
    editor.chain().focus().extendMarkRange("link").setLink({ href }).run();
    setLinkOpen(false);
  };

  const marks: Array<{
    name: string;
    title: string;
    icon: React.ComponentType<{ className?: string }>;
    run: () => void;
  }> = [
    { name: "bold", title: "Bold (Mod+B)", icon: Bold, run: () => editor.chain().focus().toggleBold().run() },
    { name: "italic", title: "Italic (Mod+I)", icon: Italic, run: () => editor.chain().focus().toggleItalic().run() },
    {
      name: "underline",
      title: "Underline (Mod+U)",
      icon: Underline,
      run: () => editor.chain().focus().toggleUnderline().run(),
    },
    {
      name: "strike",
      title: "Strikethrough (Mod+Shift+S)",
      icon: Strikethrough,
      run: () => editor.chain().focus().toggleStrike().run(),
    },
    { name: "code", title: "Code (Mod+E)", icon: Code, run: () => editor.chain().focus().toggleCode().run() },
  ];

  return (
    <BubbleMenu
      editor={editor}
      pluginKey="textBubbleMenu"
      options={{ placement: "top", offset: 8 }}
      shouldShow={({ editor: e, state }) => {
        const { selection } = state;
        return (
          e.isEditable &&
          selection instanceof TextSelection &&
          !selection.empty &&
          !(selection instanceof CellSelection) &&
          !e.isActive("codeBlock")
        );
      }}
      onMouseDown={(e) => {
        // Keep the editor selection while clicking toolbar buttons (inputs still need focus).
        if (!(e.target instanceof HTMLInputElement)) e.preventDefault();
      }}
      className={menuClass}
    >
      {linkOpen ? (
        <form
          className="flex items-center gap-1 px-1"
          onSubmit={(e) => {
            e.preventDefault();
            applyLink();
          }}
        >
          <input
            ref={inputRef}
            value={url}
            onChange={(e) => {
              setUrl(e.target.value);
              setError(false);
            }}
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                e.preventDefault();
                closeLink();
              }
            }}
            placeholder="Paste a link (https://, mailto:)"
            spellCheck={false}
            className={`h-7 w-60 rounded-[var(--radius-sm)] border bg-[var(--background)] px-2 text-[12.5px] text-[var(--foreground)] outline-none placeholder:text-[var(--muted-faint)] focus:border-[var(--accent)] ${
              error ? "border-[var(--danger)]" : "border-[var(--border)]"
            }`}
          />
          <button type="submit" title="Apply link" className={buttonClass(false)}>
            <Check className="h-3.5 w-3.5" />
          </button>
          <button type="button" title="Cancel" onClick={closeLink} className={buttonClass(false)}>
            <X className="h-3.5 w-3.5" />
          </button>
        </form>
      ) : (
        <>
          {marks.map(({ name, title, icon: Icon, run }) => (
            <button key={name} type="button" title={title} onClick={run} className={buttonClass(editor.isActive(name))}>
              <Icon className="h-3.5 w-3.5" />
            </button>
          ))}
          <span className="mx-0.5 h-4 w-px bg-[var(--border)]" />
          <button type="button" title="Link" onClick={openLink} className={buttonClass(editor.isActive("link"))}>
            <LinkIcon className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            title="Highlight"
            onClick={() => editor.chain().focus().toggleHighlight().run()}
            className={buttonClass(editor.isActive("highlight"))}
          >
            <Highlighter className="h-3.5 w-3.5" />
          </button>
        </>
      )}
    </BubbleMenu>
  );
}
