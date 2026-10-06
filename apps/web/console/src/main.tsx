import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createApp } from "./app/app";
import "./app/styles.css";
import { initTelemetry, httpTelemetry, trackProjectSwitched } from "./app/telemetry";
import { readConfig } from "./lib/config";
import { createConsoleSession } from "./lib/session";

const container = document.getElementById("root");
if (!container) throw new Error("index.html has no #root element");

const config = readConfig(import.meta.env);
initTelemetry(config);

const session = createConsoleSession({
  baseUrl: config.apiBaseUrl,
  telemetry: httpTelemetry(),
  onProjectSwitched: trackProjectSwitched,
});
const { element } = await createApp({ session, config });

createRoot(container).render(<StrictMode>{element}</StrictMode>);
