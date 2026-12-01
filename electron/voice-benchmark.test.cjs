const test = require("node:test");
const assert = require("node:assert/strict");
const { aggregateScores, scoreTranscript, validateManifest } = require("./voice-benchmark.cjs");

test("benchmark reports missing, inserted, substituted, and duplicated words", () => {
  const missing = scoreTranscript("open the calendar", "open calendar");
  assert.equal(missing.deletions, 1);
  assert.equal(missing.wer, 1 / 3);
  const duplicated = scoreTranscript("open the calendar", "open the calendar calendar");
  assert.equal(duplicated.insertions, 1);
  assert.equal(duplicated.duplicateWords, 1);
  const substituted = scoreTranscript("open the calendar", "open my calendar");
  assert.equal(substituted.substitutions, 1);
  assert.ok(substituted.cer > 0);
});

test("benchmark normalizes multilingual reference text for word scoring", () => {
  const score = scoreTranscript("खिड़की खोलो", "खिड़की खोलो");
  assert.equal(score.wer, 0);
  assert.equal(score.cer, 0);
});

test("benchmark validates required sample fields and aggregates by reference length", () => {
  assert.throws(() => validateManifest([]), /non-empty/);
  assert.throws(() => validateManifest([{ audio: "a.wav", reference: "hello", language: "fr" }]), /language/);
  const scores = [
    { latencyMs: 100, metrics: scoreTranscript("open app", "open") },
    { latencyMs: 300, metrics: scoreTranscript("open app now", "open app now") },
  ];
  const aggregate = aggregateScores(scores);
  assert.equal(aggregate.referenceWords, 5);
  assert.equal(aggregate.wer, 1 / 5);
  assert.equal(aggregate.averageLatencyMs, 200);
});
