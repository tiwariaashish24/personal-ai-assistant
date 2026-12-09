const { spawn } = require("node:child_process");
const path = require("node:path");
const readline = require("node:readline");
const fs = require("node:fs/promises");

const maxOutputBytes = 64 * 1024;
const maxQueuedSpeech = 16;

class VoiceRuntime {
  constructor({ onState = () => {}, spawnProcess = spawn, platform = process.platform, ttsEnabled = true } = {}) {
    this.onState = onState;
    this.spawnProcess = spawnProcess;
    this.platform = platform;
    this.ttsEnabled = ttsEnabled;
    this.environment = { ...process.env };
    this.speechProcess = null;
    this.speechQueue = [];
    this.speechPump = null;
    this.interruptedSpeech = new WeakSet();
    this.speechServerStarting = null;
    this.speechServerDead = true;
    this.speechServerReady = null;
    this.speechPending = null;
    this.sapiVoice = "";
    this.speechLast = { status: "idle" };
  }

  setTtsEnabled(enabled) {
    this.ttsEnabled = Boolean(enabled);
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
        const match = /^\s*(LISA_SAPI_VOICE|LISA_VOICE_DEBUG|GEMINI_API_KEY|GEMINI_LIVE_MODEL)\s*=\s*(.*?)\s*$/u.exec(line);
        if (match && !this.environment[match[1]]) {
          this.environment[match[1]] = match[2].replace(/^(?:'|")(.*)(?:'|")$/u, "$1");
        }
      }
    }
    this.sapiVoice = this.environment.LISA_SAPI_VOICE || "";
  }

  async availability() {
    return this.platform === "win32"
      ? { available: this.ttsEnabled, message: this.ttsEnabled ? "Windows SAPI is ready." : "Windows SAPI is disabled in one-way mode." }
      : { available: false, message: "Windows SAPI speech output is available on Windows only." };
  }

  async diagnostics() {
    return {
      ...(await this.availability()),
      ttsEnabled: this.ttsEnabled,
      speech: {
        active: Boolean(this.speechProcess || this.speechPump),
        queued: this.speechQueue.length,
        last: { ...this.speechLast },
      },
    };
  }
  speak(text) {
    if (!this.ttsEnabled) {
      return Promise.resolve();
    }
    if (this.platform !== "win32") {
      return Promise.reject(new Error("Offline SAPI speech output is available on Windows only."));
    }
    const spokenText = String(text || "").trim();
    if (!spokenText) {
      return Promise.resolve();
    }
    if (spokenText.length > 4000) {
      return Promise.reject(new Error("Speech output exceeds the 4,000 character limit."));
    }
    if (this.speechQueue.length >= maxQueuedSpeech) {
      return Promise.reject(new Error("Speech queue is full; wait for current speech to finish."));
    }
    return new Promise((resolve, reject) => {
      this.speechLast = { status: "queued", queuedAt: new Date().toISOString(), characters: spokenText.length };
      this.speechQueue.push({ text: spokenText, resolve, reject });
      this.pumpSpeech();
    });
  }

  pumpSpeech() {
    if (this.speechPump) {
      return;
    }
    const run = async () => {
      while (this.speechQueue.length > 0) {
        const item = this.speechQueue.shift();
        try {
          await this.speakOne(item.text);
          if (this.speechQueue.length === 0) {
            this.onState("Listening");
          }
          item.resolve();
        } catch (error) {
          this.onState("Listening");
          item.reject(error);
          for (const queued of this.speechQueue.splice(0)) {
            queued.reject(new Error("Speech was stopped after an earlier playback failure."));
          }
          break;
        }
      }
    };
    const pumping = run().finally(() => {
      if (this.speechPump === pumping) {
        this.speechPump = null;
      }
      if (this.speechQueue.length > 0) {
        this.pumpSpeech();
      }
    });
    this.speechPump = pumping;
  }

  // A single long-lived PowerShell host speaks every utterance, avoiding a
  // ~1s process startup per sentence. Requests are JSON lines on stdin;
  // LISA_READY/LISA_DONE/LISA_ERROR markers come back on stdout.
  static get speechServerScript() {
    return [
      "$ErrorActionPreference = 'Continue'",
      "try {",
      "  Add-Type -AssemblyName System.Speech",
      "  $synth = New-Object System.Speech.Synthesis.SpeechSynthesizer",
      "  $synth.Rate = 1",
      "  [Console]::Out.WriteLine('LISA_READY')",
      "  [Console]::Out.Flush()",
      "  while ($true) {",
      "    $line = [Console]::In.ReadLine()",
      "    if ($null -eq $line) { break }",
      "    try {",
      "      $req = $line | ConvertFrom-Json",
      "      $text = [System.Text.Encoding]::Unicode.GetString([Convert]::FromBase64String($req.text))",
      "      $voice = ''",
      "      if ($req.voice) { $voice = [System.Text.Encoding]::Unicode.GetString([Convert]::FromBase64String($req.voice)) }",
      "      if ($voice) {",
      "        try { $synth.SelectVoice($voice) } catch {}",
      "      } else {",
      "        $culture = if ($text -match '[\\u0900-\\u097F]') { 'hi' } else { 'en' }",
      "        $installed = $synth.GetInstalledVoices() | Where-Object { $_.VoiceInfo.Culture.Name.StartsWith($culture) } | Select-Object -First 1",
      "        if ($installed) { try { $synth.SelectVoice($installed.VoiceInfo.Name) } catch {} }",
      "      }",
      "      $synth.Speak($text)",
      "      [Console]::Out.WriteLine('LISA_DONE')",
      "    } catch {",
      "      [Console]::Out.WriteLine('LISA_ERROR:' + $_.Exception.Message)",
      "    }",
      "    [Console]::Out.Flush()",
      "  }",
      "  $synth.Dispose()",
      "} catch {",
      "  [Console]::Out.WriteLine('LISA_ERROR:' + $_.Exception.Message)",
      "  [Console]::Out.Flush()",
      "}",
    ].join("\n");
  }

  ensureSpeechServer() {
    if (this.platform !== "win32") {
      return Promise.reject(new Error("Offline SAPI speech output is available on Windows only."));
    }
    if (this.speechProcess && !this.speechServerDead) {
      return Promise.resolve(this.speechProcess);
    }
    if (this.speechServerStarting) {
      return this.speechServerStarting;
    }
    this.speechServerStarting = this.startSpeechServer()
      .then((child) => {
        this.speechServerStarting = null;
        return child;
      })
      .catch((error) => {
        this.speechServerStarting = null;
        throw error;
      });
    return this.speechServerStarting;
  }

  startSpeechServer() {
    return new Promise((resolve, reject) => {
      const powershell = path.join(
        this.environment.SystemRoot || "C:\\Windows",
        "System32",
        "WindowsPowerShell",
        "v1.0",
        "powershell.exe",
      );
      const encodedScript = Buffer.from(VoiceRuntime.speechServerScript, "utf16le").toString("base64");
      const child = this.spawnProcess(powershell, [
        "-NoLogo", "-NoProfile", "-NonInteractive",
        "-EncodedCommand", encodedScript,
      ], { windowsHide: true, stdio: ["pipe", "pipe", "pipe"] });
      let stderr = "";
      let settled = false;
      const fail = (error) => {
        if (settled) {
          return;
        }
        settled = true;
        this.speechServerDead = true;
        try { child.kill(); } catch {}
        reject(error);
      };
      child.stderr.setEncoding("utf8");
      child.stderr.on("data", (chunk) => {
        stderr = (stderr + chunk).slice(-maxOutputBytes);
      });
      const lines = readline.createInterface({ input: child.stdout });
      child.once("error", (error) => {
        fail(new Error(`Could not start Windows SAPI speech: ${error.message}`));
      });
      child.once("close", (code) => {
        this.speechServerDead = true;
        if (this.speechProcess === child) {
          this.speechProcess = null;
        }
        const ready = this.speechServerReady;
        if (ready && ready.child === child) {
          this.speechServerReady = null;
          ready.reject(new Error("Windows SAPI speech server exited during startup."));
        }
        const pending = this.speechPending;
        if (pending && pending.child === child) {
          this.speechPending = null;
          if (this.interruptedSpeech.has(child)) {
            this.interruptedSpeech.delete(child);
            pending.finish();
          } else {
            pending.finish(new Error(
              `Windows SAPI speech failed${stderr.trim() ? `: ${stderr.trim()}` : ` (exit ${code})`}`,
            ));
          }
        }
        if (!settled) {
          settled = true;
          reject(new Error(
            `Windows SAPI speech server exited${stderr.trim() ? `: ${stderr.trim()}` : ` (exit ${code})`}`,
          ));
        }
      });
      const readyTimeout = setTimeout(() => {
        fail(new Error("Windows SAPI speech server did not become ready."));
      }, 10000);
      this.speechServerReady = {
        child,
        resolve: (readyChild) => {
          clearTimeout(readyTimeout);
          settled = true;
          this.speechServerDead = false;
          this.speechProcess = readyChild;
          this.speechServerReady = null;
          resolve(readyChild);
        },
        reject: (error) => {
          clearTimeout(readyTimeout);
          fail(error);
        },
      };
      lines.on("line", (line) => this.handleSpeechServerLine(child, String(line).trim()));
    });
  }

  handleSpeechServerLine(child, line) {
    const ready = this.speechServerReady;
    if (line === "LISA_READY" && ready && ready.child === child) {
      ready.resolve(child);
      return;
    }
    const pending = this.speechPending;
    if (!pending || pending.child !== child) {
      return;
    }
    if (line === "LISA_DONE") {
      this.speechPending = null;
      pending.finish();
    } else if (line.startsWith("LISA_ERROR:")) {
      this.speechPending = null;
      pending.finish(new Error(line.slice("LISA_ERROR:".length).trim() || "Windows SAPI speech failed."));
    }
  }

  speakOne(spokenText) {
    const startedAt = Date.now();
    this.speechLast = { status: "speaking", startedAt: new Date(startedAt).toISOString(), characters: spokenText.length };
    const textBase64 = Buffer.from(spokenText, "utf16le").toString("base64");
    const voiceBase64 = Buffer.from(this.sapiVoice, "utf16le").toString("base64");
    const request = JSON.stringify({ text: textBase64, voice: voiceBase64 }) + "\n";

    return this.ensureSpeechServer().then((child) => {
      this.onState("Speaking");
      return new Promise((resolve, reject) => {
        let settled = false;
        const finish = (error) => {
          if (settled) {
            return;
          }
          settled = true;
          clearTimeout(timeout);
          this.speechLast = {
            ...this.speechLast,
            status: this.interruptedSpeech.has(child) ? "interrupted" : error ? "failed" : "completed",
            finishedAt: new Date().toISOString(),
            durationMs: Date.now() - startedAt,
            error: error ? error.message : "",
          };
          if (error) {
            reject(error);
          } else {
            resolve();
          }
        };
        const timeout = setTimeout(() => {
          this.interruptedSpeech.add(child);
          this.speechServerDead = true;
          try { child.kill(); } catch {}
          finish(new Error("Windows SAPI speech timed out."));
        }, Math.max(15000, Math.min(90000, spokenText.length * 120)));
        this.speechPending = { child, finish };
        try {
          child.stdin.write(request);
        } catch (error) {
          this.speechPending = null;
          finish(new Error(`Could not send text to Windows SAPI speech: ${error.message}`));
        }
      });
    });
  }

  interrupt() {
    const child = this.speechProcess;
    const queued = this.speechQueue.splice(0);
    for (const item of queued) {
      item.resolve();
    }
    if (child) {
      this.interruptedSpeech.add(child);
      this.speechServerDead = true;
      this.speechProcess = null;
      this.speechLast = { ...this.speechLast, status: "interrupting", interruptedAt: new Date().toISOString() };
      try { child.kill(); } catch {}
      this.onState("Listening");
    }
    return Boolean(child || queued.length);
  }

  close() {
    this.interrupt();
  }
}

module.exports = { VoiceRuntime };
