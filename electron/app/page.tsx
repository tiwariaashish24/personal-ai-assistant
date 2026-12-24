"use client";

import { useEffect } from "react";
import { legacyMarkup } from "./legacy-markup";
import AgentTaskDashboard from "./agent-task-dashboard";
import MemoryGraphDashboard from "./memory-graph-dashboard";
import DocumentIntelligenceDashboard from "./document-intelligence-dashboard";

const rendererScripts = [
  "./voice-core.js",
  "./renderer.js",
  "./vendor/glowdots/index.global.js",
  "./vendor/glowdots/shapes.global.js",
  "./fx.js",
];

let rendererLoadPromise: Promise<void> | undefined;

function loadLegacyScripts() {
  if (!rendererLoadPromise) {
    rendererLoadPromise = (async () => {
      for (const src of rendererScripts) {
        await new Promise<void>((resolve, reject) => {
          const script = document.createElement("script");
          script.src = src;
          script.async = false;
          script.onload = () => resolve();
          script.onerror = () => reject(new Error(`Could not load ${src}`));
          document.body.append(script);
        });
      }
    })().catch((error: unknown) => {
      rendererLoadPromise = undefined;
      throw error;
    });
  }
  return rendererLoadPromise;
}

export default function Home() {
  useEffect(() => {
    void loadLegacyScripts().catch((error: unknown) => {
      console.error("LISA UI initialization failed:", error);
      document.body.dataset.voiceState = "Error";
    });
  }, []);

  return (
    <>
      <div dangerouslySetInnerHTML={{ __html: legacyMarkup }} />
      <AgentTaskDashboard />
      <MemoryGraphDashboard />
      <DocumentIntelligenceDashboard />
    </>
  );
}
