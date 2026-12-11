const test = require("node:test");
const assert = require("node:assert/strict");
const {
  MAX_DURATION_MS,
  mapPhysicalHighlightsToDisplay,
  sanitizeOverlayPayload,
} = require("./screen-guidance.cjs");

test("guidance overlays accept only bounded verified element rectangles", () => {
  const result = sanitizeOverlayPayload({
    action: "show",
    window: "Editor",
    durationMs: 90_000,
    elements: [
      { index: 2, name: "Save", controlType: "Button", x: 40, y: 60, width: 90, height: 24 },
      { name: "offscreen", x: 1, y: 2, width: 0, height: 10 },
    ],
  });
  assert.equal(result.durationMs, MAX_DURATION_MS);
  assert.equal(result.elements.length, 1);
  assert.equal(result.elements[0].name, "Save");
  assert.deepEqual(sanitizeOverlayPayload({ action: "clear" }), { action: "clear" });
});

test("physical UI Automation bounds map to clipped display-local DIP coordinates", () => {
  const display = { bounds: { x: 1280, y: 0, width: 1280, height: 720 } };
  const elements = [{ index: 1, name: "Settings", controlType: "Button", x: 2000, y: 200, width: 100, height: 40 }];
  const result = mapPhysicalHighlightsToDisplay(elements, display, (_window, rect) => ({
    x: 1280 + (rect.x - 1920) / 1.5,
    y: rect.y / 1.5,
    width: rect.width / 1.5,
    height: rect.height / 1.5,
  }));
  assert.equal(result.length, 1);
  assert.equal(result[0].index, 1);
  assert.equal(result[0].name, "Settings");
  assert.equal(result[0].controlType, "Button");
  assert.ok(Math.abs(result[0].x - 53.33333333333326) < 0.001);
  assert.ok(Math.abs(result[0].y - 133.33333333333334) < 0.001);
  assert.ok(Math.abs(result[0].width - 66.66666666666674) < 0.001);
  assert.ok(Math.abs(result[0].height - 26.66666666666667) < 0.001);
});

test("element rectangles outside a display are not rendered there", () => {
  const result = mapPhysicalHighlightsToDisplay(
    [{ index: 1, name: "Save", x: 50, y: 50, width: 30, height: 20 }],
    { bounds: { x: 1000, y: 0, width: 800, height: 600 } },
    (_window, rect) => rect,
  );
  assert.deepEqual(result, []);
});
