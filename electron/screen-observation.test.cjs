const test = require("node:test");
const assert = require("node:assert/strict");
const { compareFrames, ScreenObserver } = require("./screen-observation.cjs");

test("screen comparison ignores identical frames and small pixel noise", () => {
  const baseline = Buffer.alloc(4 * 100, 80);
  const duplicate = Buffer.from(baseline);
  const noise = Buffer.from(baseline);
  noise[0] = 82;
  noise[4] = 82;
  assert.equal(compareFrames(baseline, duplicate).changed, false);
  assert.equal(compareFrames(baseline, noise).changed, false);
});

test("screen comparison detects a meaningful changed region", () => {
  const baseline = Buffer.alloc(4 * 100, 40);
  const changed = Buffer.from(baseline);
  for (let i = 0; i < 20; i += 1) changed.fill(240, i * 4, i * 4 + 3);
  const result = compareFrames(baseline, changed);
  assert.equal(result.changed, true);
  assert.ok(result.changedPixelRatio >= 0.015);
  assert.ok(result.score > 0);
});

test("observer emits an initial frame, ignores duplicates, and remains default-off", async () => {
  let captures = 0;
  const changes = [];
  const observer = new ScreenObserver({
    captureFrame: async () => {
      captures += 1;
      return { signature: Buffer.alloc(4 * 100, 90), bytes: Buffer.from([1, 2, 3]) };
    },
    onChange: async (frame) => changes.push(Buffer.from(frame.bytes)),
  });
  assert.equal(observer.snapshot.state, "stopped");
  observer.start({ source: { type: "window", id: "window:1" }, intervalMs: 1000 });
  await new Promise((resolve) => setImmediate(resolve));
  await observer.tick(observer.generation);
  assert.equal(captures, 2);
  assert.equal(changes.length, 1);
  assert.equal(observer.snapshot.metrics.duplicates, 1);
  observer.stop();
  assert.equal(observer.snapshot.state, "stopped");
  assert.deepEqual([...changes[0]], [1, 2, 3]);
});

test("analysis queue retains only the latest changed frame while a worker is busy", async () => {
  let captureId = 0;
  let releaseFirst;
  const processed = [];
  const frameBytes = new Map();
  const observer = new ScreenObserver({
    captureFrame: async () => {
      captureId += 1;
      const signature = Buffer.alloc(4, captureId * 40);
      const bytes = Buffer.alloc(2, captureId);
      frameBytes.set(captureId, bytes);
      return { signature, bytes, source: { type: "window" } };
    },
    onChange: async (frame) => {
      const id = frame.bytes[0];
      processed.push(id);
      if (id === 1) await new Promise((resolve) => { releaseFirst = resolve; });
    },
  });
  observer.start({ source: { type: "window", id: "window:1" }, intervalMs: 1000 });
  await new Promise((resolve) => setImmediate(resolve));
  const generation = observer.generation;
  await observer.tick(generation);
  await observer.tick(generation);
  assert.equal(observer.snapshot.metrics.analysisReplacements, 1);
  assert.deepEqual([...frameBytes.get(2)], [0, 0]);
  releaseFirst();
  await new Promise((resolve) => setImmediate(resolve));
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(processed, [1, 3]);
  observer.stop();
});

test("invalid observation intervals are rejected", () => {
  const observer = new ScreenObserver({ captureFrame: async () => null, onChange: async () => {} });
  assert.throws(() => observer.start({ source: { type: "screen" }, intervalMs: 500 }), /interval/);
});

test("active window context changes are analyzed even when sampled pixels match", async () => {
  let captureCount = 0;
  const changes = [];
  const observer = new ScreenObserver({
    captureFrame: async () => ({
      signature: Buffer.alloc(4 * 100, 70),
      bytes: Buffer.from([captureCount]),
      contextKey: `window-${++captureCount}`,
    }),
    onChange: async (_frame, details) => changes.push(details.change),
  });
  observer.start({ source: { type: "active" }, intervalMs: 1000 });
  await new Promise((resolve) => setImmediate(resolve));
  await observer.tick(observer.generation);
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(observer.snapshot.metrics.changes, 2);
  assert.equal(changes.length, 2);
  observer.stop();
});

test("unchanged frames skip JPEG preparation", async () => {
  let encodes = 0;
  const observer = new ScreenObserver({
    captureFrame: async () => ({
      signature: Buffer.alloc(4 * 100, 120),
      prepare: async () => { encodes += 1; return Buffer.from([1, 2, 3]); },
    }),
    onChange: async () => {},
  });
  observer.start({ source: { type: "window" }, intervalMs: 1000 });
  await new Promise((resolve) => setImmediate(resolve));
  await observer.tick(observer.generation);
  assert.equal(encodes, 1);
  observer.stop();
});

test("observer supports pause/resume and expires automatically after maxDurationMs", async () => {
  let expiredReason = "";
  const observer = new ScreenObserver({
    captureFrame: async () => ({ signature: Buffer.alloc(4 * 10, 100), bytes: Buffer.from([1, 2]) }),
    onChange: async () => {},
    onStatus: (snap) => { if (snap.detail) expiredReason = snap.detail; },
  });
  observer.start({ source: { type: "screen" }, intervalMs: 1000, maxDurationMs: 60 });
  assert.equal(observer.snapshot.state, "running");
  observer.pause("Locked");
  assert.equal(observer.snapshot.state, "paused");
  observer.resume();
  assert.equal(observer.snapshot.state, "running");
  await new Promise((resolve) => setTimeout(resolve, 100));
  assert.equal(observer.snapshot.state, "stopped");
  assert.match(expiredReason, /expired/i);
});

test("adaptive intervals back off on stable frames and remain capped", () => {
  const observer = new ScreenObserver({ captureFrame: async () => null, onChange: async () => {} });
  observer.start({ source: { type: "screen" }, intervalMs: 10_000 });
  observer.stableFrames = 100;
  assert.equal(observer.nextIntervalMs(), 30_000);
  observer.stop();
});

test("stopping an in-flight local analysis ignores its later cancellation error", async () => {
  let failAnalysis;
  let reportedErrors = 0;
  const observer = new ScreenObserver({
    captureFrame: async () => ({ signature: Buffer.alloc(4, 40), bytes: Buffer.from([1]) }),
    onChange: async () => new Promise((_resolve, reject) => { failAnalysis = reject; }),
    onError: () => { reportedErrors += 1; },
  });
  observer.start({ source: { type: "window" }, intervalMs: 1000 });
  await new Promise((resolve) => setImmediate(resolve));
  observer.stop();
  failAnalysis(new Error("cancelled"));
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(observer.snapshot.state, "stopped");
  assert.equal(reportedErrors, 0);
});
