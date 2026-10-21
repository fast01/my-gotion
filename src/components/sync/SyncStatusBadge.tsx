import React, { useState, useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { WorkspaceService, events, type SyncStatus } from "../../lib/api";
import { RefreshCw, AlertCircle, Cloud, CloudOff } from "lucide-react";

interface SyncStatusBadgeProps {
  onClick?: () => void;
}

export function SyncStatusBadge({ onClick }: SyncStatusBadgeProps) {
  const { data: initialStatus } = useQuery<SyncStatus>({
    queryKey: ["syncStatus"],
    queryFn: () => WorkspaceService.getSyncStatus(),
  });

  const [status, setStatus] = useState<SyncStatus | null>(null);

  useEffect(() => {
    if (initialStatus) {
      setStatus(initialStatus);
    }
  }, [initialStatus]);

  useEffect(() => {
    const unsub = events.syncStatusChanged.on((newStatus) => {
      setStatus(newStatus);
    });
    return unsub;
  }, []);

  const currentStatus = status || { state: "synced", message: "Idle", lastSyncTime: 0 };

  const formatLastSync = (timestamp: number) => {
    if (!timestamp) return "Not synced yet";
    const diff = Math.floor((Date.now() - timestamp) / 1000);
    if (diff < 10) return "Just now";
    if (diff < 60) return `${diff}s ago`;
    const mins = Math.floor(diff / 60);
    if (mins < 60) return `${mins}m ago`;
    return new Date(timestamp).toLocaleTimeString();
  };

  const { state } = currentStatus;

  return (
    <button
      type="button"
      onClick={onClick}
      title={currentStatus.message || "WebDAV sync"}
      className="flex max-w-full items-center gap-1.5 rounded-full px-1.5 py-0.5 text-[11px] text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
    >
      {state === "syncing" ? (
        <>
          <RefreshCw className="h-3 w-3 shrink-0 animate-spin text-[var(--accent)]" />
          <span className="truncate text-[var(--accent)]">Syncing</span>
        </>
      ) : state === "offline" ? (
        <>
          <CloudOff className="h-3 w-3 shrink-0" />
          <span className="truncate">Offline</span>
        </>
      ) : state === "error" ? (
        <>
          <AlertCircle className="h-3 w-3 shrink-0 text-[var(--danger)]" />
          <span className="truncate text-[var(--danger)]">Sync error</span>
        </>
      ) : (
        <>
          <span
            className="h-[6px] w-[6px] shrink-0 rounded-full"
            style={{ backgroundColor: currentStatus.lastSyncTime ? "var(--success)" : "var(--muted-faint)" }}
          />
          <span className="truncate">{formatLastSync(currentStatus.lastSyncTime)}</span>
        </>
      )}
    </button>
  );
}
