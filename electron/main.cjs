const { app, BrowserWindow, desktopCapturer, dialog, ipcMain, Menu, nativeImage, powerMonitor, screen, session, Tray } = require("electron");
const { spawn } = require("node:child_process");
const readline = require("node:readline");
const fs = require("node:fs/promises");
const { randomUUID } = require("node:crypto");
const os = require("node:os");
const path = require("node:path");
const { VoiceRuntime } = require("./voice-runtime.cjs");
const { ShrutiProvider } = require("./shruti-provider.cjs");
const { GeminiLiveBridge } = require("./gemini-live.cjs");
const { mayExposePrivateContent } = require("./content-disclosure.cjs");
const voiceCore = require("./voice-core.js");
const { appendVoiceDiagnostic } = require("./voice-diagnostics.cjs");
const screenVision = require("./screen-vision.cjs");
const { ScreenObserver, MIN_INTERVAL_MS, MAX_INTERVAL_MS } = require("./screen-observation.cjs");
const { ScreenContextStore } = require("./screen-context.cjs");
const screenGuidance = require("./screen-guidance.cjs");
const fsSync = require("node:fs");
const { applyE2EVoicePreferences, e2eWorkspacePath, isE2ETestMode } = require("./e2e-test-mode.cjs");

const backendDirectory = path.resolve(__dirname, "..", "backend");
let mainWindow;
let workspaceDirectory;
let assistantProcess;
let pendingRequests = new Map();
let requestSeq = 0;
let tray;
let screenIndicatorWindow;
const screenGuidanceOverlayWindows = new Map();
let screenGuidanceOverlayPayload;
let screenGuidanceOverlayExpiry;
let screenGuidanceOverlayRefresh;
let screenGuidanceOverlayRefreshInFlight = false;
let screenObserver;
const screenContextStore = new ScreenContextStore();
let lastPublishedScreenContextKey;
let trayScreenObservationRunning = false;
let screenResourceSample = { at: Date.now(), cpu: process.cpuUsage(), percent: 0 };
let voiceRuntime;
let shrutiProvider;
let geminiBridge;
let geminiConnectPromise;
let geminiAudioFramesSent = 0;
const screenCaptures = new Map();
const pendingScreenShares = new Set();
let voiceAvailability = { available: false, message: "Voice runtime is not initialized." };
let voicePreferences = { ...voiceCore.VOICE_PREFERENCE_DEFAULTS };
let voiceState = "Offline";
let voiceDetail = "";
let restartTimer;
let restartDelay = 1000;
let isQuitting = false;
app.setName("LISA");
if (isE2ETestMode() && process.env.LISA_E2E_TEST_APPDATA) {
  app.setPath("appData", path.resolve(process.env.LISA_E2E_TEST_APPDATA));
}
function debugVoice(tag, message) {
  if (["1", "true", "yes"].includes(String(voiceRuntime?.environment?.LISA_VOICE_DEBUG || "").toLowerCase())) {
    console.info(`[${tag}] ${message}`);
  }
}

function voiceDebugEnabled() {
  return ["1", "true", "yes"].includes(String(voiceRuntime?.environment?.LISA_VOICE_DEBUG || "").toLowerCase());
}
const sessionDataDirectory = isE2ETestMode() && process.env.LISA_E2E_TEST_TEMP
  ? path.join(path.resolve(process.env.LISA_E2E_TEST_TEMP), "SessionData")
  : path.join(process.env.LOCALAPPDATA || app.getPath("temp"), "LISA", "SessionData");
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
    ...(screenObserver?.snapshot.state === "running" ? [{
      label: "Stop screen observation",
      click: () => stopScreenObservation("stopped", "Screen observation stopped from the tray."),
    }] : []),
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
  if (isE2ETestMode()) return;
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
        if (isStopScreenObservationCommand(command)) {
          stopScreenObservation("stopped", "Screen observation stopped by voice command.");
          return "Screen observation stopped.";
        }
        if (mayExposePrivateContent(command)) {
          if (!mainWindow || mainWindow.isDestroyed()) {
            return "Cancelled. LISA could not ask permission to share private application content, so it did not read it.";
          }
          const approval = await dialog.showMessageBox(mainWindow, {
            type: "warning",
            title: "Share private content with Gemini?",
            message: "This request may read private content from an app, file, screen, or clipboard.",
            detail: "If you continue, LISA will send the retrieved content to Gemini to answer your request. Choose Cancel to keep it on this device.",
            buttons: ["Cancel", "Share with Gemini"],
            defaultId: 0,
            cancelId: 0,
            noLink: true,
          });
          if (approval.response !== 1) {
            return "Cancelled. No private application content was read or shared.";
          }
        }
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

const screenCaptureOptions = {
  types: ["screen", "window"],
  thumbnailSize: { width: 1280, height: 720 },
  fetchWindowIcons: false,
};

async function listScreenCaptureSources() {
  const [sources, displays] = await Promise.all([
    desktopCapturer.getSources(screenCaptureOptions),
    Promise.resolve(screen.getAllDisplays()),
  ]);
  return screenVision.safeCaptureSources(sources, displays, mainWindow?.id);
}

function removeScreenCapture(captureId) {
  const capture = screenCaptures.get(captureId);
  if (!capture) return false;
  clearTimeout(capture.expiryTimer);
  capture.bytes.fill(0);
  screenCaptures.delete(captureId);
  return true;
}

function clearAllScreenCaptures() {
  for (const captureId of screenCaptures.keys()) removeScreenCapture(captureId);
}

async function showScreenCaptureIndicator(mode = "capture") {
  if (screenIndicatorWindow && !screenIndicatorWindow.isDestroyed()) {
    screenIndicatorWindow.showInactive();
    return;
  }
  const display = screen.getPrimaryDisplay();
  const { x, y, width } = display.workArea;
  screenIndicatorWindow = new BrowserWindow({
    width: 310,
    height: 58,
    x: Math.max(x + 8, x + width - 326),
    y: y + 12,
    frame: false,
    transparent: true,
    backgroundColor: "#00000000",
    resizable: false,
    movable: false,
    minimizable: false,
    maximizable: false,
    focusable: false,
    skipTaskbar: true,
    alwaysOnTop: true,
    show: false,
    webPreferences: { contextIsolation: true, nodeIntegration: false, sandbox: true },
  });
  screenIndicatorWindow.setAlwaysOnTop(true, "screen-saver");
  screenIndicatorWindow.setIgnoreMouseEvents(true);
  screenIndicatorWindow.on("closed", () => { screenIndicatorWindow = undefined; });
  await screenIndicatorWindow.loadFile(path.join(__dirname, "screen-indicator.html"), { query: { mode } });
  if (!screenIndicatorWindow.isDestroyed()) screenIndicatorWindow.showInactive();
}

function hideScreenCaptureIndicator() {
  if (screenIndicatorWindow && !screenIndicatorWindow.isDestroyed()) {
    screenIndicatorWindow.close();
  }
  screenIndicatorWindow = undefined;
}

function closeScreenGuidanceOverlay() {
  if (screenGuidanceOverlayExpiry) clearTimeout(screenGuidanceOverlayExpiry);
  if (screenGuidanceOverlayRefresh) clearInterval(screenGuidanceOverlayRefresh);
  screenGuidanceOverlayExpiry = undefined;
  screenGuidanceOverlayRefresh = undefined;
  screenGuidanceOverlayPayload = undefined;
  screenGuidanceOverlayRefreshInFlight = false;
  for (const entry of screenGuidanceOverlayWindows.values()) {
    if (!entry.window.isDestroyed()) entry.window.close();
  }
  screenGuidanceOverlayWindows.clear();
}

async function renderScreenGuidanceOverlay({ resetExpiry = false } = {}) {
  const payload = screenGuidanceOverlayPayload;
  if (!payload) return;
  if (typeof screen.screenToDipRect !== "function") {
    closeScreenGuidanceOverlay();
    throw new Error("This Electron version cannot map Windows UI Automation bounds to display coordinates.");
  }
  const displays = screen.getAllDisplays();
  const activeIds = new Set(displays.map((display) => String(display.id)));
  for (const [id, entry] of screenGuidanceOverlayWindows) {
    if (!activeIds.has(id) && !entry.window.isDestroyed()) entry.window.close();
  }
  const seen = new Set();
  for (const display of displays) {
    const id = String(display.id);
    const items = screenGuidance.mapPhysicalHighlightsToDisplay(
      payload.elements,
      display,
      (window, rect) => screen.screenToDipRect(window, rect),
    );
    if (!items.length) continue;
    seen.add(id);
    let entry = screenGuidanceOverlayWindows.get(id);
    if (!entry || entry.window.isDestroyed()) {
      const overlayWindow = new BrowserWindow({
        ...display.bounds,
        frame: false,
        transparent: true,
        backgroundColor: "#00000000",
        resizable: false,
        movable: false,
        minimizable: false,
        maximizable: false,
        focusable: false,
        skipTaskbar: true,
        alwaysOnTop: true,
        show: false,
        hasShadow: false,
        webPreferences: {
          contextIsolation: true,
          nodeIntegration: false,
          sandbox: true,
          preload: path.join(__dirname, "screen-guidance-overlay-preload.cjs"),
        },
      });
      overlayWindow.setAlwaysOnTop(true, "screen-saver");
      overlayWindow.setIgnoreMouseEvents(true);
      overlayWindow.setContentProtection?.(true);
      entry = { window: overlayWindow, display, items: [] };
      screenGuidanceOverlayWindows.set(id, entry);
      overlayWindow.on("closed", () => {
        if (screenGuidanceOverlayWindows.get(id)?.window === overlayWindow) {
          screenGuidanceOverlayWindows.delete(id);
        }
      });
      try {
        await overlayWindow.loadFile(path.join(__dirname, "screen-guidance-overlay.html"));
      } catch (error) {
        if (!overlayWindow.isDestroyed()) overlayWindow.close();
        throw error;
      }
      if (overlayWindow.isDestroyed()) continue;
    } else {
      entry.display = display;
      entry.window.setBounds(display.bounds);
    }
    entry.items = items;
    if (entry.window.isDestroyed()) continue;
    entry.window.webContents.send("lisa:guidance-overlay-update", { elements: items });
    entry.window.showInactive();
  }
  for (const [id, entry] of screenGuidanceOverlayWindows) {
    if (!seen.has(id) && !entry.window.isDestroyed()) entry.window.close();
  }
  if (!seen.size) {
    closeScreenGuidanceOverlay();
    throw new Error("The verified UI Automation bounds do not overlap an available display.");
  }
  if (resetExpiry) {
    if (screenGuidanceOverlayExpiry) clearTimeout(screenGuidanceOverlayExpiry);
    screenGuidanceOverlayExpiry = setTimeout(closeScreenGuidanceOverlay, payload.durationMs);
    screenGuidanceOverlayExpiry.unref?.();
  }
}

async function applyScreenGuidanceOverlay(update, { overlayRefresh = false } = {}) {
  const payload = screenGuidance.sanitizeOverlayPayload(update);
  if (payload.action === "clear") {
    closeScreenGuidanceOverlay();
    return { ok: true, cleared: true };
  }
  screenGuidanceOverlayPayload = payload;
  try {
    await renderScreenGuidanceOverlay({ resetExpiry: !overlayRefresh });
  } catch (error) {
    closeScreenGuidanceOverlay();
    screenObservationDiagnostic("OVERLAY", "A verified element could not be placed on the current display.");
    throw error;
  }
  if (!overlayRefresh) {
    if (screenGuidanceOverlayRefresh) clearInterval(screenGuidanceOverlayRefresh);
    screenGuidanceOverlayRefresh = setInterval(async () => {
      if (!screenGuidanceOverlayPayload || screenGuidanceOverlayRefreshInFlight) return;
      screenGuidanceOverlayRefreshInFlight = true;
      const current = screenGuidanceOverlayPayload;
      const command = `highlight ${JSON.stringify(current.target)} in ${JSON.stringify(current.window)}`;
      try {
        const result = await executeCommand(command, false, {
          skipDedup: true,
          timeoutMs: 5_000,
          overlayRefresh: true,
        });
        if (result?.data?.screenOverlay?.action === "show") {
          screenGuidanceOverlayPayload = screenGuidance.sanitizeOverlayPayload(result.data.screenOverlay);
          await renderScreenGuidanceOverlay();
        } else {
          closeScreenGuidanceOverlay();
        }
      } catch {
        closeScreenGuidanceOverlay();
      } finally {
        screenGuidanceOverlayRefreshInFlight = false;
      }
    }, 1_600);
    screenGuidanceOverlayRefresh.unref?.();
    screenObservationDiagnostic("OVERLAY", "UI element highlighted using verified Windows UI Automation bounds.");
  }
  return { ok: true, displayed: true, durationMs: payload.durationMs };
}

function registerScreenDisplayEvents() {
  screen.on("display-metrics-changed", () => {
    if (screenGuidanceOverlayPayload) void renderScreenGuidanceOverlay().catch(() => closeScreenGuidanceOverlay());
  });
  screen.on("display-added", () => {
    if (screenGuidanceOverlayPayload) void renderScreenGuidanceOverlay().catch(() => closeScreenGuidanceOverlay());
  });
  screen.on("display-removed", () => {
    if (screenGuidanceOverlayPayload) void renderScreenGuidanceOverlay().catch(() => closeScreenGuidanceOverlay());
  });
}

function maskLISAWndFromDisplay(image, displayId) {
  const display = screen.getAllDisplays().find((item) => String(item.id) === String(displayId));
  if (!display) {
    throw new Error("Could not identify the selected monitor to exclude LISA's own window.");
  }
  const guidanceOverlayWindows = new Set(Array.from(screenGuidanceOverlayWindows.values(), (entry) => entry.window));
  const appWindows = BrowserWindow.getAllWindows().filter((window) =>
    !window.isDestroyed() && window.isVisible() && !guidanceOverlayWindows.has(window));
  if (!appWindows.length) return image;
  const size = image.getSize(1);
  const bitmap = image.toBitmap({ scaleFactor: 1 });
  if (bitmap.byteLength !== size.width * size.height * 4) {
    throw new Error("Could not safely mask LISA's window from the display capture.");
  }
  for (const window of appWindows) {
    const rect = screenVision.windowMaskRect(display.bounds, window.getBounds(), size);
    if (!rect) continue;
    for (let y = rect.y; y < rect.y + rect.height; y += 1) {
      for (let x = rect.x; x < rect.x + rect.width; x += 1) {
        const offset = (y * size.width + x) * 4;
        bitmap[offset] = 0;
        bitmap[offset + 1] = 0;
        bitmap[offset + 2] = 0;
        bitmap[offset + 3] = 255;
      }
    }
  }
  for (const entry of screenGuidanceOverlayWindows.values()) {
    if (entry.display.id !== display.id) continue;
    for (const item of entry.items) {
      const centerX = display.bounds.x + item.x + item.width / 2;
      const labelY = display.bounds.y + (item.y >= 44 ? item.y - 36 : item.y + item.height + 8);
      const overlayRects = [
        { x: display.bounds.x + item.x, y: display.bounds.y + item.y, width: item.width, height: item.height },
        { x: centerX - 180, y: labelY - 2, width: 360, height: 34 },
        {
          x: centerX - 4,
          y: Math.min(labelY, display.bounds.y + item.y),
          width: 8,
          height: Math.abs((display.bounds.y + item.y) - labelY) + Math.min(item.height, 18),
        },
      ];
      for (const overlayRect of overlayRects) {
        const rect = screenVision.windowMaskRect(display.bounds, overlayRect, size);
        if (!rect) continue;
        for (let y = rect.y; y < rect.y + rect.height; y += 1) {
          for (let x = rect.x; x < rect.x + rect.width; x += 1) {
            const offset = (y * size.width + x) * 4;
            bitmap[offset] = 0;
            bitmap[offset + 1] = 0;
            bitmap[offset + 2] = 0;
            bitmap[offset + 3] = 255;
          }
        }
      }
    }
  }
  return nativeImage.createFromBitmap(bitmap, { width: size.width, height: size.height });
}

async function captureScreenSource(sourceId) {
  if (typeof sourceId !== "string" || sourceId.length > 512) {
    throw new Error("Choose a valid screen or window first.");
  }
  const initialSources = await listScreenCaptureSources();
  const selected = initialSources.find((source) => source.id === sourceId);
  if (!selected) {
    throw new Error("That screen or window is no longer available. Refresh the source list and try again.");
  }

  const captureOptions = { ...screenCaptureOptions, types: [selected.type] };
  const sources = await desktopCapturer.getSources(captureOptions);
  const currentSources = screenVision.safeCaptureSources(sources, screen.getAllDisplays(), mainWindow?.id);
  const current = currentSources.find((source) => source.id === sourceId);
  const capturedSource = sources.find((source) => source.id === sourceId);
  if (!current || !capturedSource || capturedSource.thumbnail.isEmpty()) {
    throw new Error("The selected screen or window did not provide an image. Refresh the source list and try again.");
  }
  const image = current.type === "screen"
    ? maskLISAWndFromDisplay(capturedSource.thumbnail, current.displayId)
    : capturedSource.thumbnail;
  const bytes = Buffer.from(image.toJPEG(75));
  screenVision.validateVisionImage(bytes);
  for (const captureId of screenCaptures.keys()) {
    if (screenCaptures.size < 2) break;
    removeScreenCapture(captureId);
  }
  const captureId = randomUUID();
  const capture = { bytes, source: current, createdAt: Date.now(), expiryTimer: undefined };
  capture.expiryTimer = setTimeout(() => removeScreenCapture(captureId), 60_000);
  capture.expiryTimer.unref?.();
  screenCaptures.set(captureId, capture);
  return {
    captureId,
    source: { name: current.name, label: current.label, type: current.type },
    imageData: `data:image/jpeg;base64,${bytes.toString("base64")}`,
    expiresInMs: 60_000,
  };
}

function screenObservationStatus() {
  const observerStatus = screenObserver?.snapshot || {
    state: "stopped", config: null, metrics: {},
  };
  const now = Date.now();
  const cpu = process.cpuUsage();
  const elapsedMs = Math.max(1, now - screenResourceSample.at);
  const cpuDelta = Math.max(0,
    (cpu.user - screenResourceSample.cpu.user) + (cpu.system - screenResourceSample.cpu.system));
  screenResourceSample = {
    at: now,
    cpu,
    percent: Math.min(1000, cpuDelta / (elapsedMs * 1000) * 100),
  };
  return {
    ...observerStatus,
    context: screenContextStore.snapshot,
    resources: {
      cpuPercent: Number(screenResourceSample.percent.toFixed(1)),
      memoryMB: Number((process.memoryUsage().rss / (1024 * 1024)).toFixed(1)),
    },
  };
}

function publishScreenObservationStatus(detail = "") {
  const status = { ...screenObservationStatus(), detail };
  const contextKey = status.context.revision;
  if (contextKey === lastPublishedScreenContextKey) {
    delete status.context;
  } else {
    lastPublishedScreenContextKey = contextKey;
  }
  if (mainWindow && !mainWindow.isDestroyed()) {
    mainWindow.webContents.send("lisa:screen-observation-status", status);
  }
  const isRunning = status.state === "running";
  if (isRunning !== trayScreenObservationRunning) {
    trayScreenObservationRunning = isRunning;
    updateTrayMenu();
  }
  return status;
}

function screenObservationDiagnostic(tag, message) {
  console.info(`[${tag}] ${message}`);
}

function isExcludedScreenTarget(values, patterns) {
  const haystack = values.filter((value) => typeof value === "string").join(" ").toLocaleLowerCase();
  return patterns.some((pattern) => haystack.includes(pattern.toLocaleLowerCase()));
}

function isStopScreenObservationCommand(value) {
  const normalized = voiceCore.normalizeSpeechText(String(value || ""));
  return [
    "stop screen observation", "stop observing screen", "stop observing the screen",
    "stop screen monitoring", "stop watching the screen", "stop watching screen",
    "screen observation band karo", "screen dekhna band karo",
  ].some((phrase) => normalized === phrase || normalized.startsWith(`${phrase} `));
}

function sampleFrameSignature(image) {
  const size = image.getSize(1);
  const pixels = image.toBitmap({ scaleFactor: 1 });
  if (size.width <= 0 || size.height <= 0 || pixels.byteLength !== size.width * size.height * 4) {
    pixels.fill(0);
    throw new Error("The display capture could not be sampled safely.");
  }
  const signatureWidth = 64;
  const signatureHeight = 36;
  const signature = Buffer.alloc(signatureWidth * signatureHeight * 4);
  try {
    for (let y = 0; y < signatureHeight; y += 1) {
      const sourceY = Math.min(size.height - 1, Math.floor((y + 0.5) * size.height / signatureHeight));
      for (let x = 0; x < signatureWidth; x += 1) {
        const sourceX = Math.min(size.width - 1, Math.floor((x + 0.5) * size.width / signatureWidth));
        const sourceOffset = (sourceY * size.width + sourceX) * 4;
        const targetOffset = (y * signatureWidth + x) * 4;
        signature[targetOffset] = pixels[sourceOffset];
        signature[targetOffset + 1] = pixels[sourceOffset + 1];
        signature[targetOffset + 2] = pixels[sourceOffset + 2];
        signature[targetOffset + 3] = pixels[sourceOffset + 3];
      }
    }
  } catch (error) {
    signature.fill(0);
    throw error;
  } finally {
    pixels.fill(0);
  }
  return signature;
}

async function getActiveScreenWindow() {
  const result = await executeCommand("active window", false, { skipDedup: true, timeoutMs: 8_000 });
  const window = result?.data?.window;
  if (!window || typeof window.title !== "string" || !window.title.trim()) {
    throw new Error("Windows UI Automation could not identify the active window.");
  }
  return window;
}

async function captureObservationFrame(config) {
  if (powerMonitor.getSystemIdleState(30) === "locked") {
    stopScreenObservation("paused", "Screen observation paused because Windows is locked.");
    return null;
  }
  const permission = await executeCommand("check screen observation permission", false, {
    skipDedup: true, timeoutMs: 8_000,
  });
  if (permission?.data?.permitted !== true) {
    throw new Error("Screen observation permission is unavailable.");
  }

  const activeMode = config.targetMode === "active";
  let activeWindow = null;
  if (activeMode || config.source.type === "screen") {
    activeWindow = await getActiveScreenWindow();
    if (/\bLISA\b/i.test(activeWindow.title || "") || /\bLISA\b/i.test(activeWindow.process || "")) {
      if (activeMode || config.source.type !== "screen") return null;
      activeWindow = null;
    }
  }

  const captureOptions = {
    types: ["screen", "window"],
    thumbnailSize: { width: 640, height: 360 },
    fetchWindowIcons: false,
  };
  const [nativeSources, displays] = await Promise.all([
    desktopCapturer.getSources(captureOptions),
    Promise.resolve(screen.getAllDisplays()),
  ]);
  const available = screenVision.safeCaptureSources(nativeSources, displays, mainWindow?.id);
  let source;
  if (activeMode) {
    source = screenVision.matchActiveWindowSource(available, activeWindow.title);
    if (!source) return null;
  } else {
    source = available.find((item) => item.id === config.source.id);
    if (!source) throw new Error("The selected screen or window is no longer available.");
  }
  if (isExcludedScreenTarget([source.name, source.label, activeWindow?.title, activeWindow?.process], config.exclusions)) {
    return null;
  }
  const nativeSource = nativeSources.find((item) => item.id === source.id);
  if (!nativeSource || nativeSource.thumbnail.isEmpty()) {
    throw new Error("Windows did not return a screen frame.");
  }
  const image = source.type === "screen"
    ? maskLISAWndFromDisplay(nativeSource.thumbnail, source.displayId)
    : nativeSource.thumbnail;
  const signature = sampleFrameSignature(image);
  let capturedImage = image;
  const prepare = () => {
    if (!capturedImage) throw new Error("The captured screen frame is no longer available.");
    const imageForEncoding = capturedImage;
    capturedImage = null;
    const encoded = imageForEncoding.toJPEG(60);
    const bytes = Buffer.isBuffer(encoded) ? encoded : Buffer.from(encoded);
    try {
      screenVision.validateVisionImage(bytes);
    } catch (error) {
      bytes.fill(0);
      throw error;
    }
    return bytes;
  };
  const contextTarget = source.type === "window" ? source.name : activeWindow?.title || "";
  const contextWindow = source.type === "window" && !activeMode
    ? { title: source.name, process: "" }
    : activeWindow;
  const contextKey = [source.id, contextWindow?.hwnd || "", contextWindow?.title || ""].join("|");
  return {
    signature,
    contextKey,
    source: { type: source.type, name: source.name, label: source.label },
    window: contextWindow,
    contextTarget,
    prepare,
    release: () => { capturedImage = null; },
  };
}

async function analyzeObservedScreen(frame, { isCurrent, change }) {
  if (!isCurrent()) return;
  screenObservationDiagnostic("SCREEN", `Screen change detected (score=${change.score}).`);
  if (!frame.contextTarget) {
    screenContextStore.clear();
    publishScreenObservationStatus("A selected display changed; its foreground UI context is unavailable while LISA is active.");
    return;
  }
  const result = await executeCommand(`observe window ${frame.contextTarget}`, false, {
    skipDedup: true,
    timeoutMs: 10_000,
  });
  if (!isCurrent()) return;
  const observed = result?.data?.screenContext;
  if (!observed || typeof observed !== "object") {
    throw new Error("Windows UI Automation returned no screen context.");
  }
  screenContextStore.update({
    source: frame.source,
    window: observed.window || frame.window,
    visibleText: observed.visibleText,
    ocrText: observed.ocrText,
    selectedText: observed.selectedText,
    elements: observed.elements,
    change,
  });
  screenObservationDiagnostic("CONTEXT", "Active window context updated locally.");
  screenObservationDiagnostic("OCR", observed.ocrText
    ? `Local text extracted (${observed.ocrText.length} characters).`
    : "No local OCR text was extracted.");
  if (screenContextStore.snapshot.sensitiveContentDetected) {
    screenObservationDiagnostic("PRIVACY", "Sensitive content detected; automatic external sharing is disabled.");
  }
  publishScreenObservationStatus();
}

function ensureScreenObserver() {
  if (screenObserver) return screenObserver;
  screenObserver = new ScreenObserver({
    captureFrame: captureObservationFrame,
    onChange: analyzeObservedScreen,
    onStatus: (status) => {
      if (status.state !== "running") hideScreenCaptureIndicator();
      publishScreenObservationStatus(status.detail);
    },
    onError: () => {
      screenObservationDiagnostic("VISION", "Observation paused after a capture or local analysis failure.");
      screenObserver?.stop("error", "Local screen observation failed and was paused. Check Windows capture and UI Automation permissions, then start again.");
    },
  });
  return screenObserver;
}

async function startScreenObservation(options) {
  if (process.platform !== "win32") throw new Error("Desktop observation is available on Windows only.");
  if (!options || typeof options !== "object") throw new Error("Choose screen observation settings first.");
  if (screenObserver?.snapshot.state === "running") throw new Error("Screen observation is already running. Stop it before changing settings.");
  if (powerMonitor.getSystemIdleState(30) === "locked") throw new Error("Unlock Windows before starting screen observation.");
  const targetMode = options.targetMode === "active" ? "active" : "selected";
  const intervalMs = Number(options.intervalMs);
  if (!Number.isInteger(intervalMs) || intervalMs < MIN_INTERVAL_MS || intervalMs > MAX_INTERVAL_MS) {
    throw new Error(`Choose a capture interval between ${MIN_INTERVAL_MS / 1000} and ${MAX_INTERVAL_MS / 1000} seconds.`);
  }
  const exclusions = Array.isArray(options.exclusions)
    ? options.exclusions.slice(0, 20).map((value) => String(value).trim().slice(0, 100)).filter(Boolean)
    : [];
  let source;
  if (targetMode === "active") {
    source = { id: "active-window", type: "active", name: "Active window", label: "Active window" };
  } else {
    if (typeof options.sourceId !== "string" || options.sourceId.length > 512) {
      throw new Error("Choose a window or display to observe.");
    }
    const sources = await listScreenCaptureSources();
    source = sources.find((item) => item.id === options.sourceId);
    if (!source) throw new Error("That window or display is no longer available. Refresh the source list.");
    if (isExcludedScreenTarget([source.name, source.label], exclusions)) {
      throw new Error("The selected source matches an application or window exclusion.");
    }
  }
  const permission = await executeCommand("check screen observation permission", false, {
    skipDedup: true, timeoutMs: 8_000,
  });
  if (permission?.data?.permitted !== true) throw new Error("Allow Windows UI Automation in Permissions before starting observation.");
  const observer = ensureScreenObserver();
  await showScreenCaptureIndicator("observation");
  screenContextStore.clear();
  observer.start({ targetMode, source, intervalMs, exclusions });
  screenObservationDiagnostic("VISION", `Observation started (interval=${intervalMs}ms, source=${targetMode}).`);
  publishScreenObservationStatus("Screen observation is active. No screenshots are sent to an AI provider.");
  return screenObservationStatus();
}

function stopScreenObservation(state = "stopped", reason = "Screen observation stopped.") {
  if (!screenObserver || screenObserver.snapshot.state === "stopped") {
    hideScreenCaptureIndicator();
    publishScreenObservationStatus(reason);
    return screenObservationStatus();
  }
  screenObserver.stop(state, reason);
  if (state === "stopped") screenObservationDiagnostic("VISION", "Observation stopped.");
  return screenObservationStatus();
}

async function captureActiveWindowSource() {
  if (screenObserver?.snapshot.state === "running") {
    throw new Error("Stop continuous screen observation before taking a separate active-window preview.");
  }
  const restoreLISA = mainWindow && !mainWindow.isDestroyed() && mainWindow.isVisible();
  await showScreenCaptureIndicator();
  if (restoreLISA) mainWindow.hide();
  try {
    await new Promise((resolve) => setTimeout(resolve, 250));
    const activeWindowResult = await executeCommand("active window", false, { skipDedup: true });
    const activeTitle = activeWindowResult?.data?.window?.title;
    if (typeof activeTitle !== "string" || !activeTitle.trim()) {
      throw new Error(activeWindowResult?.output || "Windows UI Automation could not identify the active window.");
    }
    const sources = await listScreenCaptureSources();
    const selected = screenVision.matchActiveWindowSource(sources, activeTitle);
    if (!selected) {
      throw new Error("The previously active window could not be matched safely to one capture source. Choose its window from the list instead.");
    }
    return await captureScreenSource(selected.id);
  } finally {
    hideScreenCaptureIndicator();
    if (restoreLISA && mainWindow && !mainWindow.isDestroyed()) {
      mainWindow.showInactive();
    }
  }
}

async function shareScreenCapture(captureId, prompt) {
  if (typeof captureId !== "string" || captureId.length > 64) {
    throw new Error("The selected screen capture expired. Capture it again before sharing.");
  }
  const capture = screenCaptures.get(captureId);
  if (!capture || Date.now() - capture.createdAt > 60_000) {
    removeScreenCapture(captureId);
    throw new Error("The selected screen capture expired. Capture it again before sharing.");
  }
  if (pendingScreenShares.has(captureId)) {
    throw new Error("This screen image is already awaiting a sharing decision.");
  }
  pendingScreenShares.add(captureId);
  try {
    const normalizedPrompt = screenVision.normalizeVisionPrompt(prompt);
    const { apiKey } = geminiConfiguration();
    if (!apiKey) {
      throw new Error("Gemini is not configured. Add GEMINI_API_KEY in .env before sharing a screen capture.");
    }
    if (voicePreferences.voiceEngine === "offline") {
      throw new Error("The voice engine is Offline. Switch to Online or Auto before sending an image to Gemini.");
    }
    if (!mainWindow || mainWindow.isDestroyed()) {
      throw new Error("LISA's window is unavailable; the screen was not shared.");
    }
    const approval = await dialog.showMessageBox(mainWindow, {
      type: "warning",
      title: "Send this screen capture to Gemini?",
      message: `Share ${capture.source.label} with Google Gemini?`,
      detail: "The image will leave this device and be sent to Google for analysis. Check the preview first. Do not share passwords, authentication codes, payment details, or other sensitive content. The capture is kept in memory only and is removed after this request or when it expires.",
      buttons: ["Cancel", "Send screenshot"],
      defaultId: 0,
      cancelId: 0,
      noLink: true,
    });
    if (approval.response !== 1) {
      return { ok: false, cancelled: true, message: "Screen sharing cancelled. The image was not sent." };
    }
    if (screenCaptures.get(captureId) !== capture || Date.now() - capture.createdAt > 60_000) {
      removeScreenCapture(captureId);
      throw new Error("The preview expired while awaiting confirmation. Capture it again before sharing.");
    }

    const status = await startGeminiSession();
    if (!status.ok) {
      throw new Error(status.message || "Gemini Live is unavailable; the image was not sent.");
    }
    if (!geminiBridge?.sendVision(capture.bytes, normalizedPrompt)) {
      throw new Error("Gemini Live did not accept the screen image. The image was not sent.");
    }
    const sourceLabel = capture.source.label;
    removeScreenCapture(captureId);
    sendGeminiEvent({ type: "vision-input-sent", source: sourceLabel });
    return { ok: true, message: `Screen image sent to Gemini from ${sourceLabel}.` };
  } finally {
    pendingScreenShares.delete(captureId);
  }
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
  let loaded = voicePreferences;
  try {
    const saved = JSON.parse(await fs.readFile(preferencesPath(), "utf8"));
    loaded = voiceCore.normalizeVoicePreferences(saved);
  } catch (error) {
    if (error.code !== "ENOENT") {
      console.error(`Could not load LISA preferences: ${error.message}`);
    }
  }
  voicePreferences = applyE2EVoicePreferences(loaded);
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
    if (request.timeout) clearTimeout(request.timeout);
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
    if (response.event === "screen_overlay") {
      void applyScreenGuidanceOverlay(response.data).catch(() => {
        screenObservationDiagnostic("OVERLAY", "The requested UI element could not be highlighted.");
      });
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
    if (request.timeout) clearTimeout(request.timeout);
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

function sendAssistantRequest(request, onStream, timeoutMs = 0) {
  const child = startAssistant();
  if (!child) {
    return Promise.reject(new Error("Could not start the Go assistant."));
  }
  const id = `req-${++requestSeq}`;
  const payload = { ...request, id };
  return new Promise((resolve, reject) => {
    const pending = { id, resolve, reject, onStream, timeout: undefined };
    if (Number.isFinite(timeoutMs) && timeoutMs > 0) {
      pending.timeout = setTimeout(() => {
        if (pendingRequests.get(id) !== pending) return;
        pendingRequests.delete(id);
        reject(new Error("The local desktop operation timed out."));
      }, timeoutMs);
      pending.timeout.unref?.();
    }
    pendingRequests.set(id, pending);
    child.stdin.write(`${JSON.stringify(payload)}\n`, (error) => {
      if (!error) {
        return;
      }
      pendingRequests.delete(id);
      if (pending.timeout) clearTimeout(pending.timeout);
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
      options?.timeoutMs,
    );
  } catch (error) {
    if (options?.spoken === true) debugVoice("GO", `Command failed: ${voiceCore.sanitizeTranscript(error.message)}`);
    throw error;
  }
  if (options?.spoken === true) debugVoice("GO", "Command executed successfully");
  publishScreenGuidanceContext(result);
  if (result?.data?.screenOverlay && !options?.overlayRefresh) {
    await applyScreenGuidanceOverlay(result.data.screenOverlay);
  }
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
  const confirmedResult = await sendAssistantRequest({ command, confirmed: true, skipDedup: true });
  publishScreenGuidanceContext(confirmedResult);
  if (confirmedResult?.data?.screenOverlay) {
    await applyScreenGuidanceOverlay(confirmedResult.data.screenOverlay);
  }
  return confirmedResult;
}

function publishScreenGuidanceContext(result) {
  const context = result?.data?.screenGuidance;
  if (!context || !mainWindow || mainWindow.isDestroyed()) return;
  mainWindow.webContents.send("lisa:screen-guidance-context", context);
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
  ipcMain.handle("lisa:screen-sources", async (event) => {
    checkTrustedWindow(event);
    return listScreenCaptureSources();
  });
  ipcMain.handle("lisa:screen-observation-status", (event) => {
    checkTrustedWindow(event);
    return screenObservationStatus();
  });
  ipcMain.handle("lisa:screen-observation-start", async (event, options) => {
    checkTrustedWindow(event);
    return startScreenObservation(options);
  });
  ipcMain.handle("lisa:screen-observation-stop", (event) => {
    checkTrustedWindow(event);
    return stopScreenObservation("stopped", "Screen observation stopped from the app.");
  });
  ipcMain.handle("lisa:screen-observation-clear", (event) => {
    checkTrustedWindow(event);
    screenContextStore.clear();
    publishScreenObservationStatus("Local screen context cleared.");
    return screenObservationStatus();
  });
  ipcMain.handle("lisa:screen-capture", async (event, sourceId) => {
    checkTrustedWindow(event);
    return captureScreenSource(sourceId);
  });
  ipcMain.handle("lisa:screen-capture-active", async (event) => {
    checkTrustedWindow(event);
    return captureActiveWindowSource();
  });
  ipcMain.handle("lisa:screen-clear-capture", (event, captureId) => {
    checkTrustedWindow(event);
    if (typeof captureId !== "string") return { ok: false };
    return { ok: removeScreenCapture(captureId) };
  });
  ipcMain.handle("lisa:screen-share-capture", async (event, captureId, prompt) => {
    checkTrustedWindow(event);
    return shareScreenCapture(captureId, prompt);
  });
  ipcMain.handle("lisa:screen-read-text", async (event) => {
    checkTrustedWindow(event);
    const result = await sendAssistantRequest({ command: "read screen", skipDedup: true });
    return { text: result?.output || "", localOnly: true };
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
  ipcMain.handle("lisa:agent-dashboard", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ agentDashboard: true });
  });
  ipcMain.handle("lisa:agent-task-cancel", async (event, taskId) => {
    checkTrustedWindow(event);
    if (typeof taskId !== "string" || !/^cmd-[a-f0-9-]{20,}$/i.test(taskId)) {
      throw new Error("Invalid task identifier.");
    }
    return sendAssistantRequest({ cancelScheduledTask: taskId });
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
    mainWindow.webContents.send("lisa:screen-observation-status", screenObservationStatus());
  });
  mainWindow.on("closed", () => {
    mainWindow = undefined;
  });
}

if (singleInstanceLock) {
  app.on("second-instance", () => showDashboard());
  app.whenReady().then(async () => {
    registerScreenDisplayEvents();
    await loadVoicePreferences();
    workspaceDirectory = e2eWorkspacePath() || path.join(app.getPath("documents"), "LISA");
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

    if (process.platform === "win32" && !isE2ETestMode()) {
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
    if (process.platform === "win32") {
      powerMonitor.on("lock-screen", () => {
        closeScreenGuidanceOverlay();
        if (screenObserver?.snapshot.state === "running") {
          screenObservationDiagnostic("VISION", "Observation paused because Windows locked.");
          stopScreenObservation("paused", "Screen observation paused because Windows is locked; it will not resume automatically.");
        }
      });
      powerMonitor.on("unlock-screen", () => {
        if (screenObserver?.snapshot.state === "paused") {
          publishScreenObservationStatus("Windows is unlocked. Observation remains paused until you start it again.");
        }
      });
    }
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
    stopScreenObservation("stopped", "LISA is exiting.");
    closeScreenGuidanceOverlay();
    screenContextStore.clear();
    clearAllScreenCaptures();
    hideScreenCaptureIndicator();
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
