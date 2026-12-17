"use strict";

const { createHash } = require("node:crypto");

const DESKTOP_ACTIONS = new Set([
  "delete_last_word", "copy_paragraph", "paste_into_word", "press_keys", "rewrite_selected", "translate_selected",
  "search_files", "search_folders", "open_matching_file", "open_matching_folder", "open_file", "open_folder",
  "select_text", "type",
]);

function validateDesktopTextIntent(intent) {
  if (!intent || typeof intent !== "object" || Array.isArray(intent)) {
    throw new Error("Invalid desktop text intent.");
  }
  if (intent.kind === "start_dictation") {
    return { kind: "start_dictation", ...(intent.app === "notepad" ? { app: "notepad" } : {}) };
  }
  if (intent.kind === "stop_dictation") return { kind: "stop_dictation" };
  if (intent.kind !== "desktop_action" || !DESKTOP_ACTIONS.has(intent.action)) {
    throw new Error("Unsupported desktop text intent.");
  }
  const clean = { kind: "desktop_action", action: intent.action };
  for (const key of ["text", "keys", "target", "path"]) {
    if (typeof intent[key] === "string") clean[key] = intent[key].slice(0, key === "text" ? 16_000 : 1000);
  }
  return clean;
}

function createDesktopTextIntentDeduper(options = {}) {
  const seen = new Map();
  const windowMs = Number.isFinite(options.windowMs) ? Math.max(0, options.windowMs) : 5000;
  const retainMs = Math.max(windowMs, Number.isFinite(options.retainMs) ? options.retainMs : 7000);
  const now = typeof options.now === "function" ? options.now : Date.now;
  return (intent) => {
    const digest = createHash("sha256").update(JSON.stringify(intent)).digest("hex");
    const at = now();
    const previous = seen.get(digest);
    for (const [key, timestamp] of seen) {
      if (at - timestamp > retainMs) seen.delete(key);
    }
    seen.set(digest, at);
    return previous !== undefined && at - previous < windowMs;
  };
}

module.exports = { createDesktopTextIntentDeduper, validateDesktopTextIntent };
