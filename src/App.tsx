import React from "react";
import { useQuery } from "@tanstack/react-query";
import { AppService } from "./mygo";
import { ThemeToggle } from "./components/ThemeToggle";
import { Layers, Activity } from "lucide-react";

export function App() {
  const { data: ping } = useQuery({
    queryKey: ["app", "ping"],
    queryFn: () => AppService.ping(),
  });

  const { data: info } = useQuery({
    queryKey: ["app", "info"],
    queryFn: () => AppService.info(),
  });

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-[var(--background)] text-[var(--foreground)]">
      <div className="flex flex-col flex-1">
        <header className="h-11 border-b border-[var(--border)] px-4 flex items-center justify-between bg-[var(--card)]">
          <div className="flex items-center gap-2">
            <Layers className="w-4 h-4 text-[var(--accent)]" />
            <span className="font-semibold text-sm tracking-tight">MyGotion</span>
          </div>

          <div className="flex items-center gap-3">
            <div className="flex items-center gap-1.5 text-xs text-[var(--muted)]">
              <Activity className="w-3.5 h-3.5 text-emerald-500" />
              <span>IPC: {ping ?? "connecting..."}</span>
              {info && <span className="opacity-70">({info.os}/{info.arch})</span>}
            </div>
            <ThemeToggle />
          </div>
        </header>

        <main className="flex-1 p-6 flex flex-col items-center justify-center text-center">
          <div className="max-w-md space-y-2">
            <h1 className="text-xl font-semibold">MyGotion Desktop</h1>
            <p className="text-sm text-[var(--muted)]">
              Pure local-first block workspace powered by MyGo + Scheme 4 Storage
            </p>
          </div>
        </main>
      </div>
    </div>
  );
}
