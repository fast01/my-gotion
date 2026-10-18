import { getSchema, type Extensions } from "@tiptap/core";

/**
 * Bumped whenever the persisted block schema changes. Pages written by a newer
 * client keep their unknown blocks verbatim; we never downgrade their data.
 */
export const CURRENT_SCHEMA_VERSION = 2;

export interface KnownSchemaTypes {
  nodes: Set<string>;
  marks: Set<string>;
}

interface JsonNode {
  type?: string;
  attrs?: Record<string, unknown>;
  content?: unknown[];
  marks?: Array<{ type?: string } & Record<string, unknown>>;
  text?: string;
  [key: string]: unknown;
}

const TEXT_BLOCK_TYPES: Record<string, true> = {
  paragraph: true,
  heading: true,
  toggleSummary: true,
  codeBlock: true,
};

export function schemaTypesFromExtensions(extensions: Extensions): KnownSchemaTypes {
  const schema = getSchema(extensions);
  return {
    nodes: new Set(Object.keys(schema.nodes)),
    marks: new Set(Object.keys(schema.marks)),
  };
}

function normalizeKnownTypes(knownTypes: KnownSchemaTypes | Set<string>): KnownSchemaTypes {
  if (knownTypes instanceof Set) {
    return { nodes: knownTypes, marks: new Set() };
  }
  return knownTypes;
}

function textOf(node: JsonNode): string {
  if (typeof node.text === "string") return node.text;
  if (!Array.isArray(node.content)) return "";
  return node.content
    .map((child) => (child && typeof child === "object" ? textOf(child as JsonNode) : ""))
    .join("");
}

function protectNode(node: unknown, types: KnownSchemaTypes, inline: boolean): unknown {
  if (!node || typeof node !== "object" || Array.isArray(node)) return node;
  const original = node as JsonNode;
  const type = original.type;

  if (type === "text") {
    const marks = Array.isArray(original.marks)
      ? original.marks.filter((mark) => mark && typeof mark.type === "string" && types.marks.has(mark.type))
      : undefined;
    return marks && marks.length > 0 ? { ...original, marks } : { ...original, marks: undefined };
  }

  if (typeof type !== "string" || !types.nodes.has(type)) {
    if (inline) {
      // Unknown inline nodes degrade to their plain text; there is no room for
      // a block placeholder inside a paragraph or heading.
      const text = textOf(original);
      return text ? { type: "text", text } : null;
    }
    // Keep the original node untouched so `restoreUnknown` can put it back.
    return { type: "unknownBlock", attrs: { raw: original } };
  }

  if (!Array.isArray(original.content)) return { ...original };

  const inlineChildren = TEXT_BLOCK_TYPES[type] === true;
  const content: unknown[] = [];
  for (const child of original.content) {
    const protectedChild = protectNode(child, types, inlineChildren);
    if (protectedChild != null) content.push(protectedChild);
  }
  return { ...original, content };
}

/**
 * Replaces every block node whose type is not part of the current schema with
 * a read-only `unknownBlock` placeholder holding the original JSON in
 * `attrs.raw`. Unknown marks are dropped (their text survives as plain text).
 */
export function protectUnknown(json: unknown, knownTypes: KnownSchemaTypes | Set<string>): unknown {
  if (!json || typeof json !== "object") return json;
  const types = normalizeKnownTypes(knownTypes);
  if (Array.isArray(json)) return json.map((node) => protectNode(node, types, false));
  return protectNode(json, types, false);
}

/**
 * Reverses `protectUnknown`: each placeholder is replaced with the exact node
 * captured on load, so an older client never drops a newer block on save.
 */
export function restoreUnknown(json: unknown): unknown {
  if (!json || typeof json !== "object") return json;
  if (Array.isArray(json)) {
    return json
      .map((node) => restoreUnknown(node))
      .filter((node): node is unknown => node != null);
  }
  const node = json as JsonNode;
  if (node.type === "unknownBlock") {
    const raw = node.attrs?.raw;
    return raw && typeof raw === "object" ? raw : null;
  }
  if (!Array.isArray(node.content)) return { ...node };
  const content: unknown[] = [];
  for (const child of node.content) {
    const restored = restoreUnknown(child);
    if (restored != null) content.push(restored);
  }
  return { ...node, content };
}
