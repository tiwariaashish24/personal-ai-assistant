const test = require("node:test");
const assert = require("node:assert/strict");
const { detectSensitiveContent, ScreenContextStore } = require("./screen-context.cjs");

test("screen context flags common credential labels and secret assignments without exposing matches", () => {
  assert.equal(detectSensitiveContent({ ocrText: "Enter your password" }).detected, true);
  assert.equal(detectSensitiveContent({ ocrText: "Verification code 482190" }).detected, true);
  assert.equal(detectSensitiveContent({ ocrText: "API_KEY=abcDEF1234567890" }).detected, true);
  assert.equal(detectSensitiveContent({ ocrText: "Project settings and build output" }).detected, false);
});

test("screen context is bounded, keeps only a short change history, and stores no images", () => {
  let now = 0;
  const context = new ScreenContextStore({ now: () => now += 1000 });
  for (let index = 0; index < 15; index += 1) {
    context.update({
      source: { type: "window", name: "Editor" },
      window: { title: `File ${index}.ts`, process: "editor" },
      visibleText: "x".repeat(7000),
      elements: [{ index: 1, name: "Save", controlType: "Button", x: 1, y: 2, width: 30, height: 20 }],
      change: { score: 0.1 },
    });
  }
  const snapshot = context.snapshot;
  assert.equal(snapshot.visibleText.length, 6000);
  assert.equal(snapshot.recentChanges.length, 12);
  assert.equal(snapshot.windowTitle, "File 14.ts");
  assert.equal(Object.hasOwn(snapshot, "image"), false);
  assert.equal(snapshot.elements[0].name, "Save");
});

test("screen context clear drops retained UI text and recent history", () => {
  const context = new ScreenContextStore();
  context.update({ source: { type: "screen", name: "Display 1" }, ocrText: "Visible content" });
  context.clear();
  assert.equal(context.snapshot.ocrText, "");
  assert.deepEqual(context.snapshot.recentChanges, []);
});

test("screen context bounds selected text, task, and element labels", () => {
  const context = new ScreenContextStore();
  context.update({
    source: { type: "window", name: "Editor" },
    window: { title: "Source.ts", process: "editor.exe" },
    selectedText: "s".repeat(2000),
    elements: [{ name: "b".repeat(500), controlType: "Button" }],
  });
  context.setCurrentTask("t".repeat(1000));
  assert.equal(context.snapshot.selectedText.length, 1000);
  assert.equal(context.snapshot.elements[0].name.length, 300);
  assert.equal(context.snapshot.currentTask.length, 500);
});
