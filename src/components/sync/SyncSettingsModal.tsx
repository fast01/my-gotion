import React, { useState, useEffect } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { WorkspaceService, type SyncConfig } from "../../mygo";
import { Cloud, Check, Loader2, AlertCircle, RefreshCw, X } from "lucide-react";

interface SyncSettingsModalProps {
  open: boolean;
  onClose: () => void;
}

export function SyncSettingsModal({ open, onClose }: SyncSettingsModalProps) {
  const queryClient = useQueryClient();

  const { data: config, isLoading } = useQuery<SyncConfig>({
    queryKey: ["syncConfig"],
    queryFn: () => WorkspaceService.getSyncConfig(),
    enabled: open,
  });

  const [form, setForm] = useState<SyncConfig>({
    url: "",
    username: "",
    password: "",
    remotePath: "/mygotion",
    enabled: false,
  });

  const [testStatus, setTestStatus] = useState<{
    loading: boolean;
    success?: boolean;
    latency?: number;
    error?: string;
  } | null>(null);

  useEffect(() => {
    if (config) {
      setForm(config);
    }
  }, [config]);

  const saveMutation = useMutation({
    mutationFn: (cfg: SyncConfig) => WorkspaceService.saveSyncConfig(cfg),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["syncConfig"] });
      onClose();
    },
  });

  const handleTestConnection = async () => {
    setTestStatus({ loading: true });
    try {
      const latencyMs = await WorkspaceService.testSyncConnection(form);
      setTestStatus({ loading: false, success: true, latency: latencyMs });
    } catch (err) {
      setTestStatus({
        loading: false,
        success: false,
        error: err instanceof Error ? err.message : String(err),
      });
    }
  };

  const handleSyncNow = async () => {
    try {
      await WorkspaceService.triggerSync();
      queryClient.invalidateQueries({ queryKey: ["pageTree"] });
      queryClient.invalidateQueries({ queryKey: ["databases"] });
    } catch (err) {
      console.error("Manual sync failed:", err);
    }
  };

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 backdrop-blur-xs select-none">
      <div className="relative w-full max-w-md mx-4 rounded-xl border border-[var(--border)] bg-[var(--card)] p-5 shadow-2xl space-y-4 text-xs">
        <div className="flex items-center justify-between pb-2 border-b border-[var(--border)]">
          <div className="flex items-center gap-2 font-semibold text-sm text-[var(--foreground)]">
            <Cloud className="w-4 h-4 text-[var(--accent)]" />
            <span>WebDAV Synchronization</span>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="p-1 rounded hover:bg-black/5 dark:hover:bg-white/10 text-[var(--muted)] cursor-pointer"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        {isLoading ? (
          <div className="py-8 text-center text-[var(--muted)]">Loading settings...</div>
        ) : (
          <div className="space-y-3">
            <div className="space-y-1">
              <label className="font-medium text-[var(--foreground)]">Server URL</label>
              <input
                type="text"
                value={form.url}
                onChange={(e) => setForm({ ...form, url: e.target.value })}
                placeholder="https://dav.jianguoyun.com/dav/"
                className="w-full px-2.5 py-1.5 rounded-md border border-[var(--border)] bg-[var(--background)] outline-none text-xs"
              />
            </div>

            <div className="grid grid-cols-2 gap-2">
              <div className="space-y-1">
                <label className="font-medium text-[var(--foreground)]">Username / Email</label>
                <input
                  type="text"
                  value={form.username}
                  onChange={(e) => setForm({ ...form, username: e.target.value })}
                  placeholder="user@example.com"
                  className="w-full px-2.5 py-1.5 rounded-md border border-[var(--border)] bg-[var(--background)] outline-none text-xs"
                />
              </div>

              <div className="space-y-1">
                <label className="font-medium text-[var(--foreground)]">App Password</label>
                <input
                  type="password"
                  value={form.password}
                  onChange={(e) => setForm({ ...form, password: e.target.value })}
                  placeholder="••••••••••••"
                  className="w-full px-2.5 py-1.5 rounded-md border border-[var(--border)] bg-[var(--background)] outline-none text-xs font-mono"
                />
              </div>
            </div>

            <div className="space-y-1">
              <label className="font-medium text-[var(--foreground)]">Remote Root Directory</label>
              <input
                type="text"
                value={form.remotePath}
                onChange={(e) => setForm({ ...form, remotePath: e.target.value })}
                placeholder="/mygotion"
                className="w-full px-2.5 py-1.5 rounded-md border border-[var(--border)] bg-[var(--background)] outline-none text-xs font-mono"
              />
            </div>

            <div className="flex items-center justify-between pt-1">
              <label className="flex items-center gap-2 cursor-pointer select-none">
                <input
                  type="checkbox"
                  checked={form.enabled}
                  onChange={(e) => setForm({ ...form, enabled: e.target.checked })}
                  className="w-4 h-4 rounded border-[var(--border)] accent-[var(--accent)]"
                />
                <span className="font-medium text-[var(--foreground)]">Enable Background Auto-Sync</span>
              </label>

              <button
                type="button"
                onClick={handleSyncNow}
                className="flex items-center gap-1 px-2.5 py-1 rounded text-xs text-[var(--foreground)] bg-[var(--sidebar-bg)] hover:bg-[var(--sidebar-hover)] border border-[var(--border)] cursor-pointer"
              >
                <RefreshCw className="w-3 h-3 text-[var(--muted)]" />
                <span>Sync Now</span>
              </button>
            </div>

            {/* Test Connection Result */}
            {testStatus && (
              <div
                className={`p-2.5 rounded-lg border text-xs flex items-start gap-2 ${
                  testStatus.loading
                    ? "bg-[var(--sidebar-bg)] border-[var(--border)] text-[var(--muted)]"
                    : testStatus.success
                    ? "bg-emerald-50 dark:bg-emerald-950/30 border-emerald-200 dark:border-emerald-800 text-emerald-800 dark:text-emerald-300"
                    : "bg-rose-50 dark:bg-rose-950/30 border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300"
                }`}
              >
                {testStatus.loading && <Loader2 className="w-3.5 h-3.5 animate-spin shrink-0 mt-0.5" />}
                {testStatus.success && <Check className="w-3.5 h-3.5 shrink-0 mt-0.5 text-emerald-600" />}
                {!testStatus.loading && !testStatus.success && (
                  <AlertCircle className="w-3.5 h-3.5 shrink-0 mt-0.5 text-rose-600" />
                )}
                <div>
                  {testStatus.loading && <span>Testing WebDAV connection...</span>}
                  {testStatus.success && <span>Connection successful! Latency: {testStatus.latency}ms</span>}
                  {testStatus.error && <span>Connection failed: {testStatus.error}</span>}
                </div>
              </div>
            )}

            <div className="flex items-center justify-between pt-3 border-t border-[var(--border)]">
              <button
                type="button"
                onClick={handleTestConnection}
                disabled={testStatus?.loading || !form.url}
                className="px-3 py-1.5 rounded-md border border-[var(--border)] bg-[var(--background)] hover:bg-[var(--sidebar-hover)] cursor-pointer text-xs font-medium disabled:opacity-50"
              >
                Test Connection
              </button>

              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={onClose}
                  className="px-3 py-1.5 rounded-md text-xs text-[var(--muted)] hover:bg-black/5 dark:hover:bg-white/5 cursor-pointer"
                >
                  Cancel
                </button>
                <button
                  type="button"
                  onClick={() => saveMutation.mutate(form)}
                  disabled={saveMutation.isPending}
                  className="px-4 py-1.5 rounded-md bg-[var(--accent)] text-white text-xs font-medium hover:opacity-90 cursor-pointer shadow-xs"
                >
                  Save Settings
                </button>
              </div>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
