const voiceCore = window.JarvisVoiceCore;

// #region agent log
function agentDebugLog(hypothesisId, location, message, data) {
  fetch("http://127.0.0.1:7298/ingest/5c6b63f7-1d20-47e6-a655-0bc59455c0ef", {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Debug-Session-Id": "a054d2" },
    body: JSON.stringify({ sessionId: "a054d2", runId: "pre-fix", hypothesisId, location, message, data, timestamp: Date.now() }),
  }).catch(() => { });
}
// #endregion
const microphoneButton = document.querySelector("#microphone-button");
const microphoneLabel = document.querySelector("#microphone-label");
const muteButton = document.querySelector("#mute-button");
const languagePicker = document.querySelector("#language");
const microphonePicker = document.querySelector("#microphone-device");
const whisperModelPicker = document.querySelector("#whisper-model");
const communicationModePicker = document.querySelector("#communication-mode");
const duckAudioToggle = document.querySelector("#duck-audio-enabled");
const inputLevelMeter = document.querySelector("#input-level-meter");
const inputLevelLabel = document.querySelector("#input-level-label");
const statusText = document.querySelector("#status");
const voiceDetail = document.querySelector("#voice-detail");
const conversation = document.querySelector("#conversation");
const commandForm = document.querySelector("#command-form");
const commandInput = document.querySelector("#command-input");
const workspacePath = document.querySelector("#workspace-path");
const microphonePrivacy = document.querySelector("#microphone-privacy");
const microphoneIndicator = document.querySelector("#microphone-indicator");
const integrationsList = document.querySelector("#integrations-list");
const backgroundTasks = document.querySelector("#background-tasks");
const diagnosticsOutput = document.querySelector("#diagnostics-output");
const diagnosticsButton = document.querySelector("#diagnostics-button");
const latencyOutput = document.querySelector("#latency-output");
const pipelineOutput = document.querySelector("#voice-pipeline-status");
const rawTranscriptOutput = document.querySelector("#raw-transcript");
const micBadge = document.querySelector("#mic-badge");
const commandBadge = document.querySelector("#command-badge");
const permissionBadge = document.querySelector("#permission-badge");
const liveTranscriptEl = document.querySelector("#live-transcript");
const stopAllButton = document.querySelector("#stop-all-button");
const countActiveEl = document.querySelector("#count-active");
const countPendingEl = document.querySelector("#count-pending");
const countCompletedEl = document.querySelector("#count-completed");
const countFailedEl = document.querySelector("#count-failed");

let voiceSettings;
let voiceState = "Offline";
let listening = false;
let muted = false;
let activeConversation = true;
let conversationTimer;
let mediaStream;
let audioContext;
let audioNode;
let audioSource;
let segmenter;
let processing = false;
let activeExecutions = 0;
let streamingMessage;
let transcriptionQueue = Promise.resolve();
let lastAcceptedTranscript = "";
let lastAcceptedTranscriptAt = 0;
let lastPartialCheckAt = 0;
let partialInFlight = false;
let utteranceSeq = 0;
let earlyExecutedSeq = -1;
let inputLevelUpdatedAt = 0;
let activeCommandStartedAt = 0;
let awaitingBackend = false;
const liveTasks = new Map();
const latencyMetrics = {
  transcriptionMs: null,
  routeMs: null,
  execMs: null,
  firstAiTokenMs: null,
};
let knownTaskStates = new Map();
let taskPollTimer;
let taskBaselineLoaded = false;
let taskPollPending = false;
const rendererStartedAt = Date.now();
const announcedTaskIds = new Set();
let captureGeneration = 0;
let segmentCapturedWhileSpeaking = false;
let speaking = false;
let bargeInDetector;
let bargeInRequested = false;
let postSpeechCooldownUntil = 0;
let lastSpokenText = "";
let speechEndedAt = 0;
let activeMediaState = { playing: false, session: null };
let mediaPollPending = false;
let audioDuckedByVoice = false;
let mediaDuckRestoreTimer;
let captureStartPromise;
let cancelPendingFrameCheck;
let audioContextResumePending = false;
let audioFramesReceived = 0;
let capturedSamples = 0;
let lastPipelineRenderAt = 0;
let rawTranscriptTimeout;
const pipelineDiagnostics = {
  microphone: "starting",
  audioContext: "not initialized",
  audioWorklet: "waiting for frames",
  capturedAudio: "0.00 seconds",
  vad: "waiting for speech",
  lastUtterance: "none",
  transcription: "idle",
  wakeWord: "one-way continuous mode (no wake word required)",
  session: "active (one-way hands-free)",
  backend: "not tested",
  ai: "idle",
  speech: "disabled (one-way mode)",
  whisper: "not checked",
  diagnosticLog: "saved locally on errors",
};

function renderPipelineDiagnostics() {
  const vadSettings = segmenter
    ? `RMS ${segmenter.threshold.toFixed(3)}; min ${Math.round(segmenter.minimumSamples * 1000 / segmenter.sampleRate)} ms; silence ${Math.round(segmenter.silenceSamples * 1000 / segmenter.sampleRate)} ms`
    : "RMS 0.012; min 180 ms; silence 700 ms";
  pipelineOutput.textContent = [
    `Microphone: ${pipelineDiagnostics.microphone}`,
    `AudioContext: ${pipelineDiagnostics.audioContext}`,
    `AudioWorklet: ${pipelineDiagnostics.audioWorklet}`,
    `Captured audio: ${pipelineDiagnostics.capturedAudio}`,
    `VAD: ${pipelineDiagnostics.vad} (${vadSettings})`,
    `Last utterance: ${pipelineDiagnostics.lastUtterance}`,
    `Whisper: ${pipelineDiagnostics.whisper}`,
    `Transcription: ${pipelineDiagnostics.transcription}`,
    `Wake word: ${pipelineDiagnostics.wakeWord}`,
    `Conversation: ${pipelineDiagnostics.session}`,
    `Go backend: ${pipelineDiagnostics.backend}`,
    `AI assistant (Ollama): ${pipelineDiagnostics.ai}`,
    `Windows SAPI: ${pipelineDiagnostics.speech}`,
    `Persistent errors: ${pipelineDiagnostics.diagnosticLog}`,
  ].join("\n");
}

function updatePipelineDiagnostic(stage, status) {
  if (pipelineDiagnostics[stage] === status) {
    return;
  }
  pipelineDiagnostics[stage] = status;
  renderPipelineDiagnostics();
}

function showRawTranscript(transcript) {
  rawTranscriptOutput.textContent = transcript || "(empty transcript)";
  window.clearTimeout(rawTranscriptTimeout);
  rawTranscriptTimeout = window.setTimeout(() => {
    rawTranscriptOutput.textContent = "Transcript cleared.";
  }, 15000);
}

function reportVoiceError(stage, error) {
  const message = error instanceof Error ? error.message : String(error);
  updatePipelineDiagnostic(stage, `ERROR: ${message}`);
  setVoiceState("Error", message);
  const logStage = stage.replace(/[A-Z]/gu, (letter) => `-${letter.toLowerCase()}`);
  void window.jarvis.logVoiceDiagnostic({ stage: logStage, message }).catch((logError) => {
    console.error(`Could not persist ${stage} diagnostic: ${logError.message}`);
  });
}

function setStatus(message) {
  voiceDetail.textContent = message;
}

function setVoiceState(state, detail = "") {
  voiceState = state;
  statusText.textContent = state;
  voiceDetail.textContent = detail;
  document.body.dataset.voiceState = state.toLowerCase().replaceAll(" ", "-");
  document.body.classList.toggle("is-listening", listening);
  if (micBadge) {
    micBadge.textContent = muted ? "Mic: Muted" : listening ? "Mic: Listening" : "Mic: Paused";
    micBadge.classList.toggle("is-on", listening && !muted);
  }
  microphoneIndicator.textContent = muted
    ? "Microphone is muted"
    : listening
      ? "Microphone is on; one-way local voice active"
      : "Microphone is off";
  microphonePrivacy.textContent = muted
    ? "Microphone is muted."
    : listening
      ? "Continuous offline speech recognition is active; one-way silent execution."
      : "Listening is paused; the microphone is off.";
  updateMicrophoneButtons();
  window.jarvis.setVoiceState(state, detail);
}

function updateTaskCountersDisplay() {
  let active = 0;
  let pending = 0;
  let completed = 0;
  let failed = 0;
  let pendingPerm = false;
  for (const t of liveTasks.values()) {
    if (t.status === "running") {
      active += 1;
    } else if (t.status === "queued") {
      pending += 1;
    } else if (t.status === "completed") {
      completed += 1;
    } else if (t.status === "failed" || t.status === "timed_out") {
      failed += 1;
    } else if (t.status === "permission_required") {
      pendingPerm = true;
    }
  }
  if (countActiveEl) countActiveEl.textContent = String(active);
  if (countPendingEl) countPendingEl.textContent = String(pending);
  if (countCompletedEl) countCompletedEl.textContent = String(completed);
  if (countFailedEl) countFailedEl.textContent = String(failed);
  if (permissionBadge) {
    permissionBadge.hidden = !pendingPerm;
  }
  document.body.classList.toggle("has-active-tasks", active + pending > 0);
  document.body.classList.toggle("has-pending-permission", pendingPerm);
  if (active > 0) {
    document.body.dataset.execState = "running";
  } else if (pending > 0) {
    document.body.dataset.execState = "pending";
  } else {
    document.body.dataset.execState = "";
  }
}

function addMessage(role, text) {
  conversation.querySelector(".empty-state")?.remove();
  const message = document.createElement("div");
  message.className = `message ${role}`;
  message.textContent = text;
  conversation.append(message);
  conversation.scrollTop = conversation.scrollHeight;
}

function appendAssistantDelta(delta) {
  if (typeof delta !== "string" || delta.length === 0) {
    return;
  }
  if (!streamingMessage) {
    conversation.querySelector(".empty-state")?.remove();
    streamingMessage = document.createElement("div");
    streamingMessage.className = "message assistant streaming";
    conversation.append(streamingMessage);
  }
  streamingMessage.textContent += delta;
  conversation.scrollTop = conversation.scrollHeight;
}

function finishAssistantStream(text) {
  if (streamingMessage) {
    streamingMessage.textContent = text;
    streamingMessage.classList.remove("streaming");
    streamingMessage = undefined;
  } else {
    addMessage("assistant", text);
  }
}

function discardAssistantStream() {
  if (streamingMessage) {
    streamingMessage.remove();
    streamingMessage = undefined;
  }
}

async function refreshMediaSession() {
  if (mediaPollPending || !window.jarvis?.getMediaState) {
    return;
  }
  mediaPollPending = true;
  try {
    const res = await window.jarvis.getMediaState();
    const audio = res?.data?.audio;
    const sessions = Array.isArray(audio?.sessions) ? audio.sessions : [];
    const playingSession = sessions.find((s) => String(s?.status || "").toLowerCase() === "playing") || null;
    activeMediaState = { playing: Boolean(playingSession), session: playingSession };
    segmenter?.setMediaPlaying?.(activeMediaState.playing);
  } catch {
    // Non-fatal: desktop media status check may fail during startup or headless mode.
  } finally {
    mediaPollPending = false;
  }
}

async function duckMediaForVoice() {
  if (audioDuckedByVoice || voiceSettings?.duckAudioOnVoice === false || !activeMediaState.playing || !window.jarvis?.duckAudio) {
    return;
  }
  audioDuckedByVoice = true;
  window.clearTimeout(mediaDuckRestoreTimer);
  try {
    await window.jarvis.duckAudio();
  } catch {
    audioDuckedByVoice = false;
  }
}

async function restoreMediaAfterVoice() {
  window.clearTimeout(mediaDuckRestoreTimer);
  if (!audioDuckedByVoice || !window.jarvis?.restoreAudio) {
    return;
  }
  audioDuckedByVoice = false;
  try {
    await window.jarvis.restoreAudio();
  } catch {
    // Ignore transient restore errors.
  }
}

async function speak(text, options = {}) {
  const spokenText = String(text || "").trim();
  if (!spokenText || !window.jarvis?.speak) {
    return;
  }
  const twoWay = voiceSettings?.communicationMode === "two-way";
  if (!twoWay && !options?.conversational && !options?.force) {
    return;
  }
  speaking = true;
  lastSpokenText = spokenText;
  if (listening) {
    setVoiceState("Speaking");
  }
  try {
    await window.jarvis.speak(spokenText, options);
  } catch (error) {
    updatePipelineDiagnostic("speech", `speech warning: ${error.message}`);
  } finally {
    speaking = false;
    speechEndedAt = Date.now();
    postSpeechCooldownUntil = speechEndedAt + 700;
    if (listening && voiceState !== "Error") {
      setVoiceState(activeExecutions > 0 ? "Executing" : "Listening");
    }
  }
}

async function interruptCurrentSpeech() {
  if (!speaking || !window.jarvis?.interruptSpeech) {
    return;
  }
  try {
    await window.jarvis.interruptSpeech();
  } catch {
    // Ignore interrupt error when speech has already completed.
  } finally {
    speaking = false;
    speechEndedAt = Date.now();
    postSpeechCooldownUntil = speechEndedAt + 350;
  }
}

function updateMicrophoneButtons() {
  microphoneLabel.textContent = voiceSettings?.listeningEnabled
    ? voiceState === "Error" && !listening ? "Retry microphone" : "Pause listening"
    : "Resume listening";
  muteButton.textContent = muted ? "Unmute microphone" : "Mute microphone";
  microphoneButton.disabled = false;
}

function transcriptionLanguage() {
  if (languagePicker.value === "en-US") {
    return "en";
  }
  if (languagePicker.value === "hi-IN") {
    return "hi";
  }
  if (languagePicker.value === "auto") {
    return "auto";
  }
  return voiceSettings?.hinglishLanguage || "auto";
}

function updateInputLevel(samples) {
  const { rms, decibels } = voiceCore.analyzeAudio(samples);
  inputLevelMeter.value = Math.min(1, rms * 8);
  inputLevelLabel.textContent = Number.isFinite(decibels) ? `${Math.round(decibels)} dBFS` : "-inf dBFS";
}

async function refreshMicrophoneDevices() {
  if (!navigator.mediaDevices?.enumerateDevices) {
    microphonePicker.disabled = true;
    microphonePicker.replaceChildren(new Option("Microphone selection unavailable", ""));
    return;
  }
  const devices = (await navigator.mediaDevices.enumerateDevices())
    .filter((device) => device.kind === "audioinput");
  microphonePicker.replaceChildren(new Option("System default", ""));
  devices.forEach((device, index) => {
    const option = new Option(device.label || `Microphone ${index + 1}`, device.deviceId);
    microphonePicker.append(option);
  });
  const selected = voiceSettings?.microphoneDeviceId || "";
  if (selected && !devices.some((device) => device.deviceId === selected)) {
    const unavailable = new Option("Saved microphone unavailable", selected);
    unavailable.disabled = true;
    microphonePicker.append(unavailable);
  }
  microphonePicker.value = selected;
  microphonePicker.disabled = false;
}

async function saveVoiceSetting(key, value) {
  const updated = await window.jarvis.setVoiceSetting(key, value);
  voiceSettings = { ...voiceSettings, ...updated };
  return updated;
}

function renderLatencyMetrics() {
  const format = (value) => value === null ? "not measured" : `${value} ms`;
  latencyOutput.textContent = [
    `Whisper transcription: ${format(latencyMetrics.transcriptionMs)}`,
    `Command routing: ${format(latencyMetrics.routeMs)}`,
    `Command execution: ${format(latencyMetrics.execMs)}`,
    `First AI text token: ${format(latencyMetrics.firstAiTokenMs)}`,
  ].join("\n");
}

function renderVoiceSettings() {
  const models = voiceSettings?.whisperModels || {};
  for (const option of whisperModelPicker.options) {
    const installed = models[option.value];
    option.disabled = installed === false;
    if (option.value === "base") {
      option.textContent = installed === false ? "Whisper Base (not installed)" : "Whisper Base";
    } else if (option.value === "small") {
      option.textContent = installed === false ? "Whisper Small (not installed)" : "Whisper Small";
    }
  }
  whisperModelPicker.value = voiceSettings?.whisperModel || "base";
  if (communicationModePicker) {
    communicationModePicker.value = voiceSettings?.communicationMode === "two-way" ? "two-way" : "one-way";
  }
  if (duckAudioToggle) {
    duckAudioToggle.checked = voiceSettings?.duckAudioOnVoice !== false;
  }
  const wakeToggle = document.querySelector("#require-wake-word");
  if (wakeToggle) {
    wakeToggle.checked = voiceSettings?.requireWakeWord === true;
  }
  document.querySelector("#proactive-enabled").checked = voiceSettings?.proactiveSuggestionsEnabled !== false;
  document.querySelector("#dnd-enabled").checked = voiceSettings?.doNotDisturb === true;
  document.querySelector("#task-announcements").checked = voiceSettings?.announceTaskCompletions !== false;
  document.querySelector("#reminder-announcements").checked = voiceSettings?.announceReminders !== false;
  document.querySelector("#message-announcements").checked = voiceSettings?.announceMessages !== false;
  document.querySelector("#quiet-hours-start").value = voiceSettings?.quietHoursStart || "22:00";
  document.querySelector("#quiet-hours-end").value = voiceSettings?.quietHoursEnd || "08:00";
  document.querySelector("#proactive-cooldown").value = String(voiceSettings?.proactiveCooldownMinutes || 30);
}

function updateWhisperDiagnostics(runtime = voiceSettings?.runtime || {}) {
  updatePipelineDiagnostic(
    "whisper",
    `${runtime.available ? "ready" : runtime.message || "unavailable"}; model=${runtime.selectedModel || voiceSettings?.whisperModel || "unknown"}; executable=${runtime.executablePath || "unknown"}; model path=${runtime.modelPath || "unknown"}`,
  );
}

async function persistVoiceSetting(key, value) {
  try {
    return await saveVoiceSetting(key, value);
  } catch (error) {
    setVoiceState("Error", `Could not save ${key}: ${error.message}`);
    throw error;
  }
}

async function runPerformanceDiagnostics() {
  diagnosticsButton.disabled = true;
  diagnosticsOutput.textContent = "Measuring system usage…";
  try {
    const metrics = await window.jarvis.getDiagnostics();
    const gpu = metrics.gpu.available
      ? `${metrics.gpu.name}: ${metrics.gpu.usedMiB}/${metrics.gpu.totalMiB} MiB VRAM, ${metrics.gpu.utilizationPercent}%`
      : metrics.gpu.error;
    const processes = metrics.appProcesses
      .map((process) => `${process.type} PID ${process.pid}: ${process.cpuPercent}% CPU, ${process.workingSetMiB} MiB`)
      .join("\n");
    diagnosticsOutput.textContent = [
      `Measured: ${metrics.measuredAt}`,
      `System CPU: ${metrics.systemCpuPercent}%`,
      `JARVIS main-process CPU: ${metrics.mainProcessCpuPercent}%`,
      `System RAM: ${metrics.systemMemoryMiB.used}/${metrics.systemMemoryMiB.total} MiB used`,
      `GPU: ${gpu}`,
      "Electron processes:",
      processes || "No Electron process metrics available.",
    ].join("\n");
  } catch (error) {
    diagnosticsOutput.textContent = `Diagnostics failed: ${error.message}`;
  } finally {
    diagnosticsButton.disabled = false;
  }
}

async function stopCapture(nextState = "Sleep", detail = "") {
  captureGeneration += 1;
  listening = false;
  cancelPendingFrameCheck?.();
  cancelPendingFrameCheck = undefined;
  activeConversation = false;
  updateSessionDiagnostic();
  window.clearTimeout(conversationTimer);
  if (audioNode) {
    audioNode.port.onmessage = null;
    audioNode.disconnect();
    audioNode = undefined;
  }
  if (audioSource) {
    audioSource.disconnect();
    audioSource = undefined;
  }
  if (mediaStream) {
    for (const track of mediaStream.getTracks()) {
      track.stop();
    }
    mediaStream = undefined;
  }
  if (audioContext) {
    const context = audioContext;
    audioContext = undefined;
    await context.close();
  }
  updatePipelineDiagnostic("microphone", "off");
  updatePipelineDiagnostic("audioContext", "closed");
  updatePipelineDiagnostic("audioWorklet", "stopped");
  updatePipelineDiagnostic("vad", "paused");
  inputLevelMeter.value = 0;
  inputLevelLabel.textContent = "-inf dBFS";
  document.body.classList.remove("is-listening", "is-awake", "is-user-speaking");
  if (liveTranscriptEl) {
    liveTranscriptEl.textContent = nextState === "Sleep" ? "Listening paused." : detail || "Microphone off.";
  }
  updateMicrophoneButtons();
  setVoiceState(nextState, detail);
}

async function resumeActiveAudioContext(context) {
  if (audioContextResumePending) {
    return false;
  }
  audioContextResumePending = true;
  try {
    const sampleRate = await voiceCore.resumeAudioContext(context);
    updatePipelineDiagnostic("audioContext", `running at ${sampleRate} Hz; Whisper input is 16000 Hz`);
    return true;
  } catch (error) {
    await stopCapture("Error", `Microphone AudioContext could not resume: ${error.message}`);
    reportVoiceError("audioContext", error);
    return false;
  } finally {
    audioContextResumePending = false;
  }
}

async function startCapture() {
  if (listening) {
    if (audioContext && audioContext.state !== "running") {
      await resumeActiveAudioContext(audioContext);
    }
    return;
  }
  if (captureStartPromise) {
    return captureStartPromise;
  }
  if (muted || !voiceSettings?.listeningEnabled) {
    // #region agent log
    agentDebugLog("E", "renderer.js:startCapture", "capture blocked before microphone start", {
      muted,
      listeningEnabled: Boolean(voiceSettings?.listeningEnabled),
      voiceState,
    });
    // #endregion
    await stopCapture("Sleep", muted ? "Microphone is muted." : "Listening is paused.");
    return;
  }
  if (!voiceSettings?.runtime?.available) {
    // #region agent log
    agentDebugLog("B", "renderer.js:startCapture", "offline voice runtime unavailable", {
      message: voiceSettings?.runtime?.message || "",
      whisperModel: voiceSettings?.whisperModel || "",
    });
    // #endregion
    updatePipelineDiagnostic("whisper", voiceSettings?.runtime?.message || "Offline runtime unavailable");
    await stopCapture("Offline", voiceSettings?.runtime?.message || "Configure offline voice recognition.");
    return;
  }
  const generation = ++captureGeneration;
  captureStartPromise = (async () => {
    let failed = false;
    let failureStage = "microphone";
    let frameTimeout;
    try {
      audioFramesReceived = 0;
      capturedSamples = 0;
      updatePipelineDiagnostic("microphone", "requesting access");
      updatePipelineDiagnostic("audioWorklet", "loading");
      updatePipelineDiagnostic("vad", "waiting for speech");
      updatePipelineDiagnostic("transcription", "idle");
      updatePipelineDiagnostic("wakeWord", "waiting for Hey Jarvis");
      failureStage = "audioContext";
      try {
        audioContext = new AudioContext();
      } catch {
        audioContext = new AudioContext({ sampleRate: voiceCore.TARGET_SAMPLE_RATE });
      }
      const context = audioContext;
      context.addEventListener("statechange", () => {
        updatePipelineDiagnostic(
          "audioContext",
          `${context.state} at ${context.sampleRate} Hz; Whisper input is 16000 Hz`,
        );
        if (context.state === "suspended" && listening && audioContext === context) {
          void resumeActiveAudioContext(context);
        }
      });
      const contextReady = voiceCore.resumeAudioContext(context)
        .then((sampleRate) => ({ sampleRate }), (error) => ({ error }));
      failureStage = "audioWorklet";
      const workletReady = context.audioWorklet.addModule("voice-capture-worklet.js")
        .then(() => ({}), (error) => ({ error }));
      updatePipelineDiagnostic("audioContext", `resuming at ${context.sampleRate} Hz`);
      const audioConstraints = {
        channelCount: 1,
        echoCancellation: true,
        noiseSuppression: true,
        autoGainControl: true,
        ...(voiceSettings.microphoneDeviceId ? { deviceId: { exact: voiceSettings.microphoneDeviceId } } : {}),
      };
      failureStage = "microphone";
      const stream = await navigator.mediaDevices.getUserMedia({ audio: audioConstraints });
      if (generation !== captureGeneration || muted || !voiceSettings?.listeningEnabled) {
        for (const track of stream.getTracks()) {
          track.stop();
        }
        return;
      }
      mediaStream = stream;
      const microphoneTrack = mediaStream.getAudioTracks()[0];
      const inputSampleRate = microphoneTrack?.getSettings?.().sampleRate;
      const inputName = microphoneTrack?.label || "default input";
      updatePipelineDiagnostic(
        "microphone",
        `access granted: ${inputName}${inputSampleRate ? ` (${inputSampleRate} Hz)` : ""}`,
      );
      microphoneTrack?.addEventListener("mute", () => {
        updatePipelineDiagnostic("microphone", "input track is muted");
      });
      microphoneTrack?.addEventListener("unmute", () => {
        updatePipelineDiagnostic("microphone", microphoneTrack.label || "input track active");
      });
      microphoneTrack?.addEventListener("ended", () => {
        if (generation === captureGeneration) {
          reportVoiceError("microphone", new Error("The selected microphone track ended."));
        }
      });
      void refreshMicrophoneDevices().catch((error) => {
        microphonePicker.title = `Could not enumerate microphone devices: ${error.message}`;
      });
      failureStage = "audioContext";
      const contextStatus = await contextReady;
      if (generation !== captureGeneration || muted || !voiceSettings?.listeningEnabled) {
        await stopCapture("Sleep", muted ? "Microphone is muted." : "Listening is paused.");
        return;
      }
      if (contextStatus.error) {
        throw contextStatus.error;
      }
      const actualSampleRate = contextStatus.sampleRate;
      updatePipelineDiagnostic(
        "audioContext",
        `running at ${actualSampleRate} Hz; Whisper input is 16000 Hz`,
      );
      failureStage = "audioWorklet";
      const workletStatus = await workletReady;
      if (workletStatus.error) {
        throw workletStatus.error;
      }
      updatePipelineDiagnostic("audioWorklet", "ready; waiting for microphone frames");
      if (generation !== captureGeneration || muted || !voiceSettings?.listeningEnabled) {
        await stopCapture("Sleep", muted ? "Microphone is muted." : "Listening is paused.");
        return;
      }
      audioSource = audioContext.createMediaStreamSource(mediaStream);
      audioNode = new AudioWorkletNode(audioContext, "jarvis-capture", {
        numberOfInputs: 1,
        numberOfOutputs: 1,
        outputChannelCount: [1],
      });
      const mutedOutput = audioContext.createGain();
      mutedOutput.gain.value = 0;
      segmenter = new voiceCore.VoiceActivitySegmenter({
        sampleRate: context.sampleRate,
        threshold: 0.022,
        onsetMs: 90,
        silenceMs: 520,
        preRollMs: 260,
        minimumMs: 260,
        maximumMs: 18000,
        adaptive: true,
      });
      bargeInDetector = new voiceCore.VoiceOnsetDetector({
        sampleRate: context.sampleRate,
        threshold: 0.035,
        minimumMs: 160,
      });
      let resolveFirstFrame;
      const firstAudioFrame = new Promise((resolve) => {
        resolveFirstFrame = resolve;
        cancelPendingFrameCheck = () => resolve(false);
      });
      audioNode.port.onmessage = ({ data }) => {
        const input = data instanceof Float32Array ? data : new Float32Array(data);
        if (generation !== captureGeneration || audioContext !== context || input.length === 0) {
          return;
        }
        audioFramesReceived += 1;
        capturedSamples += input.length;
        if (resolveFirstFrame) {
          resolveFirstFrame(true);
          resolveFirstFrame = undefined;
          cancelPendingFrameCheck = undefined;
        }
        const now = Date.now();
        if (now - lastPipelineRenderAt >= 500) {
          lastPipelineRenderAt = now;
          updatePipelineDiagnostic(
            "audioWorklet",
            `receiving ${audioFramesReceived} frames at ${context.sampleRate} Hz`,
          );
          updatePipelineDiagnostic(
            "capturedAudio",
            `${(capturedSamples / context.sampleRate).toFixed(2)} seconds received`,
          );
        }
        if (now - inputLevelUpdatedAt >= 125) {
          inputLevelUpdatedAt = now;
          updateInputLevel(input);
        }
        if (speaking || voiceState === "Speaking") {
          if (!bargeInRequested && bargeInDetector?.push(input)) {
            bargeInRequested = true;
            void interruptCurrentSpeech().catch((error) => {
              reportVoiceError("speech", new Error(`Could not interrupt speech: ${error.message}`));
            });
          }
          // Do not accumulate JARVIS's own speaker output into the VAD segmenter.
          segmenter.reset();
          document.body.classList.remove("is-user-speaking");
          updatePipelineDiagnostic("vad", "paused while JARVIS is speaking");
          return;
        }
        bargeInDetector?.reset();
        bargeInRequested = false;
        if (Date.now() < postSpeechCooldownUntil) {
          segmenter.reset();
          document.body.classList.remove("is-user-speaking");
          return;
        }
        const segmentWasActive = segmenter.active;
        const utterance = segmenter.push(input);
        if (!segmentWasActive && segmenter.active) {
          utteranceSeq += 1;
          lastPartialCheckAt = now;
          segmentCapturedWhileSpeaking = speaking || voiceState === "Speaking";
          void duckMediaForVoice();
        }
        document.body.classList.toggle("is-user-speaking", segmenter.active);
        if (segmenter.active) {
          updatePipelineDiagnostic(
            "vad",
            `speech detected; adaptive threshold ${segmenter.threshold.toFixed(3)} RMS`,
          );
        } else if (!utterance) {
          updatePipelineDiagnostic("vad", "waiting for speech");
        }
        if (utterance) {
          const seq = utteranceSeq;
          const durationSeconds = utterance.length / context.sampleRate;
          updatePipelineDiagnostic("lastUtterance", `${durationSeconds.toFixed(2)} seconds`);
          const speechLike = voiceCore.isSpeechLikeAudio(utterance, context.sampleRate);
          if (speechLike) {
            updatePipelineDiagnostic("vad", "utterance accepted; sending to Whisper");
            queueTranscription(utterance, context.sampleRate, seq);
          } else {
            updatePipelineDiagnostic("vad", "utterance rejected by speech-quality filter");
          }
        }
      };
      audioSource.connect(audioNode);
      audioNode.connect(mutedOutput);
      mutedOutput.connect(audioContext.destination);
      if (generation !== captureGeneration) {
        await stopCapture("Sleep", "Listening is paused.");
        return;
      }
      listening = true;
      updateMicrophoneButtons();
      refreshConversationSession();
      setVoiceState("Listening", "Listening for commands and questions.");
      failureStage = "audioWorklet";
      const receivedAudioFrame = await Promise.race([
        firstAudioFrame,
        new Promise((resolve, reject) => {
          frameTimeout = window.setTimeout(
            () => reject(new Error("AudioWorklet received no microphone audio frames within 3 seconds.")),
            3000,
          );
        }),
      ]);
      window.clearTimeout(frameTimeout);
      if (!receivedAudioFrame || generation !== captureGeneration) {
        return;
      }
      updatePipelineDiagnostic("audioWorklet", `receiving microphone frames (${audioFramesReceived} received)`);
      setVoiceState("Listening", "Continuous listening active.");
    } catch (error) {
      failed = true;
      window.clearTimeout(frameTimeout);
      // #region agent log
      agentDebugLog("A", "renderer.js:startCapture", "capture failed", {
        failureStage,
        error: error.message,
      });
      // #endregion
      await stopCapture("Error", `Could not start voice capture: ${error.message}`);
      reportVoiceError(failureStage, error);
    } finally {
      captureStartPromise = undefined;
      if (!failed && !listening && voiceSettings?.listeningEnabled && !muted && generation !== captureGeneration) {
        void startCapture();
      }
    }
  })();
  return captureStartPromise;
}

function updateSessionDiagnostic() {
  const status = listening
    ? `continuous one-way listening (${activeExecutions > 0 ? `${activeExecutions} executing` : "ready"})`
    : "paused";
  updatePipelineDiagnostic("session", status);
}

function endConversationSession() {
  window.clearTimeout(conversationTimer);
  conversationTimer = undefined;
  activeConversation = listening;
  updateSessionDiagnostic();
  if (listening && voiceState !== "Error") {
    setVoiceState("Listening");
  }
}

function refreshConversationSession() {
  activeConversation = true;
  window.clearTimeout(conversationTimer);
  updateSessionDiagnostic();
  if (listening && voiceState !== "Error" && activeExecutions === 0) {
    setVoiceState("Listening");
  }
}

function isPausePhrase(text) {
  const normalized = voiceCore.normalizeSpeechText(text);
  return [
    "stop listening", "pause listening", "go to sleep",
    "सुनना बंद करो", "सुनना बंद कर", "चुप हो जाओ",
  ].some((phrase) => normalized.includes(phrase));
}

function isImmediateStopPhrase(text) {
  const normalized = voiceCore.normalizeSpeechText(text);
  return [
    "stop", "stop all", "stop everything", "cancel", "cancel all", "abort",
    "emergency stop", "ruko", "roko", "band karo", "रुक जाओ", "रुको",
  ].includes(normalized);
}

async function queuePartialInspection(samples, sampleRate, seq) {
  if (!listening || partialInFlight || seq === earlyExecutedSeq) {
    return;
  }
  partialInFlight = true;
  try {
    const mono16k = voiceCore.resampleTo16k(samples, sampleRate);
    const wav = voiceCore.encodeWav(mono16k, voiceCore.TARGET_SAMPLE_RATE);
    const partial = await window.jarvis.transcribeAudio(wav, transcriptionLanguage());
    const clean = voiceCore.sanitizeTranscript(partial);
    if (!clean || !listening) {
      return;
    }
    if (liveTranscriptEl) {
      liveTranscriptEl.textContent = `Live: ${clean}`;
    }
    const wake = voiceCore.extractWakeCommand(clean);
    const cmdText = voiceCore.normalizeCommand(wake.activated ? wake.command : clean);
    if (isPausePhrase(cmdText || clean)) {
      earlyExecutedSeq = seq;
      segmenter?.reset();
      await window.jarvis.setVoiceControl("pause");
      return;
    }
    if (isImmediateStopPhrase(cmdText)) {
      earlyExecutedSeq = seq;
      segmenter?.reset();
      await triggerEmergencyStop(clean);
    }
  } catch {
    // Partial inspection errors are non-fatal; final utterance transcription retries cleanly.
  } finally {
    partialInFlight = false;
  }
}

async function triggerEmergencyStop(reasonText = "stop") {
  setVoiceState("Stopped", "Cancelling active commands…");
  if (commandBadge) {
    commandBadge.textContent = "Command: STOP ALL";
    commandBadge.classList.add("is-detected");
  }
  try {
    const res = await window.jarvis.cancelAll();
    addMessage("user", reasonText);
    addMessage("assistant", res?.output || "Stopped active tasks.");
  } catch (error) {
    addMessage("assistant", `Stop error: ${error.message}`);
  } finally {
    if (listening) {
      setVoiceState("Listening");
    }
  }
}

function queueTranscription(samples, sampleRate, seq = utteranceSeq) {
  transcriptionQueue = transcriptionQueue.then(async () => {
    if (!listening) {
      return;
    }
    if (seq === earlyExecutedSeq) {
      return;
    }
    let failed = false;
    const durationSeconds = samples.length / sampleRate;
    updatePipelineDiagnostic("transcription", `encoding ${durationSeconds.toFixed(2)} second utterance`);
    const transcriptionStartedAt = Date.now();
    try {
      const mono16k = voiceCore.resampleTo16k(samples, sampleRate);
      const prepared = voiceCore.prepareSpeechAudioForWhisper(mono16k, voiceCore.TARGET_SAMPLE_RATE);
      const wav = voiceCore.encodeWav(prepared, voiceCore.TARGET_SAMPLE_RATE);
      updatePipelineDiagnostic(
        "whisper",
        `${voiceSettings?.whisperModel || "base"} model; ${sampleRate} Hz → 16000 Hz; ${wav.byteLength} byte WAV`,
      );
      updatePipelineDiagnostic("transcription", "transcribing offline with Whisper");
      const transcript = await window.jarvis.transcribeAudio(wav, transcriptionLanguage());
      latencyMetrics.transcriptionMs = Date.now() - transcriptionStartedAt;
      renderLatencyMetrics();
      showRawTranscript(transcript);
      if (liveTranscriptEl && transcript) {
        liveTranscriptEl.textContent = transcript;
      }
      updatePipelineDiagnostic(
        "transcription",
        transcript ? `transcript received in ${latencyMetrics.transcriptionMs} ms` : "Whisper returned no text",
      );
      const transcriptValid = voiceCore.isValidTranscript(transcript);
      if (!transcriptValid) {
        updatePipelineDiagnostic("wakeWord", "transcript rejected as empty, invalid, or hallucinated");
        if (activeExecutions === 0) {
          void restoreMediaAfterVoice();
        }
        return;
      }
      if ((segmentCapturedWhileSpeaking || Date.now() - speechEndedAt < 1800) &&
        voiceCore.resemblesEcho(transcript, lastSpokenText)) {
        updatePipelineDiagnostic("wakeWord", "self-speech echo rejected");
        if (activeExecutions === 0) {
          void restoreMediaAfterVoice();
        }
        return;
      }
      if (voiceCore.resemblesPlayingMedia(transcript, activeMediaState.session)) {
        updatePipelineDiagnostic("wakeWord", "background media lyrics/audio filtered");
        if (activeExecutions === 0) {
          void restoreMediaAfterVoice();
        }
        return;
      }
      const now = Date.now();
      if (voiceCore.isDuplicateTranscript(
        transcript,
        lastAcceptedTranscript,
        now - lastAcceptedTranscriptAt,
        2500,
      )) {
        updatePipelineDiagnostic("transcription", "duplicate transcript suppressed");
        if (activeExecutions === 0) {
          void restoreMediaAfterVoice();
        }
        return;
      }
      if (await handleTranscript(transcript)) {
        lastAcceptedTranscript = transcript;
        lastAcceptedTranscriptAt = now;
      } else if (activeExecutions === 0) {
        void restoreMediaAfterVoice();
      }
    } catch (error) {
      failed = true;
      reportVoiceError("transcription", error);
    } finally {
      if (listening && voiceState !== "Error" && !failed) {
        setVoiceState(activeExecutions > 0 ? "Executing" : "Listening");
      }
    }
  }).catch((error) => {
    reportVoiceError("transcription", new Error(`Offline transcription queue failed: ${error.message}`));
  });
}

function enqueueCommand(command, spoken = true, originalTranscript = command) {
  return executeCommand(command, spoken, originalTranscript);
}

async function handleTranscript(transcript) {
  const preservedTranscript = String(transcript || "");
  const safeTranscript = voiceCore.sanitizeTranscript(preservedTranscript);
  if (!listening || !safeTranscript) {
    return false;
  }
  const wake = voiceCore.extractWakeCommand(safeTranscript);
  const resolvedCommand = wake.activated ? wake.command : safeTranscript.trim();
  const command = resolvedCommand ? voiceCore.normalizeCommand(resolvedCommand) : "";
  if (!command) {
    return false;
  }
  if (isPausePhrase(command || safeTranscript)) {
    void interruptCurrentSpeech();
    await window.jarvis.setVoiceControl("pause");
    updatePipelineDiagnostic("wakeWord", "pause phrase recognized");
    return true;
  }
  if (isImmediateStopPhrase(command)) {
    void interruptCurrentSpeech();
    await triggerEmergencyStop(preservedTranscript);
    return true;
  }
  if (!voiceCore.shouldAcceptHandsFreeCommand(command, wake.activated, {
    requireWakeWord: voiceSettings?.requireWakeWord === true,
    communicationMode: voiceSettings?.communicationMode || "one-way",
  })) {
    const reason = voiceSettings?.requireWakeWord && !wake.activated
      ? "wake word required"
      : "ignored non-command ambient speech";
    updatePipelineDiagnostic("wakeWord", `${reason}: ${command}`);
    if (commandBadge) {
      commandBadge.textContent = voiceSettings?.requireWakeWord && !wake.activated
        ? `Say "Hey Jarvis": "${command}"`
        : `Ignored chatter: "${command.slice(0, 36)}"`;
      commandBadge.classList.remove("is-detected");
    }
    return false;
  }
  updatePipelineDiagnostic("wakeWord", wake.activated ? "wake prefix stripped; command detected" : "command detected");
  if (commandBadge) {
    commandBadge.textContent = `Command: ${command.slice(0, 48)}`;
    commandBadge.classList.add("is-detected");
  }
  // Dispatch non-blockingly so continuous listening stays active while commands execute!
  void enqueueCommand(command, true, preservedTranscript).catch((error) => {
    setVoiceState("Error", `Could not run command: ${error.message}`);
  });
  return true;
}

function addIntegrationButton(container, action, account, provider = "google") {
  const button = document.createElement("button");
  button.type = "button";
  button.dataset.integrationAction = action;
  button.dataset.integrationProvider = provider;
  if (account) {
    button.dataset.account = account;
  }
  const labels = {
    connect: "Connect",
    configure: "Configure",
    test: "Test connection",
    disconnect: "Disconnect",
    "emergency-stop-on": "Emergency stop",
    "emergency-stop-off": "Resume communications",
  };
  button.textContent = labels[action];
  container.append(button);
}

function renderIntegrations(statuses) {
  integrationsList.replaceChildren();
  for (const status of statuses || []) {
    const card = document.createElement("article");
    card.className = "integration-card";

    const title = document.createElement("h3");
    title.textContent = status.name;
    card.append(title);

    const connectedAccounts = Array.isArray(status.accounts) ? status.accounts : [];
    const isGoogle = status.provider === "google";
    const isDesktop = status.provider === "whatsapp-desktop" || status.provider === "outlook";
    const summary = document.createElement("p");
    summary.textContent = connectedAccounts.length
      ? `${connectedAccounts.length} account${connectedAccounts.length === 1 ? "" : "s"} connected`
      : status.configured
        ? isGoogle ? "OAuth configured; no account connected"
          : isDesktop ? "Desktop automation available on Windows" : "Credentials configured"
        : isGoogle ? "OAuth client not configured"
          : isDesktop ? "Available on Windows only" : "Credentials not configured";
    card.append(summary);
    if (status.emergencyStopped) {
      const notice = document.createElement("p");
      notice.textContent = "Emergency stop is active.";
      card.append(notice);
    }

    const capabilities = document.createElement("ul");
    capabilities.className = "integration-capabilities";
    for (const capability of status.capabilities || []) {
      const item = document.createElement("li");
      item.textContent = capability;
      capabilities.append(item);
    }
    card.append(capabilities);

    const providerActions = document.createElement("div");
    providerActions.className = "integration-actions";
    if (isGoogle) {
      addIntegrationButton(providerActions, "connect", undefined, status.provider);
      addIntegrationButton(providerActions, status.emergencyStopped ? "emergency-stop-off" : "emergency-stop-on", undefined, status.provider);
    } else if (!isDesktop) {
      addIntegrationButton(providerActions, "test", undefined, status.provider);
    }
    if (!isDesktop) {
      addIntegrationButton(providerActions, "configure", undefined, status.provider);
    }
    card.append(providerActions);

    for (const account of connectedAccounts) {
      const accountRow = document.createElement("p");
      accountRow.textContent = account.email;
      card.append(accountRow);
      const accountActions = document.createElement("div");
      accountActions.className = "integration-actions";
      addIntegrationButton(accountActions, "test", account.email, status.provider);
      addIntegrationButton(accountActions, "disconnect", account.email, status.provider);
      card.append(accountActions);
    }
    integrationsList.append(card);
  }
}

async function loadIntegrations() {
  try {
    const result = await window.jarvis.getIntegrations();
    renderIntegrations(result.data);
  } catch (error) {
    integrationsList.replaceChildren();
    const message = document.createElement("p");
    message.className = "empty-state";
    message.textContent = `Could not load connections: ${error.message}`;
    integrationsList.append(message);
  }
}

function renderTasks(tasks) {
  backgroundTasks.replaceChildren();
  if (!tasks.length) {
    const empty = document.createElement("p");
    empty.className = "empty-state";
    empty.textContent = "No background tasks yet.";
    backgroundTasks.append(empty);
    return;
  }
  for (const task of tasks) {
    const row = document.createElement("article");
    row.className = "background-task";
    const details = document.createElement("div");
    const title = document.createElement("strong");
    title.textContent = task.description;
    const status = document.createElement("p");
    status.textContent = `${task.status}${task.output ? ` — ${task.output}` : ""}${task.error ? ` — ${task.error}` : ""}`;
    details.append(title, status);
    row.append(details);
    if (task.status === "queued" || task.status === "running") {
      const cancel = document.createElement("button");
      cancel.type = "button";
      cancel.textContent = "Cancel";
      cancel.dataset.cancelTask = task.id;
      row.append(cancel);
    }
    backgroundTasks.append(row);
  }
}

async function pollBackgroundTasks() {
  if (taskPollPending) {
    return;
  }
  taskPollPending = true;
  try {
    const response = await window.jarvis.getTasks();
    const tasks = Array.isArray(response.data) ? response.data : [];
    renderTasks(tasks);
    for (const task of tasks) {
      const previousStatus = knownTaskStates.get(task.id);
      const createdDuringSession = Date.parse(task.createdAt) >= rendererStartedAt;
      const changedSinceObserved = taskBaselineLoaded && previousStatus && previousStatus !== task.status;
      if (task.status === "completed" && task.output && !announcedTaskIds.has(task.id) &&
        (changedSinceObserved || (!previousStatus && createdDuringSession))) {
        announcedTaskIds.add(task.id);
        addMessage("assistant", task.output);
        document.body.dataset.execState = "completed";
        window.setTimeout(() => updateTaskCountersDisplay(), 1000);
      } else if ((task.status === "failed" || task.status === "timed_out") &&
        !announcedTaskIds.has(task.id) &&
        (changedSinceObserved || (!previousStatus && createdDuringSession))) {
        announcedTaskIds.add(task.id);
        addMessage("assistant", `${task.description}: ${task.error}`);
        document.body.dataset.execState = "failed";
        window.setTimeout(() => updateTaskCountersDisplay(), 1200);
      }
      knownTaskStates.set(task.id, task.status);
    }
    taskBaselineLoaded = true;
    const active = tasks.some((task) => task.status === "queued" || task.status === "running");
    if (active && activeExecutions === 0 && voiceState !== "Error") {
      setVoiceState("Working in background", "JARVIS is running a background task.");
    } else if (!active && voiceState === "Working in background") {
      setVoiceState(listening ? "Listening" : "Sleep");
    }
  } catch (error) {
    backgroundTasks.replaceChildren();
    const message = document.createElement("p");
    message.className = "empty-state";
    message.textContent = `Could not load background tasks: ${error.message}`;
    backgroundTasks.append(message);
  } finally {
    taskPollPending = false;
  }
}

let notificationPollPending = false;

async function pollDesktopNotifications() {
  if (notificationPollPending || typeof window.jarvis.getNotifications !== "function") {
    return;
  }
  notificationPollPending = true;
  try {
    const response = await window.jarvis.getNotifications();
    const items = Array.isArray(response.data) ? response.data : [];
    if (!items.length) {
      return;
    }
    const lines = [];
    for (const item of items) {
      const who = item.contact || item.title || "someone";
      const appName = item.app === "whatsapp" ? "WhatsApp" : "Outlook";
      const body = item.body ? `: ${item.body}` : "";
      lines.push(`New ${appName} message from ${who}${body}`);
    }
    const announcement = lines.join("\n");
    addMessage("assistant", announcement);
  } catch {
    // Backend may be restarting; notifications are best-effort.
  } finally {
    notificationPollPending = false;
  }
}

async function runIntegrationAction(action, account, provider) {
  if (!["google", "whatsapp", "sms"].includes(provider)) {
    return;
  }
  let command;
  if (action === "connect") {
    if (provider !== "google") {
      return;
    }
    command = `connect ${provider}`;
  } else if (action === "emergency-stop-on") {
    if (provider !== "google") {
      return;
    }
    command = "integration emergency-stop on";
  } else if (action === "emergency-stop-off") {
    if (provider !== "google") {
      return;
    }
    command = "integration emergency-stop off";
  } else if (action === "configure") {
    command = `configure ${provider}`;
  } else if (action === "test" && provider === "google" && account) {
    command = `test ${provider} "${account}"`;
  } else if (action === "test" && (provider === "whatsapp" || provider === "sms")) {
    command = `test ${provider}`;
  } else if (action === "disconnect" && account) {
    if (provider !== "google") {
      return;
    }
    command = `disconnect ${provider} "${account}"`;
  } else {
    return;
  }
  await enqueueCommand(command, false);
  await loadIntegrations();
}

async function executeCommand(command, spoken = true, originalTranscript = command) {
  const trimmed = command.trim();
  if (!trimmed) {
    return;
  }

  activeCommandStartedAt = Date.now();
  latencyMetrics.firstAiTokenMs = null;
  renderLatencyMetrics();
  activeExecutions += 1;
  processing = activeExecutions > 0;
  discardAssistantStream();
  addMessage("user", originalTranscript || trimmed);
  setVoiceState("Executing", trimmed.slice(0, 64));
  try {
    updatePipelineDiagnostic("backend", `${spoken ? "spoken" : "typed"} command sent to Go backend`);
    updatePipelineDiagnostic("ai", "dispatched to Go backend");
    const result = await window.jarvis.executeCommand(trimmed, true);
    awaitingBackend = false;
    updatePipelineDiagnostic("backend", "Go backend responded successfully");
    updatePipelineDiagnostic(
      "ai",
      latencyMetrics.firstAiTokenMs === null
        ? "handled locally; no Ollama call needed"
        : "Ollama response completed",
    );
    const reply = result.output || "Done.";
    finishAssistantStream(reply);
    if (commandBadge) {
      commandBadge.textContent = `Done: ${trimmed.slice(0, 42)}`;
      commandBadge.classList.remove("is-detected");
    }
    document.body.dataset.execState = "completed";
    if (/\b(?:play|pause|resume|stop|next|previous|youtube|spotify|vlc|media|gaana)\b/i.test(trimmed)) {
      void refreshMediaSession();
    }
    const shouldSpeak = spoken && (
      voiceSettings?.communicationMode === "two-way" ||
      voiceCore.isConversationalPrompt(trimmed)
    );
    if (shouldSpeak && reply) {
      void speak(reply, { conversational: voiceCore.isConversationalPrompt(trimmed) });
    }
  } catch (error) {
    updatePipelineDiagnostic("ai", "request failed; see backend error");
    if (!pipelineDiagnostics.backend.includes("responded successfully")) {
      reportVoiceError("backend", error);
    }
    discardAssistantStream();
    addMessage("assistant", error.message);
    document.body.dataset.execState = "failed";
    setVoiceState("Error", error.message);
  } finally {
    awaitingBackend = false;
    activeExecutions = Math.max(0, activeExecutions - 1);
    processing = activeExecutions > 0;
    activeCommandStartedAt = 0;
    updateTaskCountersDisplay();
    if (activeExecutions === 0) {
      void restoreMediaAfterVoice();
    }
    if (listening && voiceState !== "Error") {
      setVoiceState(activeExecutions > 0 ? "Executing" : "Listening");
    }
  }
}

microphoneButton.addEventListener("click", () => {
  const shouldResume = !voiceSettings?.listeningEnabled ||
    (voiceState === "Error" && !listening && !captureStartPromise && !muted);
  if (shouldResume) {
    voiceSettings.listeningEnabled = true;
    updateMicrophoneButtons();
    if (!muted) {
      void startCapture();
    }
    void persistVoiceSetting("listeningEnabled", true).catch(async (error) => {
      voiceSettings.listeningEnabled = false;
      await stopCapture("Error", error.message);
      reportVoiceError("microphone", error);
    });
    return;
  }
  void window.jarvis.setVoiceControl("pause")
    .catch((error) => setVoiceState("Error", error.message));
});

muteButton.addEventListener("click", () => {
  void window.jarvis.setVoiceControl(muted ? "unmute" : "mute")
    .catch((error) => setVoiceState("Error", error.message));
});

stopAllButton?.addEventListener("click", () => {
  void triggerEmergencyStop("Emergency Stop");
});

window.jarvis.onVoiceAction((action) => {
  if (!voiceSettings) {
    return;
  }
  if (action === "resume") {
    voiceSettings.listeningEnabled = true;
    void startCapture();
  } else if (action === "pause") {
    voiceSettings.listeningEnabled = false;
    void stopCapture("Sleep", "Listening is paused.");
  } else if (action === "mute") {
    muted = true;
    voiceSettings.muted = true;
    void stopCapture("Sleep", "Microphone is muted.");
  } else if (action === "unmute") {
    muted = false;
    voiceSettings.muted = false;
    if (voiceSettings.listeningEnabled) {
      void startCapture();
    } else {
      void stopCapture("Sleep", "Listening is paused.");
    }
  }
  updateMicrophoneButtons();
});

window.addEventListener("unhandledrejection", (event) => {
  reportVoiceError("renderer", event.reason || new Error("Unhandled renderer promise rejection."));
});

window.addEventListener("error", (event) => {
  reportVoiceError("renderer", new Error(event.message || "Unhandled renderer error."));
});

commandForm.addEventListener("submit", (event) => {
  event.preventDefault();
  void enqueueCommand(commandInput.value, false);
  commandInput.value = "";
});

document.querySelectorAll("[data-command]").forEach((button) => {
  button.addEventListener("click", () => {
    void enqueueCommand(button.dataset.command, false);
  });
});

document.querySelector("#clear-button").addEventListener("click", async () => {
  try {
    await window.jarvis.clearConversation();
    conversation.replaceChildren();
    const emptyState = document.createElement("p");
    emptyState.className = "empty-state";
    emptyState.textContent = "Your recent commands and JARVIS responses will appear here.";
    conversation.append(emptyState);
  } catch (error) {
    setStatus(`Could not clear conversation: ${error.message}`);
  }
});

document.querySelector("#workspace-button").addEventListener("click", async () => {
  try {
    const selected = await window.jarvis.chooseWorkspace();
    workspacePath.textContent = selected;
    setStatus("Workspace updated");
  } catch (error) {
    setStatus(`Could not change workspace: ${error.message}`);
  }
});

document.querySelector("#integrations-button").addEventListener("click", () => {
  document.querySelector(".integrations-panel").scrollIntoView({ behavior: "smooth", block: "center" });
});
microphonePicker.addEventListener("change", () => {
  const selected = microphonePicker.value;
  void persistVoiceSetting("microphoneDeviceId", selected).then(async () => {
    if (voiceSettings?.listeningEnabled && !muted) {
      if (listening) {
        await stopCapture();
      }
      await startCapture();
    } else if (listening) {
      await stopCapture();
    }
  }).catch(() => { });
});
whisperModelPicker.addEventListener("change", () => {
  void persistVoiceSetting("whisperModel", whisperModelPicker.value).then((updated) => {
    updateWhisperDiagnostics(updated.runtime);
    renderVoiceSettings();
  }).catch(() => {
    renderVoiceSettings();
  });
});
communicationModePicker?.addEventListener("change", () => {
  void persistVoiceSetting("communicationMode", communicationModePicker.value).then(() => {
    renderVoiceSettings();
  }).catch(() => {
    renderVoiceSettings();
  });
});
for (const [selector, key] of [
  ["#require-wake-word", "requireWakeWord"],
  ["#duck-audio-enabled", "duckAudioOnVoice"],
  ["#proactive-enabled", "proactiveSuggestionsEnabled"],
  ["#dnd-enabled", "doNotDisturb"],
  ["#task-announcements", "announceTaskCompletions"],
  ["#reminder-announcements", "announceReminders"],
  ["#message-announcements", "announceMessages"],
]) {
  document.querySelector(selector).addEventListener("change", (event) => {
    void persistVoiceSetting(key, event.currentTarget.checked).catch(() => {
      renderVoiceSettings();
    });
  });
}
for (const [selector, key] of [
  ["#quiet-hours-start", "quietHoursStart"],
  ["#quiet-hours-end", "quietHoursEnd"],
]) {
  document.querySelector(selector).addEventListener("change", (event) => {
    void persistVoiceSetting(key, event.currentTarget.value).catch(() => {
      renderVoiceSettings();
    });
  });
}
document.querySelector("#proactive-cooldown").addEventListener("change", (event) => {
  void persistVoiceSetting("proactiveCooldownMinutes", Number(event.currentTarget.value)).catch(() => {
    renderVoiceSettings();
  });
});
diagnosticsButton.addEventListener("click", () => {
  void runPerformanceDiagnostics();
});
document.querySelector("#refresh-integrations").addEventListener("click", () => {
  void loadIntegrations();
});
integrationsList.addEventListener("click", (event) => {
  const button = event.target.closest("[data-integration-action]");
  if (button) {
    void runIntegrationAction(
      button.dataset.integrationAction,
      button.dataset.account,
      button.dataset.integrationProvider,
    );
  }
});
backgroundTasks.addEventListener("click", (event) => {
  const button = event.target.closest("[data-cancel-task]");
  if (button) {
    void enqueueCommand(`cancel task ${button.dataset.cancelTask}`, false);
  }
});

window.jarvis.onVoiceState((update) => {
  if (update?.state && update.state !== voiceState) {
    voiceState = update.state;
    statusText.textContent = update.state;
    updateMicrophoneButtons();
    if (update.detail) {
      voiceDetail.textContent = update.detail;
    }
  }
});

window.jarvis.onTaskEvent?.((task) => {
  if (!task || !task.id) {
    return;
  }
  liveTasks.set(task.id, task);
  if (Number.isFinite(task.routeMs)) {
    latencyMetrics.routeMs = task.routeMs;
  }
  if (Number.isFinite(task.execMs)) {
    latencyMetrics.execMs = task.execMs;
  }
  if (Number.isFinite(task.routeMs) || Number.isFinite(task.execMs)) {
    renderLatencyMetrics();
  }
  if (liveTasks.size > 60) {
    const oldestKey = liveTasks.keys().next().value;
    liveTasks.delete(oldestKey);
  }
  updateTaskCountersDisplay();
  const formatted = Array.from(liveTasks.values())
    .reverse()
    .slice(0, 20)
    .map((item) => ({
      id: item.id,
      description: item.command || item.description || "Task",
      status: item.status,
      output: item.output || (item.route ? `${item.route} (${item.totalMs || 0} ms)` : ""),
      error: item.error || "",
    }));
  renderTasks(formatted);
});

window.jarvis.onAssistantDelta((update) => {
  const delta = update?.delta;
  appendAssistantDelta(delta);
  if (typeof delta === "string" && activeCommandStartedAt && latencyMetrics.firstAiTokenMs === null) {
    latencyMetrics.firstAiTokenMs = Date.now() - activeCommandStartedAt;
    updatePipelineDiagnostic("ai", "Ollama streaming response received");
    renderLatencyMetrics();
  }
});

async function initializeDesktop() {
  renderPipelineDiagnostics();
  try {
    voiceSettings = await window.jarvis.getVoiceSettings();
    muted = voiceSettings.muted;
    updateWhisperDiagnostics();
    if (voiceSettings.diagnosticLogPath) {
      updatePipelineDiagnostic("diagnosticLog", voiceSettings.diagnosticLogPath);
    }
    renderVoiceSettings();
    renderLatencyMetrics();
    try {
      await refreshMicrophoneDevices();
    } catch (error) {
      setVoiceState("Error", `Could not enumerate microphones: ${error.message}`);
    }
    updateMicrophoneButtons();
    if (voiceSettings.listeningEnabled && !muted) {
      await startCapture();
    } else {
      await stopCapture("Sleep", muted ? "Microphone is muted." : "Listening is paused.");
    }
  } catch (error) {
    setVoiceState("Error", `Could not initialize voice controls: ${error.message}`);
  }
  window.jarvis.getWorkspace().then((workspace) => {
    workspacePath.textContent = workspace;
  }).catch((error) => {
    setStatus(`Could not load workspace: ${error.message}`);
  });
  void loadIntegrations();
  await pollBackgroundTasks();
  taskPollTimer = window.setInterval(() => {
    void pollBackgroundTasks();
  }, 15000);
  void pollDesktopNotifications();
  window.setInterval(() => {
    void pollDesktopNotifications();
  }, 20000);
  void refreshMediaSession();
  window.setInterval(() => {
    if (listening && !muted && activeExecutions === 0) {
      void refreshMediaSession();
    }
  }, 15000);
}

if (navigator.mediaDevices?.addEventListener) {
  navigator.mediaDevices.addEventListener("devicechange", () => {
    void refreshMicrophoneDevices().catch((error) => {
      setVoiceState("Error", `Could not refresh microphone devices: ${error.message}`);
    });
  });
}

void initializeDesktop();
