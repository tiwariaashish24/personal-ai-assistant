const test = require("node:test");
const assert = require("node:assert/strict");
const { EventEmitter } = require("node:events");
const fs = require("node:fs/promises");
const os = require("node:os");
const path = require("node:path");
const { PassThrough } = require("node:stream");
const { VoiceRuntime } = require("./voice-runtime.cjs");
const { encodeWav } = require("./voice-core.js");

test("offline transcription rejects unsupported languages and malformed audio", async () => {
  const runtime = new VoiceRuntime({ voiceDirectory: "unused" });
  await assert.rejects(
    runtime.transcribe(Buffer.alloc(44), "fr"),
    /language must be auto, en, or hi/,
  );
  await assert.rejects(
    runtime.transcribe(Buffer.alloc(43), "auto"),
    /WAV recording under 1 MiB/,
  );
  assert.equal(runtime.interrupt(), false);
});

test("offline transcription accepts structured-cloned WAV buffers from Electron IPC", async () => {
  const runtime = new VoiceRuntime({ voiceDirectory: "unused" });
  runtime.availability = async () => ({ available: true, message: "ready" });
  runtime.runWhisper = async (audioPath) => {
    const audio = await fs.readFile(audioPath);
    assert.equal(audio.toString("ascii", 0, 4), "RIFF");
    assert.equal(audio.readUInt32LE(24), 16000);
    return "hey jarvis";
  };
  const encoded = encodeWav(new Float32Array(1600).fill(0.1), 16000);
  const ipcClone = structuredClone(encoded);
  assert.equal(await runtime.transcribe(ipcClone, "en"), "hey jarvis");
  assert.equal(await runtime.transcribe(new Uint8Array(encoded), "en"), "hey jarvis");
});

test("offline voice defaults to the multilingual base model and bounded CPU threads", async () => {
  const voiceDirectory = await fs.mkdtemp(path.join(os.tmpdir(), "jarvis-voice-test-"));
  try {
    const runtime = new VoiceRuntime({ voiceDirectory });
    runtime.environment.JARVIS_WHISPER_THREADS = "";
    await runtime.initialize();
    assert.equal(runtime.modelPath, path.join(voiceDirectory, "ggml-base.bin"));
    assert.equal(runtime.selectedModel, "base");
    assert.equal(runtime.whisperThreads, 4);
    assert.equal(runtime.whisperGpuLayers, 0);
    assert.equal(runtime.hinglishLanguage, "auto");
  } finally {
    await fs.rm(voiceDirectory, { recursive: true, force: true });
  }
});

test("offline transcription forwards an optional, bounded vocabulary prompt", async () => {
  const runtime = new VoiceRuntime({ voiceDirectory: "unused" });
  runtime.keepModelLoaded = false;
  runtime.availability = async () => ({ available: true, message: "ready" });
  runtime.runWhisper = async (_audioPath, language, prompt) => {
    assert.equal(language, "auto");
    assert.equal(prompt, "Recognize these user-provided names and terms only when spoken: Ashish, VS Code");
    return "recognized speech";
  };
  const wav = encodeWav(new Float32Array(1600).fill(0.1), 16000);
  assert.equal(await runtime.transcribe(wav, "auto", "Ashish,\nVS Code"), "recognized speech");
  await assert.rejects(runtime.transcribe(wav, "auto", "x".repeat(257)), /256 characters or fewer/);
});

test("offline transcription exposes persistent-worker failures when falling back to the CLI", async () => {
  const runtime = new VoiceRuntime({ voiceDirectory: "unused", keepModelLoaded: true });
  runtime.availability = async () => ({ available: true, message: "ready" });
  runtime.whisperServerAvailable = async () => true;
  runtime.transcribeWithServer = async () => {
    throw new Error("worker unavailable");
  };
  runtime.runWhisper = async () => "recognized speech";
  const wav = encodeWav(new Float32Array(1600).fill(0.1), 16000);
  assert.equal(await runtime.transcribe(wav, "auto"), "recognized speech");
  assert.equal(runtime.whisperFallbackReason, "worker unavailable");
  assert.equal(runtime.whisperLast.fallbackReason, "worker unavailable");
});

test("missing persistent Whisper server is an immediate CLI fallback", async () => {
  const runtime = new VoiceRuntime({ voiceDirectory: "unused", keepModelLoaded: true });
  runtime.binaryPath = "whisper-cli.exe";
  runtime.modelPath = "ggml-base.bin";
  await runtime.prewarmWhisper();
  assert.equal(runtime.whisperServerUnavailableReason,
    "Persistent Whisper server is not installed; using whisper-cli.");
  assert.equal(await runtime.whisperServerAvailable(), false);
});

test("offline voice selects either installed multilingual Whisper model", async () => {
  const voiceDirectory = await fs.mkdtemp(path.join(os.tmpdir(), "jarvis-model-test-"));
  try {
    const binaryPath = path.join(voiceDirectory, "whisper-cli.exe");
    const basePath = path.join(voiceDirectory, "ggml-base.bin");
    const smallPath = path.join(voiceDirectory, "ggml-small.bin");
    await fs.writeFile(binaryPath, "whisper");
    await fs.writeFile(basePath, "base");
    await fs.writeFile(smallPath, "small");
    const runtime = new VoiceRuntime({ voiceDirectory, platform: "win32" });
    await runtime.initialize();
    assert.deepEqual(await runtime.modelAvailability(), { base: true, small: true });
    const diagnostics = await runtime.diagnostics();
    assert.equal(diagnostics.available, true);
    assert.equal(diagnostics.executablePath, binaryPath);
    assert.equal(diagnostics.modelPath, basePath);
    await runtime.selectModel("small");
    assert.equal(runtime.modelPath, smallPath);
    await assert.rejects(runtime.selectModel("tiny"), /Base or Small/);
  } finally {
    await fs.rm(voiceDirectory, { recursive: true, force: true });
  }
});

test("offline voice rejects invalid thread limits", async () => {
  const runtime = new VoiceRuntime({ voiceDirectory: "unused" });
  runtime.environment.JARVIS_WHISPER_THREADS = "0";
  await assert.rejects(runtime.initialize(), /between 1 and 16/);
});

test("offline voice validates and forwards the configured CUDA layer count", async () => {
  const invalidRuntime = new VoiceRuntime({ voiceDirectory: "unused" });
  invalidRuntime.environment.JARVIS_WHISPER_GPU_LAYERS = "33";
  await assert.rejects(invalidRuntime.initialize(), /JARVIS_WHISPER_GPU_LAYERS must be an integer between 0 and 32/);

  let whisperArguments;
  const runtime = new VoiceRuntime({
    voiceDirectory: "unused",
    platform: "win32",
    spawnProcess: (_binary, args) => {
      whisperArguments = args;
      const child = new EventEmitter();
      child.stdout = new PassThrough();
      child.stderr = new PassThrough();
      setImmediate(() => {
        child.stdout.end("recognized speech\n");
        setImmediate(() => child.emit("close", 0));
      });
      return child;
    },
  });
  runtime.environment.JARVIS_WHISPER_GPU_LAYERS = "8";
  await runtime.initialize();
  runtime.binaryPath = "whisper-cli.exe";
  runtime.modelPath = "ggml-base.bin";
  assert.equal(await runtime.runWhisper("recording.wav", "en"), "recognized speech");
  assert.equal(whisperArguments[whisperArguments.indexOf("-ngl") + 1], "8");
});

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
      setImmediate(() => child.stdout.write("JARVIS_DONE\n"));
      newline = pendingInput.indexOf("\n");
    }
  });
  setImmediate(() => child.stdout.write("JARVIS_READY\n"));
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

test("offline transcription uses configured threads without wake-word prompt bias", async () => {
  let whisperArguments;
  const runtime = new VoiceRuntime({
    voiceDirectory: "unused",
    platform: "win32",
    spawnProcess: (_binary, args) => {
      whisperArguments = args;
      const child = new EventEmitter();
      child.stdout = new PassThrough();
      child.stderr = new PassThrough();
      setImmediate(() => {
        child.stdout.end("recognized speech\n");
        setImmediate(() => child.emit("close", 0));
      });
      return child;
    },
  });
  runtime.binaryPath = "whisper-cli.exe";
  runtime.modelPath = "ggml-base.bin";
  runtime.whisperThreads = 3;
  runtime.whisperGpuLayers = 0;
  const transcript = await runtime.runWhisper("recording.wav", "en");
  assert.equal(transcript, "recognized speech");
  assert.deepEqual(whisperArguments.slice(0, 7), [
    "-m", "ggml-base.bin", "-f", "recording.wav", "-l", "en", "-t",
  ]);
  assert.equal(whisperArguments.includes("--prompt"), false);
  assert.equal(whisperArguments[7], "3");
  assert.deepEqual(whisperArguments.slice(10, 19), [
    "-nth", "0.6", "-et", "2.4", "-bs", "1", "-bo", "1", "-sns",
  ]);
});

test("offline transcription terminates and reports a hung Whisper process", async () => {
  let killed = false;
  const runtime = new VoiceRuntime({
    voiceDirectory: "unused",
    platform: "win32",
    spawnProcess: () => {
      const child = new EventEmitter();
      child.stdout = new PassThrough();
      child.stderr = new PassThrough();
      child.kill = () => {
        killed = true;
        return true;
      };
      return child;
    },
  });
  runtime.binaryPath = "whisper-cli.exe";
  runtime.modelPath = "ggml-base.bin";
  runtime.transcriptionTimeoutMs = 5;
  await assert.rejects(runtime.runWhisper("recording.wav", "en"), /timed out/);
  assert.equal(killed, true);
});

test("SAPI speech queue is serialized and interruption clears queued playback", async () => {
  let spawnCount = 0;
  let activeChild;
  const runtime = new VoiceRuntime({
    voiceDirectory: "unused",
    platform: "win32",
    spawnProcess: () => {
      spawnCount += 1;
      const child = fakeSpeechServerChild();
      activeChild = child;
      return child;
    },
  });
  runtime.environment.SystemRoot = "C:\\Windows";
  const server = await runtime.ensureSpeechServer();
  assert.equal(server, activeChild);
  const first = runtime.speak("First sentence.");
  const queued = runtime.speak("Queued sentence.");
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(spawnCount, 1);
  assert.equal(activeChild !== null, true);
  assert.equal(runtime.interrupt(), true);
  await Promise.all([first, queued]);
  assert.equal(spawnCount, 1);
  assert.equal(runtime.interrupt(), false);
});

test("SAPI speech queue rejects additional pending speech at its bounded capacity", async () => {
  let activeChild;
  const runtime = new VoiceRuntime({
    voiceDirectory: "unused",
    platform: "win32",
    spawnProcess: () => {
      const child = fakeSpeechServerChild();
      activeChild = child;
      return child;
    },
  });
  runtime.environment.SystemRoot = "C:\\Windows";
  await runtime.ensureSpeechServer();
  const pending = [runtime.speak("Active.")];
  for (let index = 0; index < 16; index += 1) {
    pending.push(runtime.speak(`Queued ${index}.`));
  }
  await assert.rejects(runtime.speak("Overflow."), /Speech queue is full/);
  await new Promise((resolve) => setImmediate(resolve));
  runtime.interrupt();
  await Promise.all(pending);
  assert.ok(activeChild);
});

test("one-way mode skips SAPI TTS process spawning when ttsEnabled is false", async () => {
  let spawnCount = 0;
  const runtime = new VoiceRuntime({
    voiceDirectory: "unused",
    platform: "win32",
    ttsEnabled: false,
    spawnProcess: () => {
      spawnCount += 1;
      return fakeSpeechServerChild();
    },
  });
  await runtime.speak("This should stay silent.");
  assert.equal(spawnCount, 0);
  const avail = await runtime.availability();
  assert.equal(avail.available, false);

  // Switching to two-way mode dynamically enables SAPI speech without restarting VoiceRuntime
  runtime.environment.SystemRoot = "C:\\Windows";
  runtime.setTtsEnabled(true);
  await runtime.speak("Two-way speech active.");
  assert.equal(spawnCount, 1);
});
