const MAX_HIGHLIGHTS = 8;
const MAX_LABEL_CHARS = 220;
const DEFAULT_DURATION_MS = 12_000;
const MAX_DURATION_MS = 30_000;

function finiteRect(rect) {
  return rect && [rect.x, rect.y, rect.width, rect.height].every(Number.isFinite) &&
    rect.width > 0 && rect.height > 0 && rect.width <= 20_000 && rect.height <= 20_000;
}

function sanitizeOverlayPayload(payload) {
  if (!payload || typeof payload !== "object") throw new Error("A verified highlight request is required.");
  if (payload.action === "clear") return { action: "clear" };
  if (payload.action !== "show") throw new Error("Unsupported guidance overlay action.");
  const elements = (Array.isArray(payload.elements) ? payload.elements : [])
    .slice(0, MAX_HIGHLIGHTS)
    .filter((element) => finiteRect(element))
    .map((element, index) => ({
      index: Number.isSafeInteger(element.index) && element.index > 0 ? element.index : index + 1,
      name: String(element.name || element.automationId || element.controlType || "UI element").replace(/[\u0000-\u001f]/g, " ").slice(0, MAX_LABEL_CHARS),
      controlType: String(element.controlType || "UI element").slice(0, 80),
      x: Math.round(element.x),
      y: Math.round(element.y),
      width: Math.round(element.width),
      height: Math.round(element.height),
    }));
  if (!elements.length) throw new Error("No visible UI Automation bounds were returned for highlighting.");
  const duration = Number(payload.durationMs);
  return {
    action: "show",
    window: typeof payload.window === "string" ? payload.window.slice(0, 500) : "",
    target: typeof payload.target === "string" ? payload.target.slice(0, MAX_LABEL_CHARS) : "",
    elements,
    durationMs: Number.isFinite(duration)
      ? Math.max(1_000, Math.min(MAX_DURATION_MS, Math.trunc(duration)))
      : DEFAULT_DURATION_MS,
  };
}

function mapPhysicalHighlightsToDisplay(elements, display, screenToDipRect) {
  if (!display || !finiteRect(display.bounds) || typeof screenToDipRect !== "function") {
    throw new Error("The selected display cannot be mapped to Electron screen coordinates.");
  }
  const bounds = display.bounds;
  const out = [];
  for (const element of elements) {
    const dip = screenToDipRect(null, {
      x: element.x,
      y: element.y,
      width: element.width,
      height: element.height,
    });
    if (!finiteRect(dip)) continue;
    const left = Math.max(bounds.x, dip.x);
    const top = Math.max(bounds.y, dip.y);
    const right = Math.min(bounds.x + bounds.width, dip.x + dip.width);
    const bottom = Math.min(bounds.y + bounds.height, dip.y + dip.height);
    if (right <= left || bottom <= top) continue;
    out.push({
      index: element.index,
      name: element.name,
      controlType: element.controlType,
      x: left - bounds.x,
      y: top - bounds.y,
      width: right - left,
      height: bottom - top,
    });
  }
  return out;
}

module.exports = {
  DEFAULT_DURATION_MS,
  MAX_DURATION_MS,
  MAX_HIGHLIGHTS,
  finiteRect,
  sanitizeOverlayPayload,
  mapPhysicalHighlightsToDisplay,
};
