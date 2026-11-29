const { app, BrowserWindow, dialog, ipcMain, Menu, nativeImage, session, Tray } = require("electron");
const { spawn } = require("node:child_process");
const readline = require("node:readline");
const fs = require("node:fs/promises");
const { appendFileSync } = require("node:fs");
const os = require("node:os");
const path = require("node:path");

// #region agent log
function agentDebugLog(payload) {
  try {
    appendFileSync(
      path.join(__dirname, "..", "debug-d05751.log"),
      `${JSON.stringify({ sessionId: "d05751", timestamp: Date.now(), ...payload })}\n`,
    );
  } catch {}
  fetch("http://127.0.0.1:7485/ingest/4c2f2983-d537-441e-95ea-664c06b9414d", {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Debug-Session-Id": "d05751" },
    body: JSON.stringify({ sessionId: "d05751", timestamp: Date.now(), ...payload }),
  }).catch(() => {});
}
// #endregion
const { VoiceRuntime } = require("./voice-runtime.cjs");
const voiceCore = require("./voice-core.js");
const { appendVoiceDiagnostic } = require("./voice-diagnostics.cjs");

const backendDirectory = path.resolve(__dirname, "..", "backend");
let mainWindow;
let workspaceDirectory;
let assistantProcess;
let pendingRequests = [];
let tray;
let voiceRuntime;
let voiceAvailability = { available: false, message: "Voice runtime is not initialized." };
let voicePreferences = { ...voiceCore.VOICE_PREFERENCE_DEFAULTS };
let savedWhisperModel = false;
let voiceState = "Offline";
let voiceDetail = "";
let restartTimer;
let restartDelay = 1000;
let isQuitting = false;
const singleInstanceLock = app.requestSingleInstanceLock();

if (!singleInstanceLock) {
  app.quit();
} else {
  app.setName("JARVIS");
}

function setVoiceState(state, detail = "") {
  voiceState = state;
  voiceDetail = detail;
  if (mainWindow && !mainWindow.isDestroyed()) {
    mainWindow.webContents.send("jarvis:voice-state", { state, detail });
  }
  updateTrayMenu();
}

function updateTrayMenu() {
  if (!tray) {
    return;
  }
  const menu = Menu.buildFromTemplate([
    { label: `JARVIS — ${voiceState}`, enabled: false },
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
    { label: "Exit JARVIS", click: () => {
      isQuitting = true;
      app.quit();
    } },
  ]);
  tray.setContextMenu(menu);
  tray.setToolTip(`JARVIS — ${voiceState}`);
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
    mainWindow.webContents.send("jarvis:voice-action", action);
  }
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
    savedWhisperModel = saved.whisperModel === "base" || saved.whisperModel === "small";
  } catch (error) {
    if (error.code !== "ENOENT") {
      console.error(`Could not load JARVIS preferences: ${error.message}`);
    }
  }
}

async function saveVoicePreferences({ strict = false } = {}) {
  try {
    await fs.mkdir(app.getPath("userData"), { recursive: true });
    await fs.writeFile(preferencesPath(), JSON.stringify(voicePreferences, null, 2), { mode: 0o600 });
  } catch (error) {
    console.error(`Could not save JARVIS preferences: ${error.message}`);
    if (strict) {
      throw new Error(`Could not save JARVIS preferences: ${error.message}`);
    }
  }
  updateTrayMenu();
}

async function updateVoiceSetting(key, value) {
  const previous = voicePreferences;
  const next = voiceCore.updateVoicePreference(previous, key, value);
  if (key === "whisperModel") {
    await voiceRuntime.selectModel(value);
  }
  if (key === "startAtLogin") {
    updateLoginStartup(value);
  }
  voicePreferences = next;
  try {
    await saveVoicePreferences({ strict: true });
  } catch (error) {
    voicePreferences = previous;
    if (key === "whisperModel") {
      await voiceRuntime.selectModel(previous.whisperModel);
    }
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
  try {
    const transcript = await voiceRuntime.transcribe(audio, language);
    // #region agent log
    agentDebugLog({
      location: "main.cjs:transcribeAudio",
      message: "main transcription result",
      data: { language, transcript: String(transcript || "").slice(0, 200), available: voiceAvailability?.available },
      hypothesisId: "A",
    });
    // #endregion
    if (!transcript) {
      return "";
    }
    return transcript;
  } catch (error) {
    // #region agent log
    agentDebugLog({
      location: "main.cjs:transcribeAudio",
      message: "main transcription failed",
      data: { language, error: error.message, available: voiceAvailability?.available },
      hypothesisId: "A",
    });
    // #endregion
    setVoiceState("Error", error.message);
    throw error;
  }
}

async function speakText(event, text) {
  checkTrustedWindow(event);
  try {
    await voiceRuntime.speak(text);
  } catch (error) {
    if (!voiceRuntime.speechProcess) {
      setVoiceState("Error", error.message);
    }
    throw error;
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
  const pending = pendingRequests;
  pendingRequests = [];
  for (const request of pending) {
    request.reject(new Error(message));
  }
}

function startAssistant() {
  if (assistantProcess) {
    return assistantProcess;
  }
  if (restartTimer) {
    clearTimeout(restartTimer);
    restartTimer = undefined;
  }

  const child = spawn(
    "go",
    ["run", "./cmd/jarvis", "-stdio", "-workspace", workspaceDirectory],
    {
      cwd: backendDirectory,
      stdio: ["pipe", "pipe", "pipe"],
      windowsHide: true,
    },
  );
  assistantProcess = child;

  const output = readline.createInterface({ input: child.stdout });
  output.on("line", (line) => {
    const request = pendingRequests[0];
    if (!request) {
      console.error("Received an unexpected response from the assistant process.");
      return;
    }

    let response;
    try {
      response = JSON.parse(line);
    } catch (error) {
      pendingRequests.shift();
      request.reject(new Error(`Invalid assistant response: ${error.message}`));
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
    pendingRequests.shift();
    if (request.streamError) {
      setVoiceState("Error", request.streamError.message);
      request.reject(request.streamError);
    } else if (response.error) {
      request.reject(new Error(response.error));
    } else {
      request.resolve(response);
    }
  });

  child.stderr.setEncoding("utf8");
  child.stderr.on("data", (message) => {
    console.error(`[JARVIS backend] ${message.trimEnd()}`);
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
  return new Promise((resolve, reject) => {
    pendingRequests.push({ resolve, reject, onStream });
    child.stdin.write(`${JSON.stringify(request)}\n`, (error) => {
      if (!error) {
        return;
      }
      const index = pendingRequests.findIndex((request) => request.reject === reject);
      if (index !== -1) {
        pendingRequests.splice(index, 1);
      }
      reject(new Error(`Could not send command to the Go assistant: ${error.message}`));
    });
  });
}

async function executeCommand(command, stream = false) {
  if (typeof command !== "string" || command.trim() === "" || command.length > 4096) {
    throw new Error("Enter a command up to 4096 characters long.");
  }
  if (typeof stream !== "boolean") {
    throw new Error("The streaming option must be a boolean.");
  }
  const result = await sendAssistantRequest(
    { command, stream },
    stream ? (delta) => {
      if (mainWindow && !mainWindow.isDestroyed()) {
        mainWindow.webContents.send("jarvis:assistant-delta", { delta });
      }
    } : undefined,
  );
  if (!result.confirmation) {
    return result;
  }
  const confirmation = await dialog.showMessageBox(mainWindow, {
    type: "warning",
    title: "Confirm JARVIS action",
    message: result.confirmation,
    detail: "JARVIS will only perform the action described above after you approve it.",
    buttons: ["Cancel", "Confirm"],
    defaultId: 0,
    cancelId: 0,
    noLink: true,
  });
  if (confirmation.response !== 1) {
    await sendAssistantRequest({ command, cancelConfirmation: true });
    return { output: "Cancelled. No changes were made." };
  }
  return sendAssistantRequest({ command, confirmed: true });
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
  ipcMain.handle("jarvis:execute", (event, command, stream) => {
    if (!isTrustedWindow(event)) {
      throw new Error("Untrusted command request.");
    }
    return executeCommand(command, stream);
  });
  ipcMain.handle("jarvis:clear-conversation", (event) => {
    if (!isTrustedWindow(event)) {
      throw new Error("Untrusted conversation request.");
    }
    return sendAssistantRequest({ clearConversation: true });
  });
  ipcMain.handle("jarvis:workspace", (event) => {
    if (!isTrustedWindow(event)) {
      throw new Error("Untrusted workspace request.");
    }
    return workspaceDirectory;
  });
  ipcMain.handle("jarvis:integrations", async (event) => {
    if (!isTrustedWindow(event)) {
      throw new Error("Untrusted integrations request.");
    }
    return sendAssistantRequest({ command: "integrations" });
  });
  ipcMain.handle("jarvis:choose-workspace", async (event) => {
    if (!isTrustedWindow(event)) {
      throw new Error("Untrusted workspace request.");
    }
    const result = await dialog.showOpenDialog(mainWindow, {
      title: "Choose JARVIS workspace",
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
  ipcMain.handle("jarvis:voice-settings", async (event) => {
    checkTrustedWindow(event);
    return {
      ...voicePreferences,
      state: voiceState,
      detail: voiceDetail,
      runtime: await voiceRuntime.diagnostics(),
      diagnosticLogPath: voiceDiagnosticsPath(),
      whisperModels: await voiceRuntime.modelAvailability(),
      hinglishLanguage: voiceRuntime.hinglishLanguage,
    };
  });
  ipcMain.handle("jarvis:voice-setting", async (event, key, value) => {
    checkTrustedWindow(event);
    const updated = await updateVoiceSetting(key, value);
    return {
      ...updated,
      runtime: await voiceRuntime.diagnostics(),
      whisperModels: await voiceRuntime.modelAvailability(),
      hinglishLanguage: voiceRuntime.hinglishLanguage,
    };
  });
  ipcMain.handle("jarvis:voice-control", async (event, action) => {
    checkTrustedWindow(event);
    await setVoicePreference(action);
    sendVoiceAction(action);
    return { ...voicePreferences };
  });
  ipcMain.handle("jarvis:voice-transcribe", transcribeAudio);
  ipcMain.handle("jarvis:voice-speak", speakText);
  ipcMain.handle("jarvis:voice-diagnostic-log", writeVoiceDiagnostic);
  // #region agent log
  ipcMain.on("jarvis:debug-agent-log", (_event, payload) => {
    agentDebugLog(payload && typeof payload === "object" ? payload : { message: "invalid-debug-payload" });
  });
  // #endregion
  ipcMain.handle("jarvis:voice-interrupt", (event) => {
    checkTrustedWindow(event);
    return voiceRuntime.interrupt();
  });
  ipcMain.handle("jarvis:tasks", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ command: "tasks" });
  });
  ipcMain.handle("jarvis:notifications", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ command: "notifications" });
  });
  ipcMain.handle("jarvis:diagnostics", async (event) => {
    checkTrustedWindow(event);
    return getPerformanceDiagnostics();
  });
  ipcMain.handle("jarvis:voice-diagnostics", async (event) => {
    checkTrustedWindow(event);
    return {
      voice: { state: voiceState, detail: voiceDetail },
      runtime: voiceRuntime ? await voiceRuntime.diagnostics() : { available: false, message: "Voice runtime is not initialized." },
      backend: {
        connected: Boolean(assistantProcess),
        pid: assistantProcess?.pid || null,
        pendingRequests: pendingRequests.length,
      },
    };
  });
  ipcMain.on("jarvis:voice-state", (event, update) => {
    if (!mainWindow || event.sender !== mainWindow.webContents ||
        !update || typeof update.state !== "string") {
      return;
    }
    const allowed = new Set([
      "Standby", "Listening", "Thinking", "Speaking", "Working in background",
      "Sleep", "Offline", "Error",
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
    title: "JARVIS",
    webPreferences: {
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
      backgroundThrottling: false,
      preload: path.join(__dirname, "preload.cjs"),
    },
  });

  mainWindow.webContents.setWindowOpenHandler(() => ({ action: "deny" }));
  mainWindow.loadFile(path.join(__dirname, "index.html"));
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
    mainWindow.webContents.send("jarvis:voice-state", { state: voiceState, detail: voiceDetail });
  });
  mainWindow.on("closed", () => {
    mainWindow = undefined;
  });
}

if (singleInstanceLock) {
  app.on("second-instance", () => showDashboard());
  app.whenReady().then(async () => {
    await loadVoicePreferences();
    workspaceDirectory = path.join(app.getPath("documents"), "JARVIS");
    await fs.mkdir(workspaceDirectory, { recursive: true });

    // The Whisper runtime may live in userData or in the legacy %APPDATA%\JARVIS\voice
    // directory used by install-whisper.ps1; probe both before falling back.
    const voiceCandidates = [
      path.join(app.getPath("userData"), "voice"),
      path.join(app.getPath("appData"), "JARVIS", "voice"),
    ];
    let resolvedVoiceDirectory = voiceCandidates[0];
    for (const candidate of voiceCandidates) {
      try {
        await fs.access(path.join(candidate, process.platform === "win32" ? "whisper-cli.exe" : "whisper-cli"));
        resolvedVoiceDirectory = candidate;
        break;
      } catch {}
    }
    voiceRuntime = new VoiceRuntime({
      voiceDirectory: resolvedVoiceDirectory,
      onState: (state) => {
        const nextState = state === "Speaking"
          ? state
          : !voiceAvailability.available ? "Offline"
            : voicePreferences.listeningEnabled && !voicePreferences.muted ? "Listening" : "Sleep";
        setVoiceState(nextState);
      },
    });
    await voiceRuntime.initialize([
      path.resolve(__dirname, "..", ".env"),
      path.join(__dirname, ".env"),
    ]);
    if (savedWhisperModel) {
      try {
        await voiceRuntime.selectModel(voicePreferences.whisperModel);
      } catch (error) {
        console.error(error.message);
        voicePreferences.whisperModel = voiceRuntime.selectedModel;
        setVoiceState("Error", error.message);
      }
    } else {
      voicePreferences.whisperModel = voiceRuntime.selectedModel;
    }
    voiceAvailability = await voiceRuntime.availability();
    // #region agent log
    agentDebugLog({
      location: "main.cjs:whenReady",
      message: "voice runtime initialized",
      data: {
        available: voiceAvailability.available,
        message: voiceAvailability.message,
        voiceDirectory: resolvedVoiceDirectory,
        selectedModel: voiceRuntime.selectedModel,
      },
      hypothesisId: "A",
    });
    // #endregion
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
    setVoiceState("Error", `JARVIS could not initialize: ${error.message}`);
    dialog.showErrorBox("JARVIS startup failed", error.message);
  });

  app.on("before-quit", () => {
    isQuitting = true;
    if (restartTimer) {
      clearTimeout(restartTimer);
      restartTimer = undefined;
    }
    rejectPendingRequests("JARVIS is exiting.");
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

  app.on("window-all-closed", () => {});
}
