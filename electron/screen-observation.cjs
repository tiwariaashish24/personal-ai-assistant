const MIN_INTERVAL_MS = 1000;
const MAX_INTERVAL_MS = 30_000;
const DEFAULT_CHANGE_OPTIONS = Object.freeze({
  pixelThreshold: 14,
  changedPixelRatio: 0.002,
  meanDeltaThreshold: 0.25,
});

function toBytes(value) {
  if (Buffer.isBuffer(value)) return value;
  if (value instanceof Uint8Array) return value;
  return null;
}

function compareFrames(previous, current, options = {}) {
  const before = toBytes(previous);
  const after = toBytes(current);
  if (!after || after.length === 0) throw new Error("A screen frame signature must be non-empty pixel data.");
  if (!before) return { changed: true, score: 1, changedPixelRatio: 1, meanDelta: 255 };
  if (before.length !== after.length || before.length % 4 !== 0) {
    throw new Error("Screen frame signatures must have matching RGBA pixel dimensions.");
  }
  const settings = { ...DEFAULT_CHANGE_OPTIONS, ...options };
  const pixels = before.length / 4;
  let changedPixels = 0;
  let deltaTotal = 0;
  for (let offset = 0; offset < before.length; offset += 4) {
    const delta = Math.abs(before[offset] - after[offset]) +
      Math.abs(before[offset + 1] - after[offset + 1]) +
      Math.abs(before[offset + 2] - after[offset + 2]);
    deltaTotal += delta;
    if (delta / 3 >= settings.pixelThreshold) changedPixels += 1;
  }
  const changedPixelRatio = changedPixels / pixels;
  const meanDelta = deltaTotal / (pixels * 3);
  return {
    changed: changedPixelRatio >= settings.changedPixelRatio && meanDelta >= settings.meanDeltaThreshold,
    score: Number(Math.min(1, meanDelta / 255).toFixed(4)),
    changedPixelRatio: Number(changedPixelRatio.toFixed(4)),
    meanDelta: Number(meanDelta.toFixed(2)),
  };
}

function disposeFrame(frame) {
  if (!frame || typeof frame !== "object") return;
  for (const key of ["bytes", "signature"]) {
    const bytes = toBytes(frame[key]);
    if (bytes) bytes.fill(0);
  }
  try { frame.release?.(); } catch { /* releasing native image references is best-effort */ }
}

class ScreenObserver {
  constructor({
    captureFrame,
    onChange,
    onStatus = () => {},
    onError = () => {},
    now = Date.now,
    setTimeoutFn = setTimeout,
    clearTimeoutFn = clearTimeout,
  }) {
    if (typeof captureFrame !== "function" || typeof onChange !== "function") {
      throw new Error("ScreenObserver requires captureFrame and onChange handlers.");
    }
    this.captureFrame = captureFrame;
    this.onChange = onChange;
    this.onStatus = onStatus;
    this.onError = onError;
    this.now = now;
    this.setTimeoutFn = setTimeoutFn;
    this.clearTimeoutFn = clearTimeoutFn;
    this.state = "stopped";
    this.config = null;
    this.generation = 0;
    this.timer = null;
    this.expiryTimer = null;
    this.referenceSignature = null;
    this.referenceContextKey = null;
    this.analysisBusy = false;
    this.activeFrame = null;
    this.pendingFrame = null;
    this.stableFrames = 0;
    this.metrics = this.newMetrics();
  }

  newMetrics() {
    return {
      captures: 0,
      changes: 0,
      duplicates: 0,
      skipped: 0,
      analysisReplacements: 0,
      captureLatencyMs: 0,
      diffLatencyMs: 0,
      jpegEncodeLatencyMs: 0,
      analysisLatencyMs: 0,
      lastChangeAt: null,
      lastAnalysisAt: null,
      lastChangeScore: 0,
      currentIntervalMs: 0,
      analysisBusy: false,
    };
  }

  get snapshot() {
    return {
      state: this.state,
      config: this.config ? { ...this.config } : null,
      metrics: { ...this.metrics },
    };
  }

  start(config) {
    const intervalMs = Number(config?.intervalMs);
    if (!Number.isInteger(intervalMs) || intervalMs < MIN_INTERVAL_MS || intervalMs > MAX_INTERVAL_MS) {
      throw new Error(`Capture interval must be between ${MIN_INTERVAL_MS} and ${MAX_INTERVAL_MS} ms.`);
    }
    if (!config?.source || typeof config.source !== "object") {
      throw new Error("Choose an active window, window, or display to observe.");
    }
    this.stopTimer();
    this.stopExpiryTimer();
    this.generation += 1;
    this.clearFrames();
    if (this.referenceSignature) this.referenceSignature.fill(0);
    this.referenceSignature = null;
    this.referenceContextKey = null;
    this.config = { ...config, intervalMs };
    this.metrics = this.newMetrics();
    this.metrics.currentIntervalMs = intervalMs;
    this.stableFrames = 0;
    this.state = "running";
    const generation = this.generation;
    const maxDurationMs = Number(config?.maxDurationMs);
    if (Number.isFinite(maxDurationMs) && maxDurationMs > 0) {
      this.expiryTimer = this.setTimeoutFn(() => {
        if (this.state === "running" && this.generation === generation) {
          this.stop("stopped", "Screen observation session expired.");
        }
      }, maxDurationMs);
      this.expiryTimer.unref?.();
    }
    this.emitStatus();
    void this.tick(generation);
    return this.snapshot;
  }

  pause(reason = "Screen observation paused.") {
    if (this.state !== "running") return this.snapshot;
    this.stopTimer();
    this.state = "paused";
    this.emitStatus(reason);
    return this.snapshot;
  }

  resume() {
    if (this.state !== "paused" || !this.config) return this.snapshot;
    this.state = "running";
    const generation = this.generation;
    this.emitStatus("Screen observation resumed.");
    void this.tick(generation);
    return this.snapshot;
  }

  stop(state = "stopped", reason = "Screen observation stopped.") {
    this.stopTimer();
    this.stopExpiryTimer();
    this.generation += 1;
    this.clearFrames();
    if (this.referenceSignature) this.referenceSignature.fill(0);
    this.referenceSignature = null;
    this.referenceContextKey = null;
    this.state = state;
    this.emitStatus(reason);
    return this.snapshot;
  }

  stopTimer() {
    if (this.timer) this.clearTimeoutFn(this.timer);
    this.timer = null;
  }

  stopExpiryTimer() {
    if (this.expiryTimer) this.clearTimeoutFn(this.expiryTimer);
    this.expiryTimer = null;
  }

  clearFrames() {
    disposeFrame(this.activeFrame);
    disposeFrame(this.pendingFrame);
    this.activeFrame = null;
    this.pendingFrame = null;
  }

  emitStatus(detail = "") {
    try { this.onStatus({ ...this.snapshot, detail }); } catch { /* status UI cannot break capture */ }
  }

  nextIntervalMs() {
    const base = this.config.intervalMs;
    const multiplier = Math.min(4, 1 + Math.floor(this.stableFrames / 4));
    return Math.min(MAX_INTERVAL_MS, base * multiplier);
  }

  schedule(generation) {
    if (this.state !== "running" || generation !== this.generation) return;
    this.metrics.currentIntervalMs = this.nextIntervalMs();
    this.timer = this.setTimeoutFn(() => {
      this.timer = null;
      void this.tick(generation);
    }, this.metrics.currentIntervalMs);
  }

  async tick(generation) {
    if (this.state !== "running" || generation !== this.generation) return;
    this.stopTimer();
    const captureStartedAt = this.now();
    let frame;
    try {
      frame = await this.captureFrame(this.config.source, { generation });
      if (this.state !== "running" || generation !== this.generation) {
        disposeFrame(frame);
        return;
      }
      this.metrics.captures += 1;
      this.metrics.captureLatencyMs = Math.max(0, this.now() - captureStartedAt);
      if (!frame) {
        this.metrics.skipped += 1;
        this.stableFrames += 1;
        this.emitStatus();
        this.schedule(generation);
        return;
      }
      const diffStartedAt = this.now();
      const change = compareFrames(this.referenceSignature, frame.signature, this.config.changeOptions);
      const contextChanged = this.referenceContextKey !== null &&
        frame.contextKey !== undefined && frame.contextKey !== this.referenceContextKey;
      if (contextChanged && !change.changed) {
        change.changed = true;
        change.score = Math.max(change.score, 0.02);
      }
      this.metrics.diffLatencyMs = Math.max(0, this.now() - diffStartedAt);
      if (!change.changed) {
        this.metrics.duplicates += 1;
        this.stableFrames += 1;
        disposeFrame(frame);
      } else {
        if (this.referenceSignature) this.referenceSignature.fill(0);
        this.referenceSignature = Buffer.from(frame.signature);
        this.referenceContextKey = frame.contextKey ?? null;
        this.metrics.changes += 1;
        this.metrics.lastChangeAt = new Date(this.now()).toISOString();
        this.metrics.lastChangeScore = change.score;
        this.stableFrames = 0;
        if (typeof frame.prepare === "function") {
          const encodeStartedAt = this.now();
          frame.bytes = await frame.prepare();
          this.metrics.jpegEncodeLatencyMs = Math.max(0, this.now() - encodeStartedAt);
          if (this.state !== "running" || generation !== this.generation) {
            disposeFrame(frame);
            return;
          }
        }
        this.queueAnalysis(frame, generation, change);
      }
      this.emitStatus();
    } catch (error) {
      disposeFrame(frame);
      if (this.state === "running" && generation === this.generation) {
        this.state = "error";
        this.stopTimer();
        this.generation += 1;
        this.clearFrames();
        try { this.onError(error); } catch { /* diagnostics must not crash observer */ }
        this.emitStatus("Observation paused after a capture or change-detection failure.");
      }
      return;
    }
    this.schedule(generation);
  }

  queueAnalysis(frame, generation, change) {
    frame.change = change;
    if (this.analysisBusy) {
      if (this.pendingFrame) this.metrics.analysisReplacements += 1;
      disposeFrame(this.pendingFrame);
      this.pendingFrame = frame;
      return;
    }
    void this.drainAnalysis(frame, generation);
  }

  async drainAnalysis(frame, generation) {
    while (frame && this.state === "running" && generation === this.generation) {
      this.analysisBusy = true;
      this.activeFrame = frame;
      this.metrics.analysisBusy = true;
      this.emitStatus();
      const analysisStartedAt = this.now();
      try {
        await this.onChange(frame, {
          generation,
          change: frame.change,
          isCurrent: () => this.state === "running" && generation === this.generation,
        });
      } catch (error) {
        if (this.state === "running" && generation === this.generation) {
          try { this.onError(error); } catch { /* diagnostics must not crash observation */ }
        }
      } finally {
        this.metrics.analysisLatencyMs = Math.max(0, this.now() - analysisStartedAt);
        this.metrics.lastAnalysisAt = new Date(this.now()).toISOString();
        disposeFrame(frame);
        if (this.activeFrame === frame) this.activeFrame = null;
        this.analysisBusy = false;
        this.metrics.analysisBusy = false;
        this.emitStatus();
      }
      if (this.state !== "running" || generation !== this.generation) break;
      frame = this.pendingFrame;
      this.pendingFrame = null;
    }
  }
}

module.exports = {
  MIN_INTERVAL_MS,
  MAX_INTERVAL_MS,
  DEFAULT_CHANGE_OPTIONS,
  compareFrames,
  disposeFrame,
  ScreenObserver,
};
