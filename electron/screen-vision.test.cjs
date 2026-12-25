const test = require("node:test");
const assert = require("node:assert/strict");
const {
  MAX_VISION_IMAGE_BYTES,
  geminiLiveModelSupportsImages,
  isScreenReferenceQuestion,
  isUncapturableError,
  isBlankOrBlackBitmap,
  selectMonitorFallback,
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
  assert.throws(() => validateVisionImage(Buffer.from([1, 2, 3, 4])), /complete JPEG/);
  assert.doesNotThrow(() => validateVisionImage(Buffer.from([0xff, 0xd8, 0x01, 0xff, 0xd9])));
});

test("Gemini Live image input is enabled only for verified image-capable model IDs", () => {
  assert.equal(geminiLiveModelSupportsImages("gemini-3.8-live"), true);
  assert.equal(geminiLiveModelSupportsImages("models/gemini-3.8-live"), true);
  assert.equal(geminiLiveModelSupportsImages("gemini-4-live"), true);
  assert.equal(geminiLiveModelSupportsImages("custom-audio-only-model"), false);
  assert.equal(geminiLiveModelSupportsImages(undefined), false);
});

test("screen reference detection routes natural English and Hindi questions to the shared Live context", () => {
  for (const prompt of [
    "What am I looking at?",
    "Explain this error on my screen",
    "What does this button do?",
    "What changed on the display?",
    "Explain this diagram",
    "Read the selected paragraph",
    "स्क्रीन पर क्या दिख रहा है?",
  ]) assert.equal(isScreenReferenceQuestion(prompt), true, prompt);
  assert.equal(isScreenReferenceQuestion("Set a timer for ten minutes"), false);
  assert.equal(isScreenReferenceQuestion("Close the window"), false);
  assert.equal(isScreenReferenceQuestion("Do you remember my name?"), false);
  assert.equal(isScreenReferenceQuestion("Where did we leave off on my project?"), false);
  for (const phrase of [
    "LISA, can you see my screen?",
    "Meri desktop screen dekho.",
    "Meri screen par kya dikh raha hai?",
    "Meri screen visible hai?",
    "Mera desktop dekho.",
    "Arey mere ko ye batao mera skin visible hai tumko?",
    "Which application is currently open?",
    "Read this error.",
    "Explain the code on my screen.",
    "Tell me where the settings button is.",
    "Read the currently visible webpage.",
  ]) assert.equal(isScreenReferenceQuestion(phrase), true, phrase);
});

test("blank/black frame detection, WGC error classification, and multi-monitor fallback work reliably", () => {
  const black = Buffer.alloc(16 * 16 * 4, 0);
  for (let i = 3; i < black.length; i += 4) black[i] = 255; // opaque black
  assert.equal(isBlankOrBlackBitmap(black, 16, 16), true);

  const transparent = Buffer.alloc(16 * 16 * 4, 0);
  assert.equal(isBlankOrBlackBitmap(transparent, 16, 16), true);

  const lit = Buffer.alloc(16 * 16 * 4, 180);
  assert.equal(isBlankOrBlackBitmap(lit, 16, 16), false);

  assert.equal(isUncapturableError(new Error("CreateForWindow failed with hr: -2147024809")), true);
  assert.equal(isUncapturableError(new Error("Source is not capturable.")), true);
  assert.equal(isUncapturableError(new Error("Network timeout")), false);

  const displays = [
    { id: 1, bounds: { x: 0, y: 0, width: 1920, height: 1080 } },
    { id: 2, bounds: { x: 1920, y: 0, width: 2560, height: 1440 } },
  ];
  assert.equal(selectMonitorFallback(displays, { x: 2200, y: 100, width: 800, height: 600 })?.id, 2);
  assert.equal(selectMonitorFallback(displays, { x: 100, y: 100, width: 800, height: 600 })?.id, 1);
  assert.equal(selectMonitorFallback(displays, null)?.id, 1);
});
