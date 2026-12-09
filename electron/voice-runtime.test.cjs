const test = require("node:test");
const assert = require("node:assert/strict");
const { EventEmitter } = require("node:events");
const { PassThrough } = require("node:stream");
const { VoiceRuntime } = require("./voice-runtime.cjs");

function fakeSpeechServerChild() {
  const child = new EventEmitter();
  child.stdin = new PassThrough();
  child.stdout = new PassThrough();
  child.stderr = new PassThrough();
  child.killed = false;
  let pendingInput = "";
  child.stdin.on("data", (chunk) => {
    pendingInput += chunk.toString("utf8");
    let newline = pendingInput.indexOf("\n");
    while (newline >= 0) {
      pendingInput = pendingInput.slice(newline + 1);
      setImmediate(() => child.stdout.write("LISA_DONE\n"));
      newline = pendingInput.indexOf("\n");
    }
  });
  setImmediate(() => child.stdout.write("LISA_READY\n"));
  child.kill = () => {
    child.killed = true;
    setImmediate(() => child.emit("close", 1));
    return true;
  };
  return child;
}

test("SAPI completion restores the listening state", async () => {
  const states = [];
  const runtime = new VoiceRuntime({
    voiceDirectory: "unused",
    onState: (state) => states.push(state),
    platform: "win32",
    spawnProcess: () => fakeSpeechServerChild(),
  });
  runtime.environment.SystemRoot = "C:\\Windows";
  await runtime.speak("Hello.");
  assert.deepEqual(states, ["Speaking", "Listening"]);
});
