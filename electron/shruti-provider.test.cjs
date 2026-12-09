const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const os = require("node:os");
const path = require("node:path");
const { ShrutiProvider, isMonoPcm16kWav, transcriptFromOutput } = require("./shruti-provider.cjs");
const { encodeWav } = require("./voice-core.js");

test("Shruti CLI output handles documented JSON and plain transcript output", () => {
  assert.equal(transcriptFromOutput('{"text":"open chrome","language":"en"}\n'), "open chrome");
  assert.equal(transcriptFromOutput("open chrome\nlanguage: en\n"), "open chrome");
  assert.throws(() => transcriptFromOutput("\n"), /no transcript/);
});

test("Shruti accepts mono 16 kHz PCM WAV and rejects malformed layouts", () => {
  const wav = Buffer.from(encodeWav(new Float32Array(320).fill(0.1), 16000));
  assert.equal(isMonoPcm16kWav(wav), true);
  assert.equal(isMonoPcm16kWav(Buffer.alloc(44)), false);
});

test("Shruti provider validates Windows support and configuration bounds", async () => {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), "lisa-shruti-test-"));
  try {
    const unsupported = new ShrutiProvider({ voiceDirectory: directory, platform: "linux" });
    await unsupported.initialize();
    assert.match((await unsupported.availability()).message, /Windows x64/);

    const invalid = new ShrutiProvider({ voiceDirectory: directory });
    invalid.environment.LISA_SHRUTI_THREADS = "0";
    await assert.rejects(invalid.initialize(), /LISA_SHRUTI_THREADS/);
  } finally {
    await fs.rm(directory, { recursive: true, force: true });
  }
});

test("Shruti keeps English language selection and keyword bias documented in CLI args", async () => {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), "lisa-shruti-test-"));
  try {
    const provider = new ShrutiProvider({ voiceDirectory: directory, platform: "win32", arch: "x64" });
    await provider.initialize();
    provider.availability = async () => ({ available: true, message: "ready" });
    let args;
    provider.runEngine = async (value) => { args = value; return "open chrome"; };
    const wav = encodeWav(new Float32Array(320).fill(0.1), 16000);
    assert.equal(await provider.transcribe(wav, "en", "Chrome, LISA"), "open chrome");
    assert.deepEqual(args.slice(0, 6), ["--model", provider.modelPath, "--audio", args[3], "--threads", "4"]);
    assert.deepEqual(args.slice(-4), ["--audio-language", "en", "--audio-keywords", "Chrome, LISA"]);
    await assert.rejects(provider.transcribe(wav, "auto", "x".repeat(257)), /256 characters/);
  } finally {
    await fs.rm(directory, { recursive: true, force: true });
  }
});
