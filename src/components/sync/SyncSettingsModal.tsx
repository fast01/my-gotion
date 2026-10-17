import React, { useState, useEffect } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { WorkspaceService, type SyncConfig } from "../../mygo";
import { Cloud, Check, Loader2, AlertCircle, RefreshCw, X } from "lucide-react";

interface SyncSettingsModalProps {
  open: boolean;
  onClose: () => void;
}

const EMPTY_CONFIG: SyncConfig = {
  url: "",
  username: "",
  password: "",
  remotePath: "/mygotion",
  enabled: false,
};

interface TestState {
  loading: boolean;
  success?: boolean;
  latency?: number;
  error?: string;
}

export function SyncSettingsModal({ open, onClose }: SyncSettingsModalProps) {
  const queryClient = useQueryClient();

  const { data: config, isLoading } = useQuery<SyncConfig>({
    queryKey: ["syncConfig"],
    queryFn: () => WorkspaceService.getSyncConfig(),
    enabled: open,
  });

  const [form, setForm] = useState<SyncConfig>(EMPTY_CONFIG);
  const [testStatus, setTestStatus] = useState<TestState | null>(null);
  const [syncing, setSyncing] = useState(false);

  useEffect(() => {
    if (config) setForm(config);
  }, [config]);

  useEffect(() => {
    if (!open) setTestStatus(null);
  }, [open]);

  const saveMutation = useMutation({
    mutationFn: (cfg: SyncConfig) => WorkspaceService.saveSyncConfig(cfg),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["syncConfig"] });
      void queryClient.invalidateQueries({ queryKey: ["syncStatus"] });
      onClose();
    },
  });

  const runConnectionTest = async () => {
    setTestStatus({ loading: true });
    try {
      const latency = await WorkspaceService.testSyncConnection(form);
      setTestStatus({ loading: false, success: true, latency });
    } catch (err) {
      setTestStatus({
        loading: false,
        success: false,
        error: err instanceof Error ? err.message : String(err),
      });
    }
  };

  const runSyncNow = async () => {
    setSyncing(true);
    try {
      await WorkspaceService.triggerSync();
      void queryClient.invalidateQueries({ queryKey: ["pageTree"] });
      void queryClient.invalidateQueries({ queryKey: ["databases"] });
    } catch (err) {
      console.error("Manual sync failed:", err);
    } finally {
      setSyncing(false);
    }
  };

  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex select-none items-center justify-center bg-[rgba(15,15,15,0.4)] px-4 backdrop-blur-[2px]"
      onClick={onClose}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-[26rem] overflow-hidden rounded-[var(--radius-xl)] border border-[var(--border)] bg-[var(--elevated)] shadow-[var(--shadow-lg)]"
      >
        <div className="flex items-center justify-between border-b border-[var(--border)] px-4 py-3">
          <div className="flex items-center gap-2">
            <Cloud className="h-4 w-4 text-[var(--accent)]" />
            <span className="text-[13px] font-semibold text-[var(--foreground)]">WebDAV sync</span>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
            aria-label="Close"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>

        {isLoading ? (
          <div className="px-4 py-10 text-center text-[12px] text-[var(--muted)]">Loading…</div>
        ) : (
          <>
            <div className="space-y-3 px-4 py-4 text-[12px]">
              <Field label="Server URL">
                <input
                  type="text"
                  value={form.url}
                  onChange={(e) => setForm({ ...form, url: e.target.value })}
                  placeholder="https://dav.example.com/dav/"
                  className="w-full rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1.5 text-[12px] outline-none transition-colors focus:border-[var(--accent)]"
                />
              </Field>

              <div className="grid grid-cols-2 gap-2.5">
                <Field label="Username">
                  <input
                    type="text"
                    value={form.username}
                    onChange={(e) => setForm({ ...form, username: e.target.value })}
                    placeholder="you@example.com"
                    autoComplete="username"
                    className="w-full rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1.5 text-[12px] outline-none transition-colors focus:border-[var(--accent)]"
                  />
                </Field>
                <Field label="App password">
                  <input
                    type="password"
                    value={form.password}
                    onChange={(e) => setForm({ ...form, password: e.target.value })}
                    placeholder="••••••••"
                    autoComplete="current-password"
                    className="w-full rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1.5 font-mono text-[12px] outline-none transition-colors focus:border-[var(--accent)]"
                  />
                </Field>
              </div>

              <Field label="Remote folder">
                <input
                  type="text"
                  value={form.remotePath}
                  onChange={(e) => setForm({ ...form, remotePath: e.target.value })}
                  placeholder="/mygotion"
                  className="w-full rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-2 py-1.5 font-mono text-[12px] outline-none transition-colors focus:border-[var(--accent)]"
                />
              </Field>

              <div className="flex items-center justify-between gap-3 pt-0.5">
                <label className="flex cursor-pointer items-center gap-2">
                  <input
                    type="checkbox"
                    checked={form.enabled}
                    onChange={(e) => setForm({ ...form, enabled: e.target.checked })}
                    className="h-3.5 w-3.5 rounded-[3px] accent-[var(--accent)]"
                  />
                  <span className="text-[12px] text-[var(--foreground-soft)]">Auto-sync when idle</span>
                </label>

                <button
                  type="button"
                  onClick={runSyncNow}
                  disabled={syncing || !form.enabled}
                  className="flex items-center gap-1 rounded-[var(--radius-sm)] border border-[var(--border)] px-2 py-1 text-[11.5px] text-[var(--foreground-soft)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--foreground)] disabled:opacity-40"
                >
                  <RefreshCw className={`h-3 w-3 ${syncing ? "animate-spin" : ""}`} />
                  <span>Sync now</span>
                </button>
              </div>

              {testStatus && (
                <div
                  className="flex items-start gap-2 rounded-[var(--radius-md)] border px-2.5 py-2 text-[11.5px] leading-relaxed"
                  style={{
                    backgroundColor: testStatus.loading
                      ? "var(--background-subtle)"
                      : testStatus.success
                        ? "rgba(26,158,95,0.08)"
                        : "rgba(212,67,51,0.07)",
                    borderColor: testStatus.loading
                      ? "var(--border)"
                      : testStatus.success
                        ? "rgba(26,158,95,0.28)"
                        : "rgba(212,67,51,0.26)",
                  }}
                >
                  {testStatus.loading ? (
                    <Loader2 className="mt-0.5 h-3.5 w-3.5 shrink-0 animate-spin text-[var(--muted)]" />
                  ) : testStatus.success ? (
                    <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--success)]" />
                  ) : (
                    <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--danger)]" />
                  )}
                  <span className="min-w-0 break-words">
                    {testStatus.loading && "Testing connection…"}
                    {testStatus.success && `Connected in ${testStatus.latency} ms`}
                    {testStatus.error && testStatus.error}
                  </span>
                </div>
              )}
            </div>

            <div className="flex items-center justify-between gap-2 border-t border-[var(--border)] px-4 py-2.5">
              <button
                type="button"
                onClick={runConnectionTest}
                disabled={testStatus?.loading || !form.url}
                className="rounded-[var(--radius-sm)] border border-[var(--border)] px-2.5 py-1.5 text-[11.5px] font-medium text-[var(--foreground-soft)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--foreground)] disabled:opacity-40"
              >
                Test connection
              </button>

              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={onClose}
                  className="rounded-[var(--radius-sm)] px-2.5 py-1.5 text-[11.5px] text-[var(--muted)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
                >
                  Cancel
                </button>
                <button
                  type="button"
                  onClick={() => saveMutation.mutate(form)}
                  disabled={saveMutation.isPending}
                  className="rounded-[var(--radius-sm)] bg-[var(--accent)] px-3 py-1.5 text-[11.5px] font-medium text-[var(--accent-contrast)] transition-opacity hover:opacity-90 disabled:opacity-60"
                >
                  {saveMutation.isPending ? "Saving…" : "Save"}
                </button>
              </div>
            </div>
          </>
        )}
      </div>
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block space-y-1">
      <span className="block text-[11px] font-medium text-[var(--muted)]">{label}</span>
      {children}
    </label>
  );
}
