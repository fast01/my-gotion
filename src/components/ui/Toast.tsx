import React, { createContext, useCallback, useContext, useMemo, useRef, useState } from "react";
import { AlertTriangle, CheckCircle2, Info, X } from "lucide-react";

type Tone = "info" | "success" | "error";

interface ToastItem {
  id: number;
  message: string;
  tone: Tone;
  detail?: string;
}

interface ToastApi {
  show: (message: string, options?: { tone?: Tone; detail?: string; duration?: number }) => void;
}

const ToastContext = createContext<ToastApi | null>(null);

/** useToast returns the app-wide toast API; it is a no-op outside the provider. */
export function useToast(): ToastApi {
  return useContext(ToastContext) ?? { show: () => undefined };
}

const TONE_STYLES: Record<Tone, { icon: React.ReactNode; ring: string }> = {
  info: { icon: <Info className="h-4 w-4 text-[var(--accent)]" />, ring: "border-[var(--border)]" },
  success: {
    icon: <CheckCircle2 className="h-4 w-4 text-[var(--success,var(--accent))]" />,
    ring: "border-[var(--border)]",
  },
  error: { icon: <AlertTriangle className="h-4 w-4 text-[var(--danger)]" />, ring: "border-[var(--danger)]" },
};

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);
  const nextId = useRef(1);

  const dismiss = useCallback((id: number) => {
    setItems((prev) => prev.filter((t) => t.id !== id));
  }, []);

  const show = useCallback<ToastApi["show"]>(
    (message, options) => {
      const id = nextId.current++;
      const item: ToastItem = {
        id,
        message,
        tone: options?.tone ?? "info",
        detail: options?.detail,
      };
      setItems((prev) => [...prev.slice(-3), item]);
      window.setTimeout(() => dismiss(id), options?.duration ?? 6000);
    },
    [dismiss],
  );

  const api = useMemo(() => ({ show }), [show]);

  return (
    <ToastContext.Provider value={api}>
      {children}
      <div className="pointer-events-none fixed bottom-4 right-4 z-[60] flex w-[22rem] max-w-[calc(100vw-2rem)] flex-col gap-2">
        {items.map((t) => (
          <div
            key={t.id}
            role="status"
            className={`pointer-events-auto flex items-start gap-2.5 rounded-[var(--radius-lg)] border ${TONE_STYLES[t.tone].ring} bg-[var(--elevated)] p-3 shadow-[var(--shadow-lg)]`}
          >
            <span className="mt-px shrink-0">{TONE_STYLES[t.tone].icon}</span>
            <div className="min-w-0 flex-1">
              <div className="text-[12.5px] font-medium leading-snug text-[var(--foreground)]">
                {t.message}
              </div>
              {t.detail && (
                <div className="mt-0.5 break-words text-[11.5px] leading-relaxed text-[var(--muted)]">
                  {t.detail}
                </div>
              )}
            </div>
            <button
              type="button"
              onClick={() => dismiss(t.id)}
              className="shrink-0 rounded-[3px] p-0.5 text-[var(--muted-faint)] transition-colors hover:bg-[var(--sidebar-hover)] hover:text-[var(--foreground)]"
              title="Dismiss"
            >
              <X className="h-3 w-3" />
            </button>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  );
}
