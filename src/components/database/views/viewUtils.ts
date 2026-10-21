import type { ColumnDef, DatabaseRow, DatabaseView, SelectOption } from "../../../lib/api";

/** ViewRendererProps is the shared contract every advanced renderer receives. */
export interface ViewRendererProps {
  view: DatabaseView;
  /** The active view's filtered and sorted rows, already resolved by TanStack. */
  rows: DatabaseRow[];
  /** Every row in the database, before the view's search and filters. */
  totalRowCount: number;
  columns: ColumnDef[];
  onOpenRow: (rowId: string) => void;
  onUpdateView: (patch: Partial<DatabaseView>) => void;
  onMoveRow: (row: DatabaseRow, columnId: string, value: unknown) => void;
  onReorderRow: (rowId: string, sortOrder: number) => void;
  onCreateRow: (properties: Record<string, unknown>) => void;
}

/** parseRowProperties reads a row's property map, tolerating both shapes. */
export function parseRowProperties(row: DatabaseRow): Record<string, unknown> {
  try {
    if (typeof row.properties === "string") {
      return JSON.parse(row.properties) as Record<string, unknown>;
    }
    if (row.properties && typeof row.properties === "object") {
      return row.properties as Record<string, unknown>;
    }
  } catch {
    // A malformed row must not take the whole view down.
  }
  return {};
}

/** selectOptionFor resolves a stored option id (or legacy name) to its option. */
export function selectOptionFor(column: ColumnDef, value: unknown): SelectOption | undefined {
  if (value == null) return undefined;
  return (column.options ?? []).find(
    (option) => option.id === value || option.name === value,
  );
}

const DATE_KEY = /^(\d{4})-(\d{2})-(\d{2})$/;

/** parseDateKey splits YYYY-MM-DD into components; it never uses UTC parsing. */
export function parseDateKey(value: unknown): { year: number; month: number; day: number } | null {
  if (typeof value !== "string") return null;
  const match = DATE_KEY.exec(value.trim().slice(0, 10));
  if (!match) return null;
  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  if (!Number.isInteger(year) || month < 1 || month > 12 || day < 1 || day > 31) return null;
  // Round-trip through a local date to reject values like 2026-02-31.
  const probe = new Date(year, month - 1, day);
  if (
    probe.getFullYear() !== year ||
    probe.getMonth() !== month - 1 ||
    probe.getDate() !== day
  ) {
    return null;
  }
  return { year, month, day };
}

/** dateKeyOf normalizes an arbitrary property value to its YYYY-MM-DD key. */
export function dateKeyOf(value: unknown): string | null {
  const parts = parseDateKey(value);
  if (!parts) return null;
  return formatDateKey(parts.year, parts.month, parts.day);
}

/** formatDateKey writes a local YYYY-MM-DD string without any timezone shift. */
export function formatDateKey(year: number, month: number, day: number): string {
  return `${String(year).padStart(4, "0")}-${String(month).padStart(2, "0")}-${String(day).padStart(2, "0")}`;
}

/** localDateKey reads a Date's local components, avoiding toISOString's UTC shift. */
export function localDateKey(date: Date): string {
  return formatDateKey(date.getFullYear(), date.getMonth() + 1, date.getDate());
}

const MONTH_FORMATTER = new Intl.DateTimeFormat(undefined, { month: "long", year: "numeric" });
const DAY_FORMATTER = new Intl.DateTimeFormat(undefined, {
  month: "short",
  day: "numeric",
  year: "numeric",
});

export function formatMonthLabel(year: number, monthIndex: number): string {
  return MONTH_FORMATTER.format(new Date(year, monthIndex, 1));
}

/** formatDateValue renders a stored date in the user's locale. */
export function formatDateValue(value: unknown): string {
  const parts = parseDateKey(value);
  if (!parts) return value != null ? String(value) : "";
  return DAY_FORMATTER.format(new Date(parts.year, parts.month - 1, parts.day));
}

/** propertyText renders a property value for read-only badges. */
export function propertyText(column: ColumnDef, value: unknown): string {
  if (value == null || value === "") return "";
  if (column.type === "select") {
    return selectOptionFor(column, value)?.name ?? String(value);
  }
  if (column.type === "date") return formatDateValue(value);
  if (column.type === "checkbox") return value ? "Checked" : "Unchecked";
  return String(value);
}

export const OPTION_DOT_COLORS: Record<string, string> = {
  blue: "#2383e2",
  green: "#1a9e5f",
  amber: "#cc8b1e",
  red: "#d44333",
  purple: "#8b5cf6",
  default: "#8a8782",
};

const CARD_GRADIENTS = [
  "linear-gradient(135deg, color-mix(in srgb, var(--accent) 20%, var(--background)) 0%, var(--accent-soft) 100%)",
  "linear-gradient(135deg, color-mix(in srgb, var(--success) 20%, var(--background)) 0%, var(--background-subtle) 100%)",
  "linear-gradient(135deg, color-mix(in srgb, var(--warning) 22%, var(--background)) 0%, var(--background-subtle) 100%)",
  "linear-gradient(135deg, color-mix(in srgb, var(--danger) 18%, var(--background)) 0%, var(--background-subtle) 100%)",
  "linear-gradient(135deg, color-mix(in srgb, var(--muted) 18%, var(--background)) 0%, var(--background-subtle) 100%)",
];

/** coverGradient turns a stable seed into one of the token-based gradients. */
export function coverGradient(seed: string): string {
  let hash = 0;
  for (let i = 0; i < seed.length; i += 1) {
    hash = (hash * 31 + seed.charCodeAt(i)) | 0;
  }
  const index = Math.abs(hash) % CARD_GRADIENTS.length;
  return CARD_GRADIENTS[index] ?? CARD_GRADIENTS[0]!;
}

const IMAGE_URL = /^(https?:\/\/|\/|data:image\/|blob:)/i;

/** coverImageUrl accepts asset and http URLs; anything else falls back to a gradient. */
export function coverImageUrl(value: unknown): string | null {
  if (typeof value !== "string") return null;
  const trimmed = value.trim();
  if (!trimmed || !IMAGE_URL.test(trimmed)) return null;
  return trimmed;
}

/** badgeColumns resolves the up-to-three properties a card may show. */
export function badgeColumns(view: DatabaseView, columns: ColumnDef[]): ColumnDef[] {
  const configured = (view.visibleColumns ?? [])
    .map((columnId) => columns.find((column) => column.id === columnId))
    .filter((column): column is ColumnDef => Boolean(column));
  if (configured.length > 0) return configured.slice(0, 3);
  return columns.slice(0, 3);
}

/**
 * fractionalSortOrder picks a sort order between two neighbours. Missing
 * neighbours get a wide gap so the value stays clearly before or after.
 */
export function fractionalSortOrder(
  previous: number | undefined,
  next: number | undefined,
): number {
  if (previous == null && next == null) return 0;
  if (previous == null) return (next as number) - 1_000_000;
  if (next == null) return previous + 1_000_000;
  if (previous === next) return previous + 0.5;
  return (previous + next) / 2;
}
