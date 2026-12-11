const test = require("node:test");
const assert = require("node:assert/strict");
const {
  MAX_VISION_IMAGE_BYTES,
  isOwnWindowSource,
  normalizeVisionPrompt,
  matchActiveWindowSource,
  windowMaskRect,
  safeCaptureSources,
  validateVisionImage,
} = require("./screen-vision.cjs");

test("screen source list supports multiple monitors and removes LISA and sensitive windows", () => {
  const safe = safeCaptureSources([
    { id: "screen:1:0", name: "Screen 1", display_id: "1" },
    { id: "screen:2:0", name: "Screen 2", display_id: "2" },
    { id: "window:40:0", name: "Visual Studio Code" },
    { id: "window:41:0", name: "Password Manager" },
    { id: "window:42:0", name: "LISA" },
    { id: "window:9:0", name: "Dashboard" },
    { id: "other:3", name: "Unknown source" },
  ], [
    { id: 1, bounds: { width: 1920, height: 1080 } },
    { id: 2, bounds: { width: 2560, height: 1440 } },
  ], 9);

  assert.deepEqual(safe.map(({ id, type, label }) => ({ id, type, label })), [
    { id: "screen:1:0", type: "screen", label: "Display 1 — 1920×1080" },
    { id: "screen:2:0", type: "screen", label: "Display 2 — 2560×1440" },
    { id: "window:40:0", type: "window", label: "Visual Studio Code" },
  ]);
  assert.equal(isOwnWindowSource("window:9:0", 9), true);
  assert.equal(isOwnWindowSource("window:90:0", 9), false);
});

test("default vision prompt treats screen content as untrusted", () => {
  assert.match(normalizeVisionPrompt(""), /untrusted data/i);
  assert.equal(normalizeVisionPrompt("Explain this error"), "Explain this error");
  assert.throws(() => normalizeVisionPrompt("x".repeat(501)), /500 characters/);
});

test("active UI Automation window maps to a unique Electron window source", () => {
  const sources = [
    { id: "window:12:0", type: "window", name: "Error - Visual Studio Code" },
    { id: "window:13:0", type: "window", name: "Settings" },
  ];
  assert.equal(matchActiveWindowSource(sources, "Error   - Visual Studio Code")?.id, "window:12:0");
  assert.equal(matchActiveWindowSource(sources, "Visual Studio Code")?.id, "window:12:0");
  assert.equal(matchActiveWindowSource(sources, "Chrome"), null);
  assert.equal(matchActiveWindowSource([
    { id: "window:1:0", type: "window", name: "Settings" },
    { id: "window:2:0", type: "window", name: "Settings" },
  ], "Settings"), null);
});

test("display mask coordinates map the LISA window to the selected monitor thumbnail", () => {
  assert.deepEqual(windowMaskRect(
    { x: 1920, y: 0, width: 2560, height: 1440 },
    { x: 2400, y: 220, width: 800, height: 600 },
    { width: 1280, height: 720 },
  ), { x: 240, y: 110, width: 400, height: 300 });
  assert.equal(windowMaskRect(
    { x: 0, y: 0, width: 1920, height: 1080 },
    { x: 2000, y: 0, width: 500, height: 500 },
    { width: 1280, height: 720 },
  ), null);
});

test("vision images must be non-empty and stay under the bounded size", () => {
  assert.throws(() => validateVisionImage(null), /empty/);
  assert.throws(() => validateVisionImage({ byteLength: MAX_VISION_IMAGE_BYTES + 1 }), /too large/);
  assert.doesNotThrow(() => validateVisionImage({ byteLength: 1024 }));
});
