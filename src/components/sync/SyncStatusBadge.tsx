import React, { useState, useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { WorkspaceService, events, type SyncStatus } from "../../mygo";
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

  return (
    <button
      type="button"
      onClick={onClick}
      className="flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-medium border border-[var(--border)] bg-[var(--card)] hover:bg-[var(--sidebar-hover)] transition-colors cursor-pointer select-none"
      title={`WebDAV: ${currentStatus.message}`}
    >
      {currentStatus.state === "syncing" && (
        <>
          <RefreshCw className="w-3 h-3 text-[var(--accent)] animate-spin" />
          <span className="text-[var(--accent)]">Syncing...</span>
        </>
      )}

      {currentStatus.state === "synced" && (
        <>
          <span className="w-2 h-2 rounded-full bg-emerald-500" />
          <span className="text-[var(--muted)]">{formatLastSync(currentStatus.lastSyncTime)}</span>
        </>
      )}

      {currentStatus.state === "offline" && (
        <>
          <CloudOff className="w-3 h-3 text-[var(--muted)]" />
          <span className="text-[var(--muted)]">Offline</span>
        </>
      )}

      {currentStatus.state === "error" && (
        <>
          <AlertCircle className="w-3 h-3 text-rose-500" />
          <span className="text-rose-500">Sync Error</span>
        </>
      )}
    </button>
  );
}
