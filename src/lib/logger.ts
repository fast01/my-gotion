import { LogService } from "../mygo";

type Level = "debug" | "info" | "warn" | "error";
type Fields = Record<string, unknown>;

function stringify(value: unknown): string {
  if (value instanceof Error) {
    return `${value.name}: ${value.message}${value.stack ? `\n${value.stack}` : ""}`;
  }
  if (typeof value === "string") return value;
  try {
    return JSON.stringify(value) ?? String(value);
  } catch {
    return String(value);
  }
}

function toFields(error: unknown, fields?: Fields): Record<string, string> | undefined {
  const merged: Record<string, string> = {};
  for (const [key, value] of Object.entries(fields ?? {}).slice(0, 20)) {
    if (value !== undefined) merged[key] = stringify(value).slice(0, 1000);
  }
  if (error !== undefined) merged.error = stringify(error).slice(0, 1000);
  return Object.keys(merged).length > 0 ? merged : undefined;
}

function emit(level: Level, scope: string, message: string, error?: unknown, fields?: Fields): void {
  const detail = error ?? fields ?? "";
  if (level === "error") console.error(`[${scope}] ${message}`, detail);
  else if (level === "warn") console.warn(`[${scope}] ${message}`, detail);
  else if (level === "debug") console.debug(`[${scope}] ${message}`, detail);
  else console.info(`[${scope}] ${message}`, detail);
  // Logging must never break the UI: a missing bridge or a closed writer is
  // already visible on the console.
  void LogService.write({ level, scope, message, fields: toFields(error, fields) }).catch(() => {});
}

// The single frontend logger. Records land in the same rotating file as the Go
// logs, tagged with their scope.
export const log = {
  debug(scope: string, message: string, fields?: Fields): void {
    emit("debug", scope, message, undefined, fields);
  },
  info(scope: string, message: string, fields?: Fields): void {
    emit("info", scope, message, undefined, fields);
  },
  warn(scope: string, message: string, error?: unknown, fields?: Fields): void {
    emit("warn", scope, message, error, fields);
  },
  error(scope: string, message: string, error?: unknown, fields?: Fields): void {
    emit("error", scope, message, error, fields);
  },
};
