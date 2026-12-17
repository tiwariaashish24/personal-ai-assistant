"use strict";

const assert = require("node:assert/strict");
const test = require("node:test");

const { createDesktopTextIntentDeduper, validateDesktopTextIntent } = require("./desktop-text-intent.cjs");

test("desktop text IPC accepts only the bounded action vocabulary", () => {
  assert.deepEqual(validateDesktopTextIntent({ kind: "desktop_action", action: "type", text: "hello", shell: "whoami" }), {
    kind: "desktop_action", action: "type", text: "hello",
  });
  assert.deepEqual(validateDesktopTextIntent({ kind: "start_dictation", app: "notepad", extra: true }), {
    kind: "start_dictation", app: "notepad",
  });
  assert.throws(() => validateDesktopTextIntent({ kind: "desktop_action", action: "run_shell", text: "whoami" }), /Unsupported/);
  assert.throws(() => validateDesktopTextIntent(null), /Invalid/);
});

test("duplicate voice actions are suppressed briefly without retaining clear text keys", () => {
  let time = 100;
  const isDuplicate = createDesktopTextIntentDeduper({ now: () => time, windowMs: 1800, retainMs: 3000 });
  const intent = { kind: "desktop_action", action: "delete_last_word" };
  assert.equal(isDuplicate(intent), false);
  time += 800;
  assert.equal(isDuplicate(intent), true);
  time += 1900;
  assert.equal(isDuplicate(intent), false);
});

test("the default dedupe window covers delayed parallel speech providers", () => {
  let time = 0;
  const isDuplicate = createDesktopTextIntentDeduper({ now: () => time });
  const intent = { kind: "desktop_action", action: "press_keys", keys: "ctrl+s" };
  assert.equal(isDuplicate(intent), false);
  time += 3500;
  assert.equal(isDuplicate(intent), true);
  time += 5001;
  assert.equal(isDuplicate(intent), false);
});

test("bounded dedupe hashes do not contain dictated text", () => {
  const isDuplicate = createDesktopTextIntentDeduper({ now: () => 10 });
  assert.equal(isDuplicate({ kind: "desktop_action", action: "type", text: "private draft phrase" }), false);
  assert.equal(isDuplicate({ kind: "desktop_action", action: "type", text: "private draft phrase" }), true);
});
