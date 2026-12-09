const { app, BrowserWindow, dialog, ipcMain, Menu, nativeImage, session, Tray } = require("electron");
const { spawn } = require("node:child_process");
const readline = require("node:readline");
const fs = require("node:fs/promises");
const os = require("node:os");
const path = require("node:path");
const { VoiceRuntime } = require("./voice-runtime.cjs");
const { ShrutiProvider } = require("./shruti-provider.cjs");
const { GeminiLiveBridge } = require("./gemini-live.cjs");
const voiceCore = require("./voice-core.js");
const { appendVoiceDiagnostic } = require("./voice-diagnostics.cjs");
const fsSync = require("node:fs");

const backendDirectory = path.resolve(__dirname, "..", "backend");
let mainWindow;
let workspaceDirectory;
let assistantProcess;
let pendingRequests = new Map();
let requestSeq = 0;
let tray;
let voiceRuntime;
let shrutiProvider;
let geminiBridge;
let geminiConnectPromise;
let geminiAudioFramesSent = 0;
let voiceAvailability = { available: false, message: "Voice runtime is not initialized." };
let voicePreferences = { ...voiceCore.VOICE_PREFERENCE_DEFAULTS };
let voiceState = "Offline";
let voiceDetail = "";
let restartTimer;
let restartDelay = 1000;
let isQuitting = false;
app.setName("LISA");
function debugVoice(tag, message) {
  if (["1", "true", "yes"].includes(String(voiceRuntime?.environment?.LISA_VOICE_DEBUG || "").toLowerCase())) {
    console.info(`[${tag}] ${message}`);
  }
}

function voiceDebugEnabled() {
  return ["1", "true", "yes"].includes(String(voiceRuntime?.environment?.LISA_VOICE_DEBUG || "").toLowerCase());
}
const sessionDataDirectory = path.join(
  process.env.LOCALAPPDATA || app.getPath("temp"),
  "LISA",
  "SessionData",
);
fsSync.mkdirSync(sessionDataDirectory, { recursive: true });
const diskCacheDirectory = path.join(sessionDataDirectory, "Cache");
const gpuCacheDirectory = path.join(sessionDataDirectory, "GPUCache");
fsSync.mkdirSync(diskCacheDirectory, { recursive: true });
fsSync.mkdirSync(gpuCacheDirectory, { recursive: true });
app.setPath("sessionData", sessionDataDirectory);
app.commandLine.appendSwitch("disk-cache-dir", diskCacheDirectory);
app.commandLine.appendSwitch("gpu-cache-dir", gpuCacheDirectory);
const singleInstanceLock = app.requestSingleInstanceLock();

if (!singleInstanceLock) {
  app.quit();
}

function setVoiceState(state, detail = "") {
  voiceState = state;
  voiceDetail = detail;
  if (mainWindow && !mainWindow.isDestroyed()) {
    mainWindow.webContents.send("lisa:voice-state", { state, detail });
  }
  updateTrayMenu();
}

function updateTrayMenu() {
  if (!tray) {
    return;
  }
  const menu = Menu.buildFromTemplate([
    { label: `LISA — ${voiceState}`, enabled: false },
    ...(voiceDetail ? [{ label: voiceDetail, enabled: false }] : []),
    { type: "separator" },
    { label: "Open dashboard", click: showDashboard },
    {
      label: voicePreferences.listeningEnabled ? "Pause listening" : "Resume listening",
      click: () => toggleVoicePreference(voicePreferences.listeningEnabled ? "pause" : "resume"),
    },
    {
      label: voicePreferences.muted ? "Unmute microphone" : "Mute microphone",
      click: () => toggleVoicePreference(voicePreferences.muted ? "unmute" : "mute"),
    },
    {
      label: "Start at login",
      type: "checkbox",
      checked: voicePreferences.startAtLogin,
      click: (item) => {
        try {
          updateLoginStartup(item.checked);
        } catch (error) {
          setVoiceState("Error", `Could not update login startup: ${error.message}`);
          return;
        }
        voicePreferences.startAtLogin = item.checked;
        void saveVoicePreferences();
        updateTrayMenu();
      },
    },
    { type: "separator" },
    {
      label: "Exit LISA", click: () => {
        isQuitting = true;
        app.quit();
      }
    },
  ]);
  tray.setContextMenu(menu);
  tray.setToolTip(`LISA — ${voiceState}`);
}

function updateLoginStartup(openAtLogin) {
  const args = ["--background"];
  if (!app.isPackaged) {
    args.unshift(app.getAppPath());
  }
  app.setLoginItemSettings({
    openAtLogin,
    path: process.execPath,
    args,
  });
}

function createTray() {
  const image = nativeImage.createFromDataURL(
    "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAYAAAAf8/9hAAAAO0lEQVR4nGNgoDYQX3D2Pz5MkWa8hhCrGash2BSgA7yGjBqAagBMMUUGYAO0NYDihESVpEysIXg1kwMA/03mkTBDn5AAAAAASUVORK5CYII=",
  );
  tray = new Tray(image);
  tray.on("click", showDashboard);
  updateTrayMenu();
}

function showDashboard() {
  if (!mainWindow || mainWindow.isDestroyed()) {
    createWindow();
  }
  mainWindow.show();
  mainWindow.focus();
}

function sendVoiceAction(action) {
  if (mainWindow && !mainWindow.isDestroyed()) {
    mainWindow.webContents.send("lisa:voice-action", action);
  }
}

function audioBufferFromVoiceIPC(audio) {
  if (Buffer.isBuffer(audio)) {
    return audio;
  }
  if (audio instanceof ArrayBuffer) {
    return Buffer.from(audio);
  }
  if (ArrayBuffer.isView(audio)) {
    return Buffer.from(audio.buffer, audio.byteOffset, audio.byteLength);
  }
  return null;
}

function sendGeminiEvent(event) {
  if (voiceDebugEnabled() &&
    (event?.type === "user-transcript" || event?.type === "assistant-transcript") && event.final) {
    const tag = event.type === "user-transcript" ? "TRANSCRIPT" : "GEMINI";
    const text = voiceCore.sanitizeTranscript(event.text) || "(empty)";
    console.info(`[${tag}] ${event.type === "assistant-transcript" ? `LISA: ${text}` : text}`);
  }
  if (mainWindow && !mainWindow.isDestroyed()) {
    mainWindow.webContents.send("lisa:gemini-event", event);
  }
}

function geminiConfiguration() {
  const environment = voiceRuntime?.environment || process.env;
  const apiKey = String(environment.GEMINI_API_KEY || "").trim();
  const model = String(environment.GEMINI_LIVE_MODEL || "").trim();
  return { apiKey, model };
}

function geminiStatus() {
  const { apiKey, model } = geminiConfiguration();
  return {
    configured: Boolean(apiKey),
    model: model || "gemini-3.8-live",
    engine: voicePreferences.voiceEngine || "auto",
    state: geminiBridge?.status.state || "idle",
  };
}

function ensureGeminiBridge() {
  const { apiKey, model } = geminiConfiguration();
  if (!apiKey) {
    throw new Error("GEMINI_API_KEY is not configured in .env.");
  }
  if (!geminiBridge) {
    geminiBridge = new GeminiLiveBridge({
      apiKey,
      model: model || undefined,
      onEvent: (event) => sendGeminiEvent(event),
      onFunctionCall: async (command) => {
        const result = await executeCommand(command, false, { spoken: true });
        return result?.output || "Command completed.";
      },
    });
  }
  return geminiBridge;
}

async function startGeminiSession() {
  if (voicePreferences.voiceEngine === "offline") {
    return { ok: false, reason: "offline", message: "Gemini Live is disabled by the voice engine setting." };
  }
  if (geminiConnectPromise) {
    return geminiConnectPromise;
  }
  geminiConnectPromise = (async () => {
    const bridge = ensureGeminiBridge();
    const status = await bridge.connect();
    debugVoice("GEMINI", `Connected using ${status.model || "configured model"}`);
    return { ok: true, ...status };
  })().finally(() => {
    geminiConnectPromise = null;
  });
  return geminiConnectPromise;
}

function stopGeminiSession() {
  geminiBridge?.close();
  geminiBridge = null;
}

async function toggleVoicePreference(action) {
  try {
    await setVoicePreference(action);
    sendVoiceAction(action);
  } catch (error) {
    setVoiceState("Error", `Could not update microphone setting: ${error.message}`);
  }
}

function preferencesPath() {
  return path.join(app.getPath("userData"), "preferences.json");
}

function voiceDiagnosticsPath() {
  return path.join(app.getPath("userData"), "voice-diagnostics.log");
}

async function writeVoiceDiagnostic(event, record) {
  checkTrustedWindow(event);
  await appendVoiceDiagnostic(voiceDiagnosticsPath(), record);
}

async function loadVoicePreferences() {
  try {
    const saved = JSON.parse(await fs.readFile(preferencesPath(), "utf8"));
    voicePreferences = voiceCore.normalizeVoicePreferences(saved);
  } catch (error) {
    if (error.code !== "ENOENT") {
      console.error(`Could not load LISA preferences: ${error.message}`);
    }
  }
}

async function saveVoicePreferences({ strict = false } = {}) {
  try {
    await fs.mkdir(app.getPath("userData"), { recursive: true });
    await fs.writeFile(preferencesPath(), JSON.stringify(voicePreferences, null, 2), { mode: 0o600 });
  } catch (error) {
    console.error(`Could not save LISA preferences: ${error.message}`);
    if (strict) {
      throw new Error(`Could not save LISA preferences: ${error.message}`);
    }
  }
  updateTrayMenu();
}

async function updateVoiceSetting(key, value) {
  const previous = voicePreferences;
  const next = voiceCore.updateVoicePreference(previous, key, value);
  if (key === "startAtLogin") {
    updateLoginStartup(value);
  }
  if (key === "communicationMode" && voiceRuntime?.setTtsEnabled) {
    voiceRuntime.setTtsEnabled(value === "two-way");
  }
  voicePreferences = next;
  try {
    await saveVoicePreferences({ strict: true });
  } catch (error) {
    voicePreferences = previous;
    if (key === "startAtLogin") {
      updateLoginStartup(previous.startAtLogin);
    }
    throw error;
  }
  return { ...voicePreferences };
}

function setVoicePreference(action) {
  switch (action) {
    case "resume":
      return updateVoiceSetting("listeningEnabled", true);
    case "pause":
      return updateVoiceSetting("listeningEnabled", false);
    case "mute":
      return updateVoiceSetting("muted", true);
    case "unmute":
      return updateVoiceSetting("muted", false);
    default:
      throw new Error("Unsupported microphone action.");
  }
}

function checkTrustedWindow(event) {
  if (!mainWindow || event.sender !== mainWindow.webContents) {
    throw new Error("Untrusted voice control request.");
  }
}

async function transcribeAudio(event, audio, language) {
  checkTrustedWindow(event);
  const startedAt = Date.now();
  try {
    const transcript = await shrutiProvider.transcribe(
      audio,
      language,
      voicePreferences.transcriptionVocabulary,
    );
    const terminalTranscript = voiceCore.sanitizeTranscript(transcript);
    const last = shrutiProvider.last || {};
    if (voiceDebugEnabled()) {
      console.info(`[SHRUTI] Completed in ${last.durationMs ?? Date.now() - startedAt} ms${Number.isFinite(last.ttftMs) ? `; first token ${last.ttftMs} ms` : ""}`);
      console.info(`[TRANSCRIPT] ${terminalTranscript || "(empty)"}`);
    }
    return {
      text: transcript || "",
      totalMs: Date.now() - startedAt,
      cactusMs: Number.isFinite(last.durationMs) ? last.durationMs : null,
      ttftMs: Number.isFinite(last.ttftMs) ? last.ttftMs : null,
      decodeTps: Number.isFinite(last.decodeTps) ? last.decodeTps : null,
      provider: "shruti",
    };
  } catch (error) {
    setVoiceState("Error", error.message);
    throw error;
  }
}

async function speakText(event, text, options = {}) {
  checkTrustedWindow(event);
  if (!voiceRuntime) {
    return;
  }
  const allowTwoWay = voicePreferences.communicationMode === "two-way" || Boolean(options?.conversational) || Boolean(options?.force);
  if (!allowTwoWay) {
    return;
  }
  const prevTts = voiceRuntime.ttsEnabled;
  if (!prevTts) {
    voiceRuntime.setTtsEnabled(true);
  }
  try {
    debugVoice("TTS", "Speaking");
    await voiceRuntime.speak(text);
  } finally {
    if (!prevTts && voicePreferences.communicationMode !== "two-way") {
      voiceRuntime.setTtsEnabled(false);
    }
  }
}

function scheduleAssistantRestart() {
  if (isQuitting || restartTimer) {
    return;
  }
  const delay = restartDelay;
  restartDelay = Math.min(restartDelay * 2, 30000);
  restartTimer = setTimeout(() => {
    restartTimer = undefined;
    if (!isQuitting && !assistantProcess) {
      startAssistant();
    }
  }, delay);
}

function rejectPendingRequests(message) {
  const pending = Array.from(pendingRequests.values());
  pendingRequests.clear();
  for (const request of pending) {
    request.reject(new Error(message));
  }
}

function resolvePrebuiltBackend() {
  if (!app.isPackaged) {
    return "";
  }
  const exeName = process.platform === "win32" ? "lisa.exe" : "lisa";
  const exePath = path.join(backendDirectory, exeName);
  return fsSync.existsSync(exePath) ? exePath : "";
}

function resolveGoExecutable() {
  const executableName = process.platform === "win32" ? "go.exe" : "go";
  const candidates = [];
  if (process.env.GOROOT) {
    candidates.push(path.join(process.env.GOROOT, "bin", executableName));
  }
  if (process.platform === "win32") {
    const programFiles = process.env.ProgramFiles || "C:\\Program Files";
    const programFilesX86 = process.env["ProgramFiles(x86)"] || "C:\\Program Files (x86)";
    const localAppData = process.env.LOCALAPPDATA || "";
    const userProfile = process.env.USERPROFILE || "";
    candidates.push(
      path.join(programFiles, "Go", "bin", "go.exe"),
      path.join(programFilesX86, "Go", "bin", "go.exe"),
      path.join(localAppData, "LISA", "go", "bin", "go.exe"),
      path.join(userProfile, "sdk", "go", "bin", "go.exe"),
    );
  }
  for (const directory of (process.env.PATH || "").split(path.delimiter)) {
    if (directory) {
      candidates.push(path.join(directory, executableName));
    }
  }
  return candidates.find((candidate) => candidate && fsSync.existsSync(candidate)) || "";
}

function startAssistant() {
  if (assistantProcess) {
    return assistantProcess;
  }
  if (restartTimer) {
    clearTimeout(restartTimer);
    restartTimer = undefined;
  }

  const prebuiltExe = resolvePrebuiltBackend();
  const goExecutable = prebuiltExe ? "" : resolveGoExecutable();
  if (!prebuiltExe && !goExecutable) {
    const error = new Error("Go is not installed and lisa.exe was not found.");
    rejectPendingRequests(`Could not start the Go assistant: ${error.message}`);
    setVoiceState("Error", `Go assistant failed to start: ${error.message}`);
    scheduleAssistantRestart();
    return undefined;
  }

  const spawnCmd = prebuiltExe || goExecutable;
  const spawnArgs = prebuiltExe
    ? ["-stdio", "-workspace", workspaceDirectory]
    : ["run", "./cmd/lisa", "-stdio", "-workspace", workspaceDirectory];
  const goBin = goExecutable ? path.dirname(goExecutable) : "";
  const child = spawn(
    spawnCmd,
    spawnArgs,
    {
      cwd: backendDirectory,
      stdio: ["pipe", "pipe", "pipe"],
      windowsHide: true,
      env: goBin
        ? {
          ...process.env,
          GOROOT: path.resolve(goBin, ".."),
          PATH: `${goBin}${path.delimiter}${process.env.PATH || ""}`,
        }
        : process.env,
    },
  );
  assistantProcess = child;

  const output = readline.createInterface({ input: child.stdout });
  output.on("line", (line) => {
    let response;
    try {
      response = JSON.parse(line);
    } catch (error) {
      console.error(`Invalid assistant response: ${error.message}`);
      return;
    }
    if (response.event === "task_update") {
      if (mainWindow && !mainWindow.isDestroyed()) {
        mainWindow.webContents.send("lisa:task-event", response.data);
      }
      return;
    }
    const reqId = response.id;
    const request = reqId
      ? pendingRequests.get(reqId)
      : pendingRequests.values().next().value;
    if (!request) {
      return;
    }
    if (response.stream === true) {
      if (request.onStream && typeof response.delta === "string") {
        try {
          request.onStream(response.delta);
        } catch (error) {
          request.streamError = new Error(`Could not forward streaming response: ${error.message}`);
          request.onStream = undefined;
        }
      }
      return;
    }
    pendingRequests.delete(request.id);
    if (request.streamError) {
      setVoiceState("Error", request.streamError.message);
      request.reject(request.streamError);
    } else if (response.error) {
      request.reject(new Error(response.error));
    } else {
      request.resolve(response);
    }
  });

  let backendStderr = "";
  child.stderr.setEncoding("utf8");
  child.stderr.on("data", (message) => {
    backendStderr = (backendStderr + message).slice(-500);
    console.error(`[LISA backend] ${message.trimEnd()}`);
  });
  child.on("error", (error) => {
    if (assistantProcess === child) {
      assistantProcess = undefined;
      rejectPendingRequests(`Could not start the Go assistant: ${error.message}`);
      setVoiceState("Error", `Go assistant failed to start: ${error.message}`);
      scheduleAssistantRestart();
    }
  });
  child.on("close", (code) => {
    if (assistantProcess === child) {
      assistantProcess = undefined;
      rejectPendingRequests(`The Go assistant stopped${code === null ? "" : ` (exit ${code})`}.`);
      if (!isQuitting) {
        setVoiceState("Error", "Go assistant stopped; restarting in the background.");
        scheduleAssistantRestart();
      }
    }
  });
  child.once("spawn", () => {
    restartDelay = 1000;
  });
  return child;
}

function sendAssistantRequest(request, onStream) {
  const child = startAssistant();
  if (!child) {
    return Promise.reject(new Error("Could not start the Go assistant."));
  }
  const id = `req-${++requestSeq}`;
  const payload = { ...request, id };
  return new Promise((resolve, reject) => {
    pendingRequests.set(id, { id, resolve, reject, onStream });
    child.stdin.write(`${JSON.stringify(payload)}\n`, (error) => {
      if (!error) {
        return;
      }
      pendingRequests.delete(id);
      reject(new Error(`Could not send command to the Go assistant: ${error.message}`));
    });
  });
}

async function executeCommand(command, stream = false, options = {}) {
  if (typeof command !== "string" || command.trim() === "" || command.length > 4096) {
    throw new Error("Enter a command up to 4096 characters long.");
  }
  if (typeof stream !== "boolean") {
    throw new Error("The streaming option must be a boolean.");
  }
  if (options?.spoken === true) debugVoice("IPC", `Command dispatch: ${voiceCore.sanitizeTranscript(command)}`);
  let result;
  try {
    result = await sendAssistantRequest(
      { command, stream, skipDedup: Boolean(options?.skipDedup) },
      stream ? (delta) => {
        if (mainWindow && !mainWindow.isDestroyed()) {
          mainWindow.webContents.send("lisa:assistant-delta", { delta });
        }
      } : undefined,
    );
  } catch (error) {
    if (options?.spoken === true) debugVoice("GO", `Command failed: ${voiceCore.sanitizeTranscript(error.message)}`);
    throw error;
  }
  if (options?.spoken === true) debugVoice("GO", "Command executed successfully");
  if (!result.confirmation) {
    return result;
  }
  if (mainWindow && !mainWindow.isDestroyed()) {
    mainWindow.webContents.send("lisa:task-event", {
      id: `confirm-${Date.now()}`,
      command: result.confirmation,
      status: "permission_required",
    });
  }
  const confirmation = await dialog.showMessageBox(mainWindow, {
    type: "warning",
    title: "Confirm LISA action",
    message: result.confirmation,
    detail: "LISA will only perform the action described above after you approve it.",
    buttons: ["Cancel", "Confirm"],
    defaultId: 0,
    cancelId: 0,
    noLink: true,
  });
  if (confirmation.response !== 1) {
    await sendAssistantRequest({ command, cancelConfirmation: true });
    return { output: "Cancelled. No changes were made." };
  }
  return sendAssistantRequest({ command, confirmed: true, skipDedup: true });
}

function isTrustedWindow(event) {
  return mainWindow && event.sender === mainWindow.webContents;
}

function cpuTimesSnapshot() {
  const cpus = os.cpus();
  return cpus.reduce((totals, cpu) => {
    for (const [mode, milliseconds] of Object.entries(cpu.times)) {
      totals[mode] += milliseconds;
    }
    return totals;
  }, { user: 0, nice: 0, sys: 0, idle: 0, irq: 0 });
}

function queryNvidiaGpu() {
  return new Promise((resolve) => {
    let stdout = "";
    let stderr = "";
    let settled = false;
    const finish = (result) => {
      if (settled) {
        return;
      }
      settled = true;
      clearTimeout(timeout);
      resolve(result);
    };
    const child = spawn("nvidia-smi", [
      "--query-gpu=name,memory.total,memory.used,utilization.gpu",
      "--format=csv,noheader,nounits",
    ], { windowsHide: true, stdio: ["ignore", "pipe", "pipe"] });
    const timeout = setTimeout(() => {
      child.kill();
      finish({ available: false, error: "nvidia-smi did not respond within 3 seconds." });
    }, 3000);
    child.stdout.setEncoding("utf8");
    child.stderr.setEncoding("utf8");
    child.stdout.on("data", (chunk) => {
      stdout = (stdout + chunk).slice(-4096);
    });
    child.stderr.on("data", (chunk) => {
      stderr = (stderr + chunk).slice(-4096);
    });
    child.once("error", (error) => {
      finish({ available: false, error: `Could not query NVIDIA GPU metrics: ${error.message}` });
    });
    child.once("close", (code) => {
      if (code !== 0) {
        finish({
          available: false,
          error: `nvidia-smi exited with code ${code}${stderr.trim() ? `: ${stderr.trim()}` : ""}`,
        });
        return;
      }
      const [name, totalMiB, usedMiB, utilizationPercent] = stdout.trim().split(",").map((value) => value.trim());
      const values = [Number(totalMiB), Number(usedMiB), Number(utilizationPercent)];
      if (!name || values.some((value) => !Number.isFinite(value))) {
        finish({ available: false, error: "nvidia-smi returned incomplete GPU metrics." });
        return;
      }
      finish({
        available: true,
        name,
        totalMiB: values[0],
        usedMiB: values[1],
        utilizationPercent: values[2],
      });
    });
  });
}

async function getPerformanceDiagnostics() {
  const start = Date.now();
  const cpuBefore = cpuTimesSnapshot();
  const processCpuBefore = process.cpuUsage();
  await new Promise((resolve) => setTimeout(resolve, 400));
  const elapsedMs = Date.now() - start;
  const cpuAfter = cpuTimesSnapshot();
  const processCpuAfter = process.cpuUsage(processCpuBefore);
  const totalCpuDelta = Object.values(cpuAfter).reduce((total, value) => total + value, 0) -
    Object.values(cpuBefore).reduce((total, value) => total + value, 0);
  const idleCpuDelta = cpuAfter.idle - cpuBefore.idle;
  const appProcesses = app.getAppMetrics().map((metric) => ({
    type: metric.type,
    pid: metric.pid,
    cpuPercent: Number(metric.cpu.percentCPUUsage.toFixed(1)),
    workingSetMiB: Number((metric.memory.workingSetSize / 1024).toFixed(1)),
  }));
  const gpu = await queryNvidiaGpu();
  return {
    measuredAt: new Date().toISOString(),
    systemCpuPercent: totalCpuDelta > 0
      ? Number((100 * (1 - idleCpuDelta / totalCpuDelta)).toFixed(1))
      : 0,
    mainProcessCpuPercent: Number((
      100 * (processCpuAfter.user + processCpuAfter.system) / (elapsedMs * 1000)
    ).toFixed(1)),
    systemMemoryMiB: {
      total: Math.round(os.totalmem() / (1024 * 1024)),
      used: Math.round((os.totalmem() - os.freemem()) / (1024 * 1024)),
    },
    appProcesses,
    gpu,
  };
}

function registerIPC() {
  ipcMain.handle("lisa:execute", (event, command, stream, options) => {
    if (!isTrustedWindow(event)) {
      throw new Error("Untrusted command request.");
    }
    return executeCommand(command, stream, options);
  });
  ipcMain.handle("lisa:cancel-all", (event) => {
    if (!isTrustedWindow(event)) {
      throw new Error("Untrusted cancel request.");
    }
    return sendAssistantRequest({ command: "cancel all", cancelAll: true });
  });
  ipcMain.handle("lisa:clear-conversation", (event) => {
    if (!isTrustedWindow(event)) {
      throw new Error("Untrusted conversation request.");
    }
    return sendAssistantRequest({ clearConversation: true });
  });
  ipcMain.handle("lisa:workspace", (event) => {
    if (!isTrustedWindow(event)) {
      throw new Error("Untrusted workspace request.");
    }
    return workspaceDirectory;
  });
  ipcMain.handle("lisa:integrations", async (event) => {
    if (!isTrustedWindow(event)) {
      throw new Error("Untrusted integrations request.");
    }
    return sendAssistantRequest({ command: "integrations" });
  });
  ipcMain.handle("lisa:window-mode", (event, mode) => {
    if (!isTrustedWindow(event)) {
      throw new Error("Untrusted window request.");
    }
    if (!mainWindow || mainWindow.isDestroyed()) {
      return { mode };
    }
    if (mode === "fullscreen") {
      mainWindow.setFullScreen(true);
    } else if (mode === "compact") {
      mainWindow.setFullScreen(false);
      mainWindow.setSize(540, 720);
      mainWindow.center();
    } else if (mode === "windowed") {
      mainWindow.setFullScreen(false);
      mainWindow.setSize(1000, 760);
      mainWindow.center();
    } else {
      throw new Error("Unsupported window mode.");
    }
    return { mode };
  });
  ipcMain.handle("lisa:choose-workspace", async (event) => {
    if (!isTrustedWindow(event)) {
      throw new Error("Untrusted workspace request.");
    }
    const result = await dialog.showOpenDialog(mainWindow, {
      title: "Choose LISA workspace",
      properties: ["openDirectory", "createDirectory"],
    });
    if (result.canceled || result.filePaths.length === 0) {
      return workspaceDirectory;
    }

    workspaceDirectory = result.filePaths[0];
    if (assistantProcess) {
      const previousProcess = assistantProcess;
      assistantProcess = undefined;
      rejectPendingRequests("The workspace changed. Please retry the command.");
      previousProcess.kill();
    }
    return workspaceDirectory;
  });
  ipcMain.handle("lisa:voice-settings", async (event) => {
    checkTrustedWindow(event);
    return {
      ...voicePreferences,
      state: voiceState,
      detail: voiceDetail,
      runtime: await shrutiProvider.diagnostics(),
      speechRuntime: await voiceRuntime.diagnostics(),
      diagnosticLogPath: voiceDiagnosticsPath(),
      gemini: geminiStatus(),
      voiceDebug: voiceDebugEnabled(),
    };
  });
  ipcMain.handle("lisa:voice-setting", async (event, key, value) => {
    checkTrustedWindow(event);
    const updated = await updateVoiceSetting(key, value);
    if (key === "voiceEngine" && value !== "auto") {
      stopGeminiSession();
    }
    return {
      ...updated,
      runtime: await shrutiProvider.diagnostics(),
      speechRuntime: await voiceRuntime.diagnostics(),
      gemini: geminiStatus(),
      voiceDebug: voiceDebugEnabled(),
    };
  });
  ipcMain.handle("lisa:voice-control", async (event, action) => {
    checkTrustedWindow(event);
    await setVoicePreference(action);
    sendVoiceAction(action);
    return { ...voicePreferences };
  });
  ipcMain.handle("lisa:voice-transcribe", transcribeAudio);
  ipcMain.handle("lisa:voice-speak", speakText);
  ipcMain.handle("lisa:gemini-start", async (event) => {
    checkTrustedWindow(event);
    return startGeminiSession();
  });
  ipcMain.handle("lisa:gemini-audio-probe", (event, audio) => {
    checkTrustedWindow(event);
    const buffer = audioBufferFromVoiceIPC(audio);
    if (!buffer || buffer.byteLength === 0 || buffer.byteLength > 64 * 1024) {
      throw new Error("Gemini audio probe must be a non-empty PCM16 buffer under 64 KiB.");
    }
    if (!geminiBridge?.sendAudio(buffer)) {
      throw new Error("Gemini Live did not accept the audio probe. Check that its session is ready.");
    }
    debugVoice("GEMINI", `Audio transport probe accepted (${buffer.byteLength} bytes of silence)`);
    return { ok: true, bytes: buffer.byteLength };
  });
  ipcMain.handle("lisa:gemini-stop", (event) => {
    checkTrustedWindow(event);
    stopGeminiSession();
    return { ok: true };
  });
  ipcMain.on("lisa:gemini-audio", (event, audio) => {
    if (!isTrustedWindow(event)) {
      return;
    }
    const buffer = audioBufferFromVoiceIPC(audio);
    if (!buffer || buffer.byteLength === 0 || buffer.byteLength > 512 * 1024) {
      sendGeminiEvent({ type: "audio-send-failed", message: "Invalid or oversized Gemini audio frame." });
      return;
    }
    if (!geminiBridge) {
      sendGeminiEvent({
        type: "audio-send-failed",
        message: "Gemini Live session is not available.",
      });
      return;
    }
    if (geminiBridge.sendAudio(buffer)) {
      geminiAudioFramesSent += 1;
      if (geminiAudioFramesSent % 50 === 0) {
        debugVoice("GEMINI", `${geminiAudioFramesSent} audio frames accepted by the live session`);
      }
    } else {
      sendGeminiEvent({ type: "audio-send-failed", message: "Gemini Live did not accept the audio frame; check session status." });
    }
  });
  ipcMain.handle("lisa:voice-diagnostic-log", writeVoiceDiagnostic);
  ipcMain.handle("lisa:voice-interrupt", (event) => {
    checkTrustedWindow(event);
    return voiceRuntime.interrupt();
  });
  ipcMain.handle("lisa:media-duck", (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ command: "media duck", skipDedup: true });
  });
  ipcMain.handle("lisa:media-restore", (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ command: "media restore", skipDedup: true });
  });
  ipcMain.handle("lisa:media-state", (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ command: "media status", skipDedup: true });
  });
  ipcMain.handle("lisa:ai-status", async (event) => {
    checkTrustedWindow(event);
    const result = await sendAssistantRequest({ command: "ai status", skipDedup: true });
    return result?.data?.ai || { available: false, message: result?.output || "AI status unavailable." };
  });
  ipcMain.handle("lisa:tasks", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ command: "tasks" });
  });
  ipcMain.handle("lisa:notifications", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ command: "notifications" });
  });
  ipcMain.handle("lisa:diagnostics", async (event) => {
    checkTrustedWindow(event);
    return getPerformanceDiagnostics();
  });
  ipcMain.handle("lisa:voice-diagnostics-export", async (event, report = {}) => {
    checkTrustedWindow(event);
    const finite = (value) => Number.isFinite(value) ? value : null;
    const integer = (value) => Number.isSafeInteger(value) && value >= 0 ? value : null;
    const source = report && typeof report === "object" ? report : {};
    const mic = source.microphone && typeof source.microphone === "object" ? source.microphone : {};
    const audio = source.audio && typeof source.audio === "object" ? source.audio : {};
    const providers = source.providers && typeof source.providers === "object" ? source.providers : {};
    const latency = source.latency && typeof source.latency === "object" ? source.latency : {};
    const safeReport = {
      exportedAt: new Date().toISOString(),
      voiceState: ["Offline", "Listening", "Speaking", "Executing", "Sleep", "Error", "Stopped"].includes(source.voiceState)
        ? source.voiceState : "unknown",
      listening: source.listening === true,
      communicationMode: ["one-way", "two-way"].includes(source.communicationMode) ? source.communicationMode : "unknown",
      voiceEngine: ["auto", "offline", "online"].includes(source.voiceEngine) ? source.voiceEngine : "unknown",
      microphone: {
        active: mic.active === true,
        muted: mic.muted === true,
        sampleRate: integer(mic.sampleRate),
        channelCount: integer(mic.channelCount),
        echoCancellation: typeof mic.echoCancellation === "boolean" ? mic.echoCancellation : null,
        noiseSuppression: typeof mic.noiseSuppression === "boolean" ? mic.noiseSuppression : null,
        autoGainControl: typeof mic.autoGainControl === "boolean" ? mic.autoGainControl : null,
      },
      audio: {
        workletFrames: integer(audio.workletFrames),
        capturedSamples: integer(audio.capturedSamples),
        audioGaps: integer(audio.audioGaps),
        reorderedAudioFrames: integer(audio.reorderedAudioFrames),
        clippedRatio: finite(audio.clippedRatio),
      },
      providers: {
        shruti: ["idle", "completed", "failed"].includes(providers.shruti) ? providers.shruti : "unknown",
        geminiConfigured: providers.geminiConfigured === true,
        geminiState: ["idle", "connecting", "ready", "closed", "error", "timeout"].includes(providers.geminiState)
          ? providers.geminiState : "unknown",
      },
      latency: Object.fromEntries([
        "recordingMs", "preprocessingMs", "decoderMs", "cactusMs", "ttftMs", "transcriptionMs",
        "routeMs", "execMs", "firstAiTokenMs",
      ].map((key) => [key, finite(latency[key])])),
      privacy: "Transcript text, microphone names, vocabulary, file paths, and credentials are excluded.",
    };
    const filename = `lisa-voice-diagnostics-${new Date().toISOString().replace(/[:.]/gu, "-")}.json`;
    const choice = await dialog.showSaveDialog(mainWindow, {
      title: "Export sanitized LISA voice diagnostics",
      defaultPath: path.join(app.getPath("documents"), filename),
      filters: [{ name: "JSON diagnostics", extensions: ["json"] }],
    });
    if (choice.canceled || !choice.filePath) return { saved: false };
    await fs.writeFile(choice.filePath, JSON.stringify(safeReport, null, 2), { encoding: "utf8", flag: "w" });
    return { saved: true, filePath: choice.filePath };
  });
  ipcMain.handle("lisa:voice-diagnostics", async (event) => {
    checkTrustedWindow(event);
    return {
      voice: { state: voiceState, detail: voiceDetail },
      runtime: shrutiProvider ? await shrutiProvider.diagnostics() : { available: false, message: "Shruti provider is not initialized." },
      backend: {
        connected: Boolean(assistantProcess),
        pid: assistantProcess?.pid || null,
        pendingRequests: pendingRequests.size,
      },
    };
  });
  ipcMain.on("lisa:voice-state", (event, update) => {
    if (!mainWindow || event.sender !== mainWindow.webContents ||
      !update || typeof update.state !== "string") {
      return;
    }
    const allowed = new Set([
      "Standby", "Listening", "Command Detected", "Executing", "Thinking", "Speaking",
      "Working in background", "Stopped", "Sleep", "Offline", "Error",
    ]);
    if (allowed.has(update.state)) {
      setVoiceState(update.state, String(update.detail || ""));
    }
  });
}

function createWindow() {
  const startHidden = process.argv.includes("--background");
  mainWindow = new BrowserWindow({
    width: 1000,
    height: 760,
    minWidth: 360,
    minHeight: 600,
    show: false,
    backgroundColor: "#080d19",
    autoHideMenuBar: true,
    title: "LISA",
    webPreferences: {
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
      backgroundThrottling: false,
      preload: path.join(__dirname, "preload.cjs"),
    },
  });

  mainWindow.webContents.setWindowOpenHandler(() => ({ action: "deny" }));
  if (process.env.LISA_RENDERER_URL) {
    mainWindow.loadURL(process.env.LISA_RENDERER_URL);
  } else {
    mainWindow.loadFile(path.join(__dirname, "out", "index.html"));
  }
  mainWindow.once("ready-to-show", () => {
    if (!startHidden) {
      mainWindow.show();
    }
  });
  mainWindow.on("close", (event) => {
    if (!isQuitting) {
      event.preventDefault();
      mainWindow.hide();
    }
  });
  mainWindow.on("show", () => {
    mainWindow.webContents.send("lisa:voice-state", { state: voiceState, detail: voiceDetail });
  });
  mainWindow.on("closed", () => {
    mainWindow = undefined;
  });
}

if (singleInstanceLock) {
  app.on("second-instance", () => showDashboard());
  app.whenReady().then(async () => {
    await loadVoicePreferences();
    workspaceDirectory = path.join(app.getPath("documents"), "LISA");
    await fs.mkdir(workspaceDirectory, { recursive: true });

    voiceRuntime = new VoiceRuntime({
      ttsEnabled: voicePreferences.communicationMode === "two-way",
      onState: (state) => {
        const onlineAvailable = voicePreferences.voiceEngine !== "offline" &&
          geminiBridge?.status.state === "ready";
        const nextState = !voiceAvailability.available && !onlineAvailable ? "Offline"
          : voicePreferences.listeningEnabled && !voicePreferences.muted ? "Listening" : "Sleep";
        setVoiceState(nextState);
      },
    });
    const voiceConfigPaths = [
      path.resolve(__dirname, "..", ".env"),
      path.join(__dirname, ".env"),
    ];
    const voiceDirectory = path.join(app.getPath("appData"), "LISA", "voice");
    shrutiProvider = new ShrutiProvider({ voiceDirectory });
    await Promise.all([
      voiceRuntime.initialize(voiceConfigPaths),
      shrutiProvider.initialize(voiceConfigPaths),
    ]);
    voiceAvailability = await shrutiProvider.availability();
    if (!voiceAvailability.available) {
      setVoiceState("Offline", voiceAvailability.message);
    }

    if (process.platform === "win32") {
      try {
        updateLoginStartup(voicePreferences.startAtLogin);
      } catch (error) {
        console.error(`Could not configure Windows login startup: ${error.message}`);
        setVoiceState("Error", `Login startup could not be configured: ${error.message}`);
      }
    }
    await saveVoicePreferences();

    session.defaultSession.setPermissionRequestHandler((webContents, permission, callback) => {
      callback(permission === "media" && mainWindow !== undefined && webContents === mainWindow.webContents);
    });
    session.defaultSession.setPermissionCheckHandler((webContents, permission) => {
      return permission === "media" && mainWindow !== undefined && webContents === mainWindow.webContents;
    });

    registerIPC();
    createTray();
    createWindow();
    startAssistant();
    app.on("activate", showDashboard);
  }).catch((error) => {
    setVoiceState("Error", `LISA could not initialize: ${error.message}`);
    dialog.showErrorBox("LISA startup failed", error.message);
  });

  app.on("before-quit", () => {
    isQuitting = true;
    if (restartTimer) {
      clearTimeout(restartTimer);
      restartTimer = undefined;
    }
    rejectPendingRequests("LISA is exiting.");
    if (geminiBridge) {
      stopGeminiSession();
    }
    if (voiceRuntime) {
      voiceRuntime.close();
    }
    if (assistantProcess) {
      assistantProcess.kill();
      assistantProcess = undefined;
    }
    if (tray) {
      tray.destroy();
      tray = undefined;
    }
  });

  app.on("window-all-closed", () => { });
}
