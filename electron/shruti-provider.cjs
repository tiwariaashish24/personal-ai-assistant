const { spawn } = require("node:child_process");
const crypto = require("node:crypto");
const fs = require("node:fs/promises");
const os = require("node:os");
const path = require("node:path");

const MODEL_SHA256 = "b189e954aaed4a9fd41acbad3ac05e486381e96325b22a4c695b9ea5153d7065";
const MAX_AUDIO_BYTES = 16 * 1024 * 1024;
const MAX_OUTPUT_BYTES = 128 * 1024;
const DEFAULT_TIMEOUT_MS = 120_000;

function audioBufferFromIPC(wav) {
  if (Buffer.isBuffer(wav)) return wav;
  if (wav instanceof ArrayBuffer) return Buffer.from(wav);
  if (ArrayBuffer.isView(wav)) {
    return Buffer.from(wav.buffer, wav.byteOffset, wav.byteLength);
  }
  throw new Error("Voice input must arrive as an ArrayBuffer or byte array.");
}

function isMonoPcm16kWav(audio) {
  return audio.length >= 44 &&
    audio.toString("ascii", 0, 4) === "RIFF" &&
    audio.readUInt32LE(4) === audio.length - 8 &&
    audio.toString("ascii", 8, 12) === "WAVE" &&
    audio.toString("ascii", 12, 16) === "fmt " &&
    audio.readUInt32LE(16) === 16 &&
    audio.readUInt16LE(20) === 1 &&
    audio.readUInt16LE(22) === 1 &&
    audio.readUInt32LE(24) === 16000 &&
    audio.readUInt32LE(28) === 32000 &&
    audio.readUInt16LE(32) === 2 &&
    audio.readUInt16LE(34) === 16 &&
    audio.toString("ascii", 36, 40) === "data" &&
    audio.readUInt32LE(40) === audio.length - 44;
}

function shrutiResponseFromOutput(stdout) {
  const lines = stdout.split(/\r?\n/u).map((line) => line.trim()).filter(Boolean);
  for (let index = lines.length - 1; index >= 0; index -= 1) {
    try {
      const record = JSON.parse(lines[index]);
      if (record && typeof record === "object" && typeof record.text === "string" &&
          typeof record.language === "string" &&
          (Number.isFinite(record.ttft_ms) || Number.isFinite(record.decode_tps) ||
            (Number.isFinite(record.received) && Number.isFinite(record.pass_ms)))) {
        return {
          text: record.text.trim(),
          language: record.language || "",
          ttftMs: Number.isFinite(record.ttft_ms) ? record.ttft_ms : null,
          decodeTps: Number.isFinite(record.decode_tps) ? record.decode_tps : null,
        };
      }
    } catch {
      // Ignore informational lines; only the documented Cactus JSON result is data.
    }
  }
  throw new Error("Shruti returned no transcript. Check the Cactus runtime version and model file.");
}

function transcriptFromOutput(stdout) {
  return shrutiResponseFromOutput(stdout).text;
}

class ShrutiProvider {
  constructor({ voiceDirectory, platform = process.platform, arch = process.arch, spawnProcess = spawn } = {}) {
    this.voiceDirectory = voiceDirectory || path.join(os.homedir(), "AppData", "Roaming", "LISA", "voice");
    this.platform = platform;
    this.arch = arch;
    this.spawnProcess = spawnProcess;
    this.environment = { ...process.env };
    this.enginePath = "";
    this.modelPath = "";
    this.threads = 4;
    this.timeoutMs = DEFAULT_TIMEOUT_MS;
    this.last = { status: "idle", provider: "shruti" };
    this.modelStat = null;
    this.modelHash = "";
    this.transcriptionQueue = Promise.resolve();
  }

  async initialize(dotEnvPaths = []) {
    for (const dotenvPath of dotEnvPaths) {
      let contents;
      try {
        contents = await fs.readFile(dotenvPath, "utf8");
      } catch (error) {
        if (error.code === "ENOENT") continue;
        throw new Error(`Could not read voice configuration: ${error.message}`);
      }
      for (const line of contents.split(/\r?\n/u)) {
        const match = /^\s*(LISA_SHRUTI_ENGINE|LISA_SHRUTI_MODEL|LISA_SHRUTI_THREADS|LISA_SHRUTI_TIMEOUT_SECONDS)\s*=\s*(.*?)\s*$/u.exec(line);
        if (match && !this.environment[match[1]]) {
          this.environment[match[1]] = match[2].replace(/^(?:'|")(.*)(?:'|")$/u, "$1");
        }
      }
    }

    this.enginePath = this.environment.LISA_SHRUTI_ENGINE || path.join(this.voiceDirectory, "cactus.exe");
    this.modelPath = this.environment.LISA_SHRUTI_MODEL || path.join(this.voiceDirectory, "shruti.cact");
    const threads = this.environment.LISA_SHRUTI_THREADS || "4";
    if (!/^\d+$/u.test(threads) || Number(threads) < 1 || Number(threads) > 16) {
      throw new Error("LISA_SHRUTI_THREADS must be an integer between 1 and 16.");
    }
    this.threads = Number(threads);
    const timeoutSeconds = this.environment.LISA_SHRUTI_TIMEOUT_SECONDS || String(DEFAULT_TIMEOUT_MS / 1000);
    if (!/^\d+$/u.test(timeoutSeconds) || Number(timeoutSeconds) < 10 || Number(timeoutSeconds) > 300) {
      throw new Error("LISA_SHRUTI_TIMEOUT_SECONDS must be an integer between 10 and 300.");
    }
    this.timeoutMs = Number(timeoutSeconds) * 1000;
    await fs.mkdir(this.voiceDirectory, { recursive: true });
  }

  async availability() {
    if (this.platform !== "win32" || this.arch !== "x64") {
      return { available: false, message: "The documented Shruti Cactus runner currently targets Windows x64." };
    }
    try {
      await fs.access(this.enginePath);
    } catch {
      return { available: false, message: `Shruti runtime is missing: ${this.enginePath}` };
    }
    try {
      const stat = await fs.stat(this.modelPath);
      if (!stat.isFile() || stat.size < 1_000_000) {
        return { available: false, message: `Shruti Hindi model is missing or incomplete: ${this.modelPath}` };
      }
      if (!this.modelStat || this.modelStat.size !== stat.size || this.modelStat.mtimeMs !== stat.mtimeMs) {
        const digest = crypto.createHash("sha256");
        const file = await fs.open(this.modelPath, "r");
        try {
          const buffer = Buffer.allocUnsafe(1024 * 1024);
          while (true) {
            const { bytesRead } = await file.read(buffer, 0, buffer.length, null);
            if (bytesRead === 0) break;
            digest.update(buffer.subarray(0, bytesRead));
          }
        } finally {
          await file.close();
        }
        this.modelHash = digest.digest("hex");
        this.modelStat = stat;
      }
      if (this.modelHash !== MODEL_SHA256) {
        return { available: false, message: "Shruti model checksum mismatch; run install-shruti.ps1 again." };
      }
    } catch (error) {
      return { available: false, message: `Shruti Hindi model could not be verified at ${this.modelPath}: ${error.message}` };
    }
    return { available: true, message: "Shruti Hindi is ready for offline English, Hindi, and Hinglish." };
  }

  async diagnostics() {
    return {
      ...(await this.availability()),
      provider: "shruti",
      enginePath: this.enginePath,
      modelPath: this.modelPath,
      modelSha256: this.modelHash || null,
      threads: this.threads,
      timeoutMs: this.timeoutMs,
      execution: "Cactus Windows CLI 4.1.0; model is loaded for each final utterance; CLI has no documented persistent-session audio API",
      last: { ...this.last },
    };
  }

  transcribe(wav, language = "auto", vocabulary = "") {
    const request = this.transcriptionQueue.then(() => this.runTranscription(wav, language, vocabulary));
    this.transcriptionQueue = request.catch(() => {});
    return request;
  }

  async runTranscription(wav, language, vocabulary) {
    if (!new Set(["auto", "hi", "en"]).has(language)) {
      throw new Error("Shruti speech language must be auto, hi, or en.");
    }
    const audio = audioBufferFromIPC(wav);
    if (audio.length > MAX_AUDIO_BYTES || !isMonoPcm16kWav(audio)) {
      throw new Error("Shruti input must be 16 kHz mono 16-bit PCM WAV audio under 16 MiB.");
    }
    const runtime = await this.availability();
    if (!runtime.available) throw new Error(runtime.message);

    const terms = String(vocabulary || "").split(/[\r\n,]+/u).map((term) => term.trim()).filter(Boolean);
    if (terms.join(", ").length > 256) {
      throw new Error("Personal transcription vocabulary must be 256 characters or fewer.");
    }
    const scratchDirectory = await fs.mkdtemp(path.join(os.tmpdir(), "lisa-shruti-"));
    const audioPath = path.join(scratchDirectory, `${crypto.randomUUID()}.wav`);
    const keywordsPath = path.join(scratchDirectory, "keywords.txt");
    const startedAt = Date.now();
    try {
      await fs.writeFile(audioPath, audio, { flag: "wx", mode: 0o600 });
      const args = ["--model", this.modelPath, "--audio", audioPath, "--threads", String(this.threads)];
      // Shruti documentation recommends auto detection for Hindi and Hinglish.
      if (language === "en") args.push("--audio-language", "en");
      if (terms.length > 0) {
        await fs.writeFile(keywordsPath, `${terms.join("\n")}\n`, { flag: "wx", mode: 0o600 });
        args.push("--audio-keywords", keywordsPath);
      }
      const output = await this.runEngine(args);
      const result = typeof output === "string" ? { text: output, language: "", ttftMs: null, decodeTps: null } : output;
      const text = result.text;
      this.last = {
        status: "completed",
        provider: "shruti",
        startedAt: new Date(startedAt).toISOString(),
        durationMs: Date.now() - startedAt,
        ttftMs: result.ttftMs,
        decodeTps: result.decodeTps,
        language: result.language,
        transcriptChars: text.length,
        error: "",
      };
      return text;
    } catch (error) {
      this.last = {
        status: "failed",
        provider: "shruti",
        startedAt: new Date(startedAt).toISOString(),
        durationMs: Date.now() - startedAt,
        transcriptChars: 0,
        error: error.message,
      };
      throw error;
    } finally {
      await fs.rm(scratchDirectory, { recursive: true, force: true });
    }
  }

  runEngine(args) {
    return new Promise((resolve, reject) => {
      let child;
      try {
        child = this.spawnProcess(this.enginePath, args, {
          cwd: this.voiceDirectory,
          windowsHide: true,
          stdio: ["ignore", "pipe", "pipe"],
        });
      } catch (error) {
        reject(new Error(`Could not start Shruti Cactus runtime: ${error.message}`));
        return;
      }
      let stdout = "";
      let stderr = "";
      let settled = false;
      const timeout = setTimeout(() => {
        child.kill();
        finish(new Error("Shruti transcription timed out."));
      }, this.timeoutMs);
      const finish = (error, transcript) => {
        if (settled) return;
        settled = true;
        clearTimeout(timeout);
        if (error) reject(error);
        else resolve(transcript);
      };
      child.stdout.setEncoding("utf8");
      child.stderr.setEncoding("utf8");
      child.stdout.on("data", (chunk) => { stdout = (stdout + chunk).slice(-MAX_OUTPUT_BYTES); });
      child.stderr.on("data", (chunk) => { stderr = (stderr + chunk).slice(-MAX_OUTPUT_BYTES); });
      child.once("error", (error) => finish(new Error(`Could not start Shruti Cactus runtime: ${error.message}`)));
      child.once("close", (code) => {
        if (code !== 0) {
          finish(new Error(`Shruti Cactus runtime failed${stderr.trim() ? `: ${stderr.trim()}` : ` (exit ${code})`}`));
          return;
        }
        try {
          finish(null, shrutiResponseFromOutput(stdout));
        } catch (error) {
          finish(new Error(`${error.message}${stderr.trim() ? ` Runtime detail: ${stderr.trim()}` : ""}`));
        }
      });
    });
  }
}

module.exports = { ShrutiProvider, MODEL_SHA256, isMonoPcm16kWav, transcriptFromOutput, shrutiResponseFromOutput };
