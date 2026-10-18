import React from "react";
import ReactDOM from "react-dom/client";
import { QueryClientProvider } from "@tanstack/react-query";
import { queryClient } from "./lib/queryClient";
import { ToastProvider } from "./components/ui/Toast";
import { App } from "./App";
import { log } from "./lib/logger";
import "./index.css";

window.addEventListener("error", (event) => {
  log.error("ui.window", "Uncaught error", event.error ?? event.message);
});
window.addEventListener("unhandledrejection", (event) => {
  log.error("ui.promise", "Unhandled rejection", event.reason);
});

const rootElement = document.getElementById("root");
if (rootElement) {
  ReactDOM.createRoot(rootElement).render(
    <React.StrictMode>
      <QueryClientProvider client={queryClient}>
        <ToastProvider>
          <App />
        </ToastProvider>
      </QueryClientProvider>
    </React.StrictMode>
  );
}
log.info("ui", "frontend started");
