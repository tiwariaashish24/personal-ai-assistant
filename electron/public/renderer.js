const voiceCore = window.LisaVoiceCore;
const microphoneButton = document.querySelector("#microphone-button");
const microphoneLabel = document.querySelector("#microphone-label");
const muteButton = document.querySelector("#mute-button");
const dictationButton = document.querySelector("#dictation-button");
const appDictationButton = document.querySelector("#app-dictation-button");
const appDictationStatus = document.querySelector("#app-dictation-status");
const languagePicker = document.querySelector("#language");
const microphonePicker = document.querySelector("#microphone-device");
const transcriptionVocabularyInput = document.querySelector("#transcription-vocabulary");
const voicePreRollInput = document.querySelector("#voice-pre-roll");
const voicePostRollInput = document.querySelector("#voice-post-roll");
const communicationModePicker = document.querySelector("#communication-mode");
const voiceEnginePicker = document.querySelector("#voice-engine");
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
const manualDiagnosticOutput = document.querySelector("#manual-diagnostic-output");
const testMicrophoneButton = document.querySelector("#test-microphone-button");
const recordFiveSecondsButton = document.querySelector("#record-five-seconds-button");
const playRecordingButton = document.querySelector("#play-recording-button");
const transcribeRecordingButton = document.querySelector("#transcribe-recording-button");
const testGeminiButton = document.querySelector("#test-gemini-button");
const testGeminiAudioButton = document.querySelector("#test-gemini-audio-button");
const testSpeakerButton = document.querySelector("#test-speaker-button");
const testVoicePipelineButton = document.querySelector("#test-voice-pipeline-button");
const exportVoiceDiagnosticsButton = document.querySelector("#export-voice-diagnostics-button");
const latencyOutput = document.querySelector("#latency-output");
const pipelineOutput = document.querySelector("#voice-pipeline-status");
const rawTranscriptOutput = document.querySelector("#raw-transcript");
const micBadge = document.querySelector("#mic-badge");
const commandBadge = document.querySelector("#command-badge");
const permissionBadge = document.querySelector("#permission-badge");
const liveTranscriptEl = document.querySelector("#live-transcript");
const recognizedTranscriptEl = document.querySelector("#recognized-transcript");
const stopAllButton = document.querySelector("#stop-all-button");
const countActiveEl = document.querySelector("#count-active");
const countPendingEl = document.querySelector("#count-pending");
const countCompletedEl = document.querySelector("#count-completed");
const countFailedEl = document.querySelector("#count-failed");
const screenSourcePicker = document.querySelector("#screen-source");
const screenVisionStatus = document.querySelector("#screen-vision-status");
const screenPreview = document.querySelector("#screen-preview");
const screenQuestion = document.querySelector("#screen-question");
const screenLocalText = document.querySelector("#screen-local-text");
const screenObservationIndicator = document.querySelector("#screen-observation-indicator");
const screenRefreshButton = document.querySelector("#screen-refresh-button");
const screenCaptureActiveButton = document.querySelector("#screen-capture-active-button");
const screenCaptureButton = document.querySelector("#screen-capture-button");
const screenReadTextButton = document.querySelector("#screen-read-text-button");
const screenShareButton = document.querySelector("#screen-share-button");
const screenClearButton = document.querySelector("#screen-clear-button");
const screenObservationTarget = document.querySelector("#screen-observation-target");
const screenObservationInterval = document.querySelector("#screen-observation-interval");
const screenObservationExclusions = document.querySelector("#screen-observation-exclusions");
const screenObservationStartButton = document.querySelector("#screen-observation-start");
const screenObservationStopButton = document.querySelector("#screen-observation-stop");
const screenObservationClearButton = document.querySelector("#screen-observation-clear");
const screenObservationMetrics = document.querySelector("#screen-observation-metrics");
const screenObservationContext = document.querySelector("#screen-observation-context");
const screenSharingTarget = document.querySelector("#screen-sharing-target");
const screenSharingSource = document.querySelector("#screen-sharing-source");
const screenSharingInterval = document.querySelector("#screen-sharing-interval");
const screenSharingStartButton = document.querySelector("#screen-sharing-start");
const screenSharingSwitchButton = document.querySelector("#screen-sharing-switch");
const screenSharingPauseButton = document.querySelector("#screen-sharing-pause");
const screenSharingResumeButton = document.querySelector("#screen-sharing-resume");
const screenSharingStopButton = document.querySelector("#screen-sharing-stop");
const screenSharingIndicator = document.querySelector("#screen-sharing-indicator");
const screenSharingStatus = document.querySelector("#screen-sharing-status");
const screenSharingMetrics = document.querySelector("#screen-sharing-metrics");
const screenSharingPreview = document.querySelector("#screen-sharing-preview");
const attachmentAddButton = document.querySelector("#attachment-add-button");
const attachmentPasteButton = document.querySelector("#attachment-paste-button");
const attachmentClearButton = document.querySelector("#attachment-clear-button");
const attachmentDropzone = document.querySelector("#attachment-dropzone");
const attachmentStatus = document.querySelector("#attachment-status");
const attachmentList = document.querySelector("#shared-attachments-list");
const attachmentActiveSelect = document.querySelector("#attachment-active-select");
const attachmentDocumentPreview = document.querySelector("#attachment-document-preview");
const attachmentDocumentTitle = document.querySelector("#attachment-document-title");
const attachmentDocumentMeta = document.querySelector("#attachment-document-meta");
const attachmentDocumentWarning = document.querySelector("#attachment-document-warning");
const attachmentDocumentText = document.querySelector("#attachment-document-text");
const attachmentQuestion = document.querySelector("#attachment-question");
const attachmentQuestionButton = document.querySelector("#attachment-question-button");
const attachmentAnswer = document.querySelector("#attachment-answer");
const attachmentVisualControls = document.querySelector("#attachment-visual-controls");
const attachmentVisualElement = document.querySelector("#attachment-visual-element");
const attachmentVisualButton = document.querySelector("#attachment-visual-button");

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
let audioAnalyser;
let segmenter;
let processing = false;
let activeExecutions = 0;
let streamingMessage;
let transcriptionQueue = Promise.resolve();
let queuedTranscriptionCount = 0;
const MAX_QUEUED_TRANSCRIPTIONS = 4;
let lastAcceptedTranscript = "";
let lastAcceptedTranscriptAt = 0;
let inputLevelUpdatedAt = 0;
let activeCommandStartedAt = 0;
let awaitingBackend = false;
const liveTasks = new Map();
const latencyMetrics = {
  recordingMs: null,
  preprocessingMs: null,
  decoderMs: null,
  cactusMs: null,
  ttftMs: null,
  decodeTps: null,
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
let segmentCapturedNearAssistantSpeech = false;
let speaking = false;
let bargeInDetector;
let bargeInRequested = false;
let postSpeechCooldownUntil = 0;
let lastSpokenText = "";
let speechEndedAt = 0;
let activeMediaState = { playing: false, session: null };
let mediaPollPending = false;
let mediaStatusPromise = Promise.resolve();
let audioDuckedByVoice = false;
let mediaDuckRestoreTimer;
let captureStartPromise;
let cancelPendingFrameCheck;
let audioContextResumePending = false;
let audioFramesReceived = 0;
let capturedSamples = 0;
let expectedAudioSequence = 0;
let audioGaps = 0;
let reorderedAudioFrames = 0;
let clippedSamples = 0;
let analyzedAudioSamples = 0;
let captureRetryCount = 0;
let captureRecoveryTimer;
let captureHealthyTimer;
let captureTrackMuteTimer;
let diagnosticRecording;
let diagnosticAudio;
let diagnosticPlayback = false;
let commandExecutionKeys = new Set();
let manualDictation = false;
let dictationFinalizing = false;
let appVoiceDictationActive = false;
let appVoiceDictationWindow;
let appVoiceDictationGeneration = 0;
let appVoiceDictationWriteQueue = Promise.resolve();
let dictationChunks = [];
let dictationSamples = 0;
let dictationStartSampleOffset = 0;
let dictationSampleRate = 0;
let dictationGeneration = 0;
let dictationPartialInFlight = false;
let dictationPartialPromise = Promise.resolve();
let lastDictationPartialAt = 0;
let lastPipelineRenderAt = 0;
let lastHearingFeedbackAt = 0;
let rawTranscriptTimeout;
let doubleClapDetector;
let clapWakeActive = false;
let standbyRequiresClap = false;
let visualizerPhaseTimer;
let geminiLive = false;
let geminiConnecting = false;
let geminiActivationPending = false;
let geminiConnectGeneration = -1;
let geminiResampler;
let geminiPcmPending = [];
let geminiPcmPendingCount = 0;
let pendingGeminiAudioBuffer;
let geminiTurnAudioBuffer;
let geminiTurnUserTranscriptSeen = false;
let geminiTurnToolCallSeen = false;
let geminiBufferDroppedSamples = 0;
let geminiBufferDropLogAt = 0;
let geminiPlaybackContext;
let geminiPlaybackSources = new Set();
let geminiPlaybackNextTime = 0;
let geminiDrainTimer;
let geminiFailures = 0;
let geminiBroken = false;
let geminiRetryTimer;
let geminiRetryDelay = 5000;
let currentScreenCaptureId;
let screenPreviewExpiryTimer;
let screenCaptureInFlight = false;
let screenShareInFlight = false;
let screenReadTextInFlight = false;
let screenObservationState = "stopped";
let screenSharingActive = false;
let screenSharingPaused = false;
let screenSharingFramesQueued = 0;
let screenSharingFramesSkipped = 0;
let screenGeminiActivationSession = "";
let activeAttachmentId = "";
const sharedAttachments = new Map();
const attachmentProcessing = new Map();
const DICTATION_CHUNK_MS = 24_000;
const DICTATION_OVERLAP_MS = 1_500;
const DICTATION_PREVIEW_WINDOW_MS = 8_000;
const DICTATION_PREVIEW_INTERVAL_MS = 6_000;
const MAX_DICTATION_MS = 15 * 60_000;
const MAX_PENDING_GEMINI_SECONDS = 8;
const pipelineDiagnostics = {
  microphone: "starting",
  audioContext: "not initialized",
  audioWorklet: "waiting for frames",
  capturedAudio: "0.00 seconds",
  audioGaps: "none detected",
  audioFrameOrder: "in order",
  clipping: "0.00%",
  vad: "waiting for speech",
  lastUtterance: "none",
  transcription: "idle",
  wakeWord: "waiting for a double clap",
  media: "not checked",
  session: "active hands-free conversation",
  backend: "not tested",
  ai: "checking provider availability",
  speech: "ready for conversational replies",
  shruti: "not checked",
  gemini: "not checked",
  diagnosticLog: "saved locally on errors",
};

function renderPipelineDiagnostics() {
  const vadSettings = segmenter
    ? `RMS ${segmenter.threshold.toFixed(3)}; min ${Math.round(segmenter.minimumSamples * 1000 / segmenter.sampleRate)} ms; silence ${Math.round(segmenter.silenceSamples * 1000 / segmenter.sampleRate)} ms`
    : "RMS 0.008; min 100 ms; silence 700 ms";
  pipelineOutput.textContent = [
    `Microphone: ${pipelineDiagnostics.microphone}`,
    `AudioContext: ${pipelineDiagnostics.audioContext}`,
    `AudioWorklet: ${pipelineDiagnostics.audioWorklet}`,
    `Captured audio: ${pipelineDiagnostics.capturedAudio}`,
    `Audio gaps: ${pipelineDiagnostics.audioGaps}`,
    `Audio frame order: ${pipelineDiagnostics.audioFrameOrder}`,
    `Clipping: ${pipelineDiagnostics.clipping}`,
    `VAD: ${pipelineDiagnostics.vad} (${vadSettings})`,
    `Last utterance: ${pipelineDiagnostics.lastUtterance}`,
    `Offline speech: ${pipelineDiagnostics.shruti}`,
    `Gemini Live: ${pipelineDiagnostics.gemini}`,
    `Transcription: ${pipelineDiagnostics.transcription}`,
    `Wake trigger: ${pipelineDiagnostics.wakeWord}`,
    `Media playback: ${pipelineDiagnostics.media}`,
    `Conversation: ${pipelineDiagnostics.session}`,
    `Go backend: ${pipelineDiagnostics.backend}`,
    `AI provider: ${pipelineDiagnostics.ai}`,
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

function setScreenVisionStatus(message, active = false) {
  if (screenVisionStatus) screenVisionStatus.textContent = message;
  if (screenObservationIndicator && screenObservationState !== "running") {
    screenObservationIndicator.hidden = !active;
    screenObservationIndicator.textContent = active ? `Screen: ${message}` : "";
  }
}

function renderScreenObservationContext(context = {}) {
  if (!screenObservationContext) return;
  if (!context.updatedAt) {
    screenObservationContext.textContent = "No screen context collected.";
    return;
  }
  const controls = (Array.isArray(context.elements) ? context.elements : []).slice(0, 30)
    .map((element) => `${element.controlType || "UI element"}: ${element.name || "(unnamed)"} [${element.x}, ${element.y}, ${element.width}×${element.height}]`);
  const changes = (Array.isArray(context.recentChanges) ? context.recentChanges : []).slice(-5)
    .map((change) => `${new Date(change.at).toLocaleTimeString()} — ${change.sourceLabel || change.sourceType} (score ${change.score})`);
  const sections = [
    `Application: ${context.processName || "unknown"}`,
    `Window/page: ${context.pageOrDocumentTitle || context.windowTitle || "unknown"}`,
    `Updated: ${new Date(context.updatedAt).toLocaleTimeString()}`,
    context.sensitiveContentDetected ? "Privacy check: sensitive labels or patterns detected." : "Privacy check: no common sensitive patterns detected.",
    context.selectedText ? `Selected text:\n${context.selectedText}` : "Selected text: none detected.",
    context.visibleText ? `Accessible text:\n${context.visibleText}` : "Accessible text: none found.",
    context.ocrText ? `Local OCR text:\n${context.ocrText}` : "Local OCR text: none found.",
    controls.length ? `Visible controls:\n${controls.join("\n")}` : "Visible controls: none found.",
    changes.length ? `Recent screen changes:\n${changes.join("\n")}` : "Recent screen changes: none.",
  ];
  screenObservationContext.textContent = sections.join("\n\n");
}

function applyScreenObservationStatusLegacy(status = {}) {
  screenObservationState = status.state || "stopped";
  const running = screenObservationState === "running";
  if (screenObservationIndicator) {
    screenObservationIndicator.hidden = !running;
    screenObservationIndicator.textContent = running ? "Screen observation is active — Stop to end" : "";
  }
  if (screenObservationStartButton) screenObservationStartButton.disabled = running;
  if (screenObservationStopButton) screenObservationStopButton.disabled = !running;
  if (screenObservationTarget) screenObservationTarget.disabled = running;
  if (screenObservationInterval) screenObservationInterval.disabled = running;
  if (screenObservationExclusions) screenObservationExclusions.disabled = running;
  if (screenSourcePicker) screenSourcePicker.disabled = running;
  if (screenRefreshButton) screenRefreshButton.disabled = running;
  if (screenCaptureActiveButton) screenCaptureActiveButton.disabled = running || screenCaptureInFlight || screenShareInFlight;
  if (screenCaptureButton) screenCaptureButton.disabled = running || screenCaptureInFlight || screenShareInFlight || !screenSourcePicker?.value;
  if (screenReadTextButton) screenReadTextButton.disabled = running || screenReadTextInFlight;
  if (screenShareButton) screenShareButton.disabled = running || screenShareInFlight || !currentScreenCaptureId;
  if (screenClearButton) screenClearButton.disabled = running || screenShareInFlight || !currentScreenCaptureId;
  if (screenObservationMetrics) {
    if (running) {
      const metrics = status.metrics || {};
      const resources = status.resources || {};
      screenObservationMetrics.textContent = [
        `State: active (${status.config?.targetMode || "selected"} target)`,
        `Capture: ${metrics.captureLatencyMs ?? 0} ms; change check: ${metrics.diffLatencyMs ?? 0} ms; JPEG on change: ${metrics.jpegEncodeLatencyMs ?? 0} ms; local analysis: ${metrics.analysisLatencyMs ?? 0} ms`,
        `Frames: ${metrics.captures ?? 0} captured, ${metrics.changes ?? 0} changes, ${metrics.duplicates ?? 0} unchanged`,
        `Interval: ${metrics.currentIntervalMs ?? 0} ms; Electron main CPU: ${resources.cpuPercent ?? 0}%; RSS: ${resources.memoryMB ?? 0} MB`,
      ].join(" | ");
    } else {
      screenObservationMetrics.textContent = status.detail ||
        (screenObservationState === "paused" ? "Observation paused; start it again after reviewing the status." : "Observation is off. Capture and analysis metrics will appear here while it runs.");
    }
  }
  if (Object.hasOwn(status, "context")) renderScreenObservationContext(status.context || {});
  if (screenVisionStatus) {
    screenVisionStatus.textContent = status.detail ||
      (running ? "Local screen observation is active. No screenshots are sent to AI." : screenVisionStatus.textContent);
  }
}

function applyScreenObservationStatus(status = {}) {
  const sharing = status.sharing || null;
  screenSharingActive = Boolean(sharing?.active);
  screenSharingPaused = Boolean(sharing?.active && sharing.paused);
  screenSharingFramesQueued = Number(sharing?.framesQueued || 0);
  screenSharingFramesSkipped = Number(sharing?.framesSkipped || 0);
  applyScreenObservationStatusLegacy(status);

  const running = screenObservationState === "running";
  const sessionActive = running || screenSharingActive;
  if (screenObservationIndicator) {
    screenObservationIndicator.hidden = !sessionActive;
    screenObservationIndicator.textContent = !sessionActive ? ""
      : screenSharingActive ? screenSharingPaused ? "Live screen sharing is paused â€” no frames are being sent" : "Live screen sharing with Gemini is active â€” stop to end"
        : "Local screen observation is active â€” stop to end";
  }
  if (screenObservationStartButton) screenObservationStartButton.disabled = sessionActive;
  if (screenObservationStopButton) screenObservationStopButton.disabled = !sessionActive;
  if (screenObservationTarget) screenObservationTarget.disabled = sessionActive;
  if (screenObservationInterval) screenObservationInterval.disabled = sessionActive;
  if (screenObservationExclusions) screenObservationExclusions.disabled = sessionActive;
  if (screenCaptureActiveButton) screenCaptureActiveButton.disabled = sessionActive || screenCaptureInFlight || screenShareInFlight;
  if (screenCaptureButton) screenCaptureButton.disabled = sessionActive || screenCaptureInFlight || screenShareInFlight || !screenSourcePicker?.value;
  if (screenReadTextButton) screenReadTextButton.disabled = sessionActive || screenReadTextInFlight;
  if (screenShareButton) screenShareButton.disabled = sessionActive || screenShareInFlight || !currentScreenCaptureId;
  if (screenClearButton) screenClearButton.disabled = sessionActive || screenShareInFlight || !currentScreenCaptureId;

  if (screenSharingStartButton) screenSharingStartButton.disabled = sessionActive;
  if (screenSharingSwitchButton) screenSharingSwitchButton.disabled = !screenSharingActive;
  if (screenSharingPauseButton) screenSharingPauseButton.disabled = !screenSharingActive || screenSharingPaused;
  if (screenSharingResumeButton) screenSharingResumeButton.disabled = !screenSharingActive || !screenSharingPaused;
  if (screenSharingStopButton) screenSharingStopButton.disabled = !screenSharingActive;
  if (screenSharingTarget) screenSharingTarget.disabled = running;
  if (screenSharingSource) screenSharingSource.disabled = running;
  if (screenSharingInterval) screenSharingInterval.disabled = running;
  if (screenSharingIndicator) {
    screenSharingIndicator.hidden = !screenSharingActive;
    screenSharingIndicator.textContent = screenSharingActive
      ? screenSharingPaused ? "APPROVED SESSION PAUSED" : "SHARING WITH GEMINI"
      : "";
  }
  if (screenSharingStatus && screenSharingActive) {
    screenSharingStatus.textContent = status.detail || (screenSharingPaused
      ? `Paused for ${sharing?.sourceLabel || "the selected source"}; no additional frames are sent. Resume or stop the session.`
      : `Sharing ${sharing?.sourceLabel || "the selected source"} with Gemini Live. Voice and screen questions use this session.`);
  } else if (screenSharingStatus && status.detail) {
    screenSharingStatus.textContent = status.detail;
  }
  if (screenSharingMetrics) {
    screenSharingMetrics.textContent = screenSharingActive
      ? `Changed frames queued: ${screenSharingFramesQueued}; replaced before send: ${screenSharingFramesSkipped}. The Live API does not expose a receipt acknowledgement for each frame.`
      : "Live frame and response details will appear here during an approved session.";
  }
  if (screenSharingActive && listening && audioContext && voiceSettings?.voiceEngine !== "offline" &&
      !geminiLive && !geminiConnecting && !geminiActivationPending && sharing?.sessionId !== screenGeminiActivationSession) {
    screenGeminiActivationSession = sharing?.sessionId || "shared-screen";
    geminiConnectGeneration = -1;
    void connectGeminiInBackground(captureGeneration, audioContext);
  } else if (!screenSharingActive) {
    screenGeminiActivationSession = "";
  }
  if (screenObservationMetrics && screenSharingActive) {
    const metrics = status.metrics || {};
    const resources = status.resources || {};
    screenObservationMetrics.textContent = [
      `State: ${screenSharingPaused ? "sharing paused" : "sharing with Gemini"} (${status.config?.targetMode || "selected"} target)`,
      `Capture ${metrics.captureLatencyMs ?? 0} ms; diff ${metrics.diffLatencyMs ?? 0} ms; JPEG ${metrics.jpegEncodeLatencyMs ?? 0} ms; local analysis ${metrics.analysisLatencyMs ?? 0} ms`,
      `${metrics.captures ?? 0} captures; ${metrics.changes ?? 0} changes; ${metrics.duplicates ?? 0} duplicates; ${metrics.currentIntervalMs ?? 0} ms interval`,
      `Electron main CPU ${resources.cpuPercent ?? 0}%; RSS ${resources.memoryMB ?? 0} MB`,
    ].join(" | ");
  }
}

async function startScreenObservationFromUI() {
  if (!window.lisa?.startScreenObservation) return;
  if (screenCaptureInFlight || screenShareInFlight) {
    setScreenVisionStatus("Finish the current screen preview or sharing request before starting observation.");
    return;
  }
  if (screenObservationTarget?.value === "selected" && !screenSourcePicker?.value) {
    setScreenVisionStatus("Choose a window or display before starting selected-source observation.");
    return;
  }
  screenObservationStartButton.disabled = true;
  setScreenVisionStatus("Starting local observation…", true);
  try {
    const exclusions = (screenObservationExclusions?.value || "")
      .split(",").map((value) => value.trim()).filter(Boolean);
    const status = await window.lisa.startScreenObservation({
      targetMode: screenObservationTarget?.value || "active",
      sourceId: screenSourcePicker?.value || "",
      intervalMs: Number(screenObservationInterval?.value || 5000),
      exclusions,
    });
    applyScreenObservationStatus(status);
    setScreenVisionStatus("Local screen observation is active. No screenshots are being sent to an AI provider.", true);
  } catch (error) {
    setScreenVisionStatus(`Could not start screen observation: ${error.message}`);
    applyScreenObservationStatus({ state: "stopped", detail: error.message });
  }
}

async function stopScreenObservationFromUI() {
  try {
    const status = screenSharingActive
      ? await window.lisa?.stopScreenSharing?.()
      : await window.lisa?.stopScreenObservation?.();
    applyScreenObservationStatus(status || { state: "stopped" });
    setScreenVisionStatus(status?.detail || "Screen observation stopped.");
  } catch (error) {
    setScreenVisionStatus(`Could not stop screen observation: ${error.message}`);
  }
}

function screenSharingOptions() {
  return {
    targetMode: screenSharingTarget?.value || "active",
    sourceId: screenSharingSource?.value || "",
    intervalMs: Number(screenSharingInterval?.value || 3000),
    exclusions: (document.querySelector("#screen-sharing-exclusions")?.value || "")
      .split(",").map((value) => value.trim()).filter(Boolean),
  };
}

async function startScreenSharingFromUI() {
  if (screenSharingActive || screenObservationState === "running") return;
  if (screenSharingTarget?.value === "selected" && !screenSharingSource?.value) {
    setScreenVisionStatus("Choose a window or display before starting a scoped share.");
    return;
  }
  screenSharingStartButton.disabled = true;
  setScreenVisionStatus("Connecting to Gemini Live; no screen frames are being sent yet.", true);
  try {
    const status = await window.lisa.startScreenSharing(screenSharingOptions());
    if (status?.cancelled) {
      screenSharingStatus.textContent = status.message || "Screen sharing was cancelled.";
      setScreenVisionStatus(status.message || "Screen sharing was cancelled.");
      return;
    }
    applyScreenObservationStatus(status);
    await clearCurrentScreenCapture();
    setScreenVisionStatus(status?.detail || "Scoped live screen sharing is active.", true);
  } catch (error) {
    screenSharingStatus.textContent = `Could not start live sharing: ${error.message}`;
    setScreenVisionStatus(`Could not start live sharing: ${error.message}`);
    applyScreenObservationStatus({ state: "stopped", detail: error.message });
  } finally {
    screenSharingStartButton.disabled = screenSharingActive || screenObservationState === "running";
  }
}

async function switchScreenSharingFromUI() {
  if (!screenSharingActive) return startScreenSharingFromUI();
  screenSharingSwitchButton.disabled = true;
  screenSharingStatus.textContent = "Pausing while LISA asks you to approve the new source…";
  try {
    const status = await window.lisa.switchScreenSharing(screenSharingOptions());
    if (status?.cancelled) screenSharingStatus.textContent = status.message || "Source switch cancelled.";
    else applyScreenObservationStatus(status);
  } catch (error) {
    screenSharingStatus.textContent = `Could not switch the shared source: ${error.message}`;
  } finally {
    screenSharingSwitchButton.disabled = !screenSharingActive;
  }
}

async function pauseScreenSharingFromUI() {
  try {
    const status = await window.lisa.pauseScreenSharing();
    applyScreenObservationStatus(status);
    setScreenVisionStatus(status?.detail || "Screen sharing paused; no new frames are being sent.");
  } catch (error) {
    screenSharingStatus.textContent = `Could not pause sharing: ${error.message}`;
  }
}

async function resumeScreenSharingFromUI() {
  try {
    const status = await window.lisa.resumeScreenSharing();
    applyScreenObservationStatus(status);
    setScreenVisionStatus(status?.detail || "Screen sharing resumed within the approved source scope.", true);
  } catch (error) {
    screenSharingStatus.textContent = `Could not resume sharing: ${error.message}`;
  }
}

function formatAttachmentSize(size) {
  if (!Number.isFinite(size) || size < 0) return "Unknown size";
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KiB`;
  return `${(size / (1024 * 1024)).toFixed(1)} MiB`;
}

function renderSharedAttachments(items = [...sharedAttachments.values()]) {
  if (!attachmentList || !attachmentActiveSelect) return;
  sharedAttachments.clear();
  for (const item of Array.isArray(items) ? items : []) {
    if (item && typeof item.id === "string") sharedAttachments.set(item.id, item);
  }
  if (!sharedAttachments.has(activeAttachmentId)) activeAttachmentId = sharedAttachments.keys().next().value || "";
  attachmentActiveSelect.replaceChildren(new Option("No active document", ""));
  for (const item of sharedAttachments.values()) {
    const option = new Option(item.name, item.id);
    attachmentActiveSelect.add(option);
  }
  attachmentActiveSelect.value = activeAttachmentId;
  attachmentActiveSelect.disabled = sharedAttachments.size === 0;
  if (attachmentQuestionButton) attachmentQuestionButton.disabled = sharedAttachments.get(activeAttachmentId)?.status !== "processed";
  attachmentClearButton.disabled = false;
  attachmentList.replaceChildren();
  if (!sharedAttachments.size && !attachmentProcessing.size) {
    const empty = document.createElement("p");
    empty.className = "empty-state";
    empty.textContent = "No files attached.";
    attachmentList.append(empty);
    return;
  }
  for (const item of sharedAttachments.values()) {
    const card = document.createElement("article");
    card.className = `shared-attachment-card${item.id === activeAttachmentId ? " is-active" : ""}`;
    card.dataset.attachmentId = item.id;
    const preview = document.createElement("div");
    preview.className = "shared-attachment-preview";
    if (item.preview?.type === "image" && typeof item.preview.dataUrl === "string") {
      const image = document.createElement("img");
      image.src = item.preview.dataUrl;
      image.alt = `Preview of ${item.name}`;
      preview.append(image);
    } else {
      preview.textContent = item.kind === "document" ? "DOCUMENT" : item.kind === "text" ? "TEXT" : "FILE";
    }
    const details = document.createElement("div");
    details.className = "shared-attachment-details";
    const name = document.createElement("strong");
    name.textContent = item.name;
    const meta = document.createElement("span");
    meta.textContent = `${item.mimeType} · ${formatAttachmentSize(item.size)}`;
    const state = document.createElement("span");
    const activeJob = [...attachmentProcessing.entries()].find(([, job]) => job.attachmentId === item.id);
    state.textContent = activeJob
      ? `${activeJob[1].message || "Processing locally"} (${activeJob[1].progress ?? 0}%)`
      : item.statusLabel || "Attached locally; choose Process locally";
    details.append(name, meta, state);
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "shared-attachment-remove";
    remove.dataset.removeAttachment = item.id;
    remove.textContent = "Remove";
    remove.setAttribute("aria-label", `Remove ${item.name}`);
    const process = document.createElement("button");
    process.type = "button";
    process.className = "shared-attachment-process";
    if (activeJob) {
      process.dataset.cancelAttachment = activeJob[0];
      process.textContent = "Cancel";
      process.setAttribute("aria-label", `Cancel processing ${item.name}`);
    } else {
      process.dataset.processAttachment = item.id;
      process.textContent = item.status === "processed" ? "View" : item.status === "error" ? "Retry locally" : "Process locally";
      process.setAttribute("aria-label", `${item.status === "processed" ? "View" : "Process locally"}: ${item.name}`);
    }
    const index = document.createElement("button");
    index.type = "button";
    index.className = "shared-attachment-process";
    if (activeJob || item.status !== "processed") {
      index.hidden = true;
    } else {
      index.dataset.indexAttachment = item.id;
      index.textContent = item.indexMetadata?.id === item.digest ? "Re-index" : "Index locally";
      index.setAttribute("aria-label", `${item.indexMetadata?.id === item.digest ? "Re-index" : "Index locally"}: ${item.name}`);
      if (item.indexMetadata?.id === item.digest) {
        const indexState = document.createElement("span");
        indexState.className = "shared-attachment-index-status";
        indexState.textContent = item.indexMetadata.semanticReady
          ? `Semantic search · ${item.indexMetadata.embeddingModel}`
          : "Keyword search · local only";
        details.append(indexState);
      }
    }
    card.append(preview, details, process, index, remove);
    if (item.preview?.type === "text" && item.preview.text) {
      const excerpt = document.createElement("pre");
      excerpt.className = "shared-attachment-text-preview";
      excerpt.textContent = item.preview.text;
      card.append(excerpt);
    }
    attachmentList.append(card);
  }
  for (const [id, item] of attachmentProcessing) {
    if (item.attachmentId) continue;
    const card = document.createElement("article");
    card.className = "shared-attachment-card";
    const preview = document.createElement("div");
    preview.className = "shared-attachment-preview";
    preview.textContent = "LOCAL";
    const details = document.createElement("div");
    details.className = "shared-attachment-details";
    const name = document.createElement("strong");
    name.textContent = item.name || "Preparing attachment";
    const state = document.createElement("span");
    state.textContent = `${item.message || item.status || "Reading locally"} · ${item.progress ?? 0}%`;
    details.append(name, state);
    const cancel = document.createElement("button");
    cancel.type = "button";
    cancel.className = "shared-attachment-remove";
    cancel.dataset.cancelAttachment = id;
    cancel.textContent = "Cancel";
    card.append(preview, details, cancel);
    attachmentList.append(card);
  }
  void window.lisa.setActiveDocument?.(activeAttachmentId).catch(() => {});
}

function setAttachmentProgress(id, update) {
  const previous = attachmentProcessing.get(id) || { name: "attachment", progress: 0 };
  if (update.status === "ready" && update.item) {
    sharedAttachments.set(update.item.id, update.item);
    activeAttachmentId = update.item.id;
    attachmentProcessing.delete(id);
    if (attachmentStatus) attachmentStatus.textContent = `${update.item.name} attached locally. Choose Process locally to extract its content.`;
  } else if (update.status === "error" || update.status === "cancelled") {
    attachmentProcessing.delete(id);
    if (update.kind !== "index" && update.attachmentId && sharedAttachments.has(update.attachmentId)) {
      const item = sharedAttachments.get(update.attachmentId);
      item.status = update.status;
      item.statusLabel = update.message || (update.status === "cancelled" ? "Processing cancelled" : "Local processing failed");
    }
    if (attachmentStatus) attachmentStatus.textContent = update.message || `Could not attach ${update.name || previous.name}.`;
  } else if (update.status === "processed") {
    attachmentProcessing.delete(id);
    if (update.attachmentId && sharedAttachments.has(update.attachmentId)) {
      const item = sharedAttachments.get(update.attachmentId);
      item.status = "processed";
      item.statusLabel = "Processed locally; not shared with AI";
    }
    if (attachmentStatus) attachmentStatus.textContent = update.message || `${update.name || previous.name} processed locally.`;
  } else if (update.status === "indexed") {
    attachmentProcessing.delete(id);
    if (attachmentStatus) attachmentStatus.textContent = update.message || `${update.name || previous.name} indexed locally.`;
  } else {
    attachmentProcessing.set(id, { ...previous, ...update });
    if (update.attachmentId && sharedAttachments.has(update.attachmentId)) {
      const item = sharedAttachments.get(update.attachmentId);
      if (update.status === "processing" && update.kind !== "index") {
        item.status = "processing";
        item.statusLabel = update.message || "Processing locally";
      }
    }
    if (attachmentStatus) attachmentStatus.textContent = `${update.name || previous.name}: ${update.message || "Processing locally"} (${update.progress ?? 0}%).`;
  }
  renderSharedAttachments();
}

async function showAttachmentDocument(id = activeAttachmentId) {
  if (!attachmentDocumentPreview) return;
  if (!id) {
    attachmentDocumentPreview.hidden = true;
    attachmentVisualControls.hidden = true;
    attachmentDocumentText.textContent = "";
    return;
  }
  const item = sharedAttachments.get(id);
  if (!item || item.status !== "processed") {
    attachmentDocumentPreview.hidden = true;
    attachmentVisualControls.hidden = true;
    return;
  }
  attachmentDocumentPreview.hidden = false;
  attachmentDocumentTitle.textContent = item.name;
  attachmentDocumentMeta.textContent = "Loading local previewâ€¦";
  attachmentDocumentText.textContent = "";
  try {
    const doc = await window.lisa.getAttachmentDocument(id);
    if (activeAttachmentId !== id) return;
    if (!doc) throw new Error("The local document content is no longer available.");
    attachmentDocumentMeta.textContent = `${doc.format} Â· ${doc.pageCount || doc.pages?.length || 0} page(s) Â· ${doc.sections?.length || 0} section(s) Â· local only`;
    const warnings = Array.isArray(doc.warnings) ? doc.warnings : [];
    attachmentDocumentWarning.hidden = warnings.length === 0;
    attachmentDocumentWarning.textContent = warnings.join(" ");
    const images = Array.isArray(doc.images) ? doc.images : [];
    attachmentVisualElement.replaceChildren();
    for (const [index, image] of images.entries()) {
      const location = [image.page ? `page ${image.page}` : "", image.location || image.section || `image ${index + 1}`].filter(Boolean).join(" · ");
      attachmentVisualElement.add(new Option(location, image.id));
    }
    attachmentVisualControls.hidden = images.length === 0;
    const content = typeof doc.extractedText === "string" ? doc.extractedText : "";
    const maxPreview = 40000;
    attachmentDocumentText.textContent = content
      ? content.slice(0, maxPreview) + (content.length > maxPreview ? "\n\nâ€¦preview truncated; extracted content remains local in this session." : "")
      : "No text was extracted. This may be a scanned or visual document.";
  } catch (error) {
    attachmentDocumentMeta.textContent = "Local preview unavailable";
    attachmentDocumentText.textContent = error.message;
  }
}

async function processAttachment(id) {
  const item = sharedAttachments.get(id);
  if (!item) return;
  const processId = `document-${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
  attachmentProcessing.set(processId, { processId, attachmentId: id, name: item.name, status: "processing", message: "Preparing local parser", progress: 0 });
  item.status = "processing";
  item.statusLabel = "Preparing local parser";
  activeAttachmentId = id;
  renderSharedAttachments();
  if (attachmentStatus) attachmentStatus.textContent = `${item.name}: local document processing started. No content will be sent to an AI provider.`;
  try {
    const result = await window.lisa.processAttachment(id, processId);
    attachmentProcessing.delete(processId);
    renderSharedAttachments(result.attachments);
    if (result.cancelled) {
      if (attachmentStatus) attachmentStatus.textContent = `${item.name}: local processing cancelled.`;
      return;
    }
    if (attachmentStatus) attachmentStatus.textContent = `${item.name}: extracted locally; content remains on this device.`;
    await showAttachmentDocument(id);
  } catch (error) {
    attachmentProcessing.delete(processId);
    const attachments = await window.lisa.getAttachments().catch(() => [...sharedAttachments.values()]);
    renderSharedAttachments(attachments);
    if (attachmentStatus) attachmentStatus.textContent = `Could not process ${item.name}: ${error.message}`;
  }
}

async function indexAttachment(id) {
  const item = sharedAttachments.get(id);
  if (!item || item.status !== "processed") return;
  const processId = `index-${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
  attachmentProcessing.set(processId, { processId, attachmentId: id, name: item.name, kind: "index", status: "processing", message: "Preparing local index", progress: 0 });
  activeAttachmentId = id;
  renderSharedAttachments();
  if (attachmentStatus) attachmentStatus.textContent = `${item.name}: indexing remains on this device. No document content will be sent to an AI provider.`;
  try {
    const result = await window.lisa.indexAttachment(id, processId);
    attachmentProcessing.delete(processId);
    renderSharedAttachments(result.attachments);
    if (result.cancelled) {
      if (attachmentStatus) attachmentStatus.textContent = `${item.name}: local indexing cancelled.`;
      return;
    }
    const index = result.index;
    if (attachmentStatus) attachmentStatus.textContent = index?.semanticReady
      ? `${item.name}: indexed locally using ${index.embeddingModel}.`
      : index?.warning
        ? `${item.name}: keyword index ready locally. ${index.warning}`
        : `${item.name}: keyword index ready locally. Configure LISA_OLLAMA_EMBEDDING_MODEL to enable optional local embeddings.`;
  } catch (error) {
    attachmentProcessing.delete(processId);
    renderSharedAttachments(await window.lisa.getAttachments().catch(() => [...sharedAttachments.values()]));
    if (attachmentStatus) attachmentStatus.textContent = `Could not index ${item.name}: ${error.message}`;
  }
}

async function askAboutActiveDocument() {
  const question = attachmentQuestion?.value?.trim();
  const item = sharedAttachments.get(activeAttachmentId);
  if (!question || !item || item.status !== "processed") {
    if (attachmentStatus) attachmentStatus.textContent = "Select a locally processed document and enter a question.";
    return;
  }
  attachmentQuestionButton.disabled = true;
  attachmentAnswer.hidden = false;
  attachmentAnswer.textContent = "Searching relevant document sections locallyâ€¦";
  if (attachmentStatus) attachmentStatus.textContent = item.indexMetadata?.id === item.digest
    ? `Searching the local ${item.indexMetadata.semanticReady ? "semantic" : "keyword"} index; only retrieved text is sent to local Ollama.`
    : "Searching this attachment locally; only retrieved text is sent to the configured local Ollama model.";
  try {
    await window.lisa.setActiveDocument(activeAttachmentId);
    const result = await window.lisa.askAboutDocument(question, activeAttachmentId);
    attachmentAnswer.textContent = `${result.output || "No answer returned."}${result.data?.references?.length ? `\n\nSources: ${[...new Set(result.data.references)].join(", ")}` : ""}`;
    if (attachmentStatus) attachmentStatus.textContent = "Answered locally. No document content was sent to Gemini or another cloud provider.";
  } catch (error) {
    attachmentAnswer.textContent = `Local document question failed: ${error.message}`;
    if (attachmentStatus) attachmentStatus.textContent = error.message;
  } finally {
    attachmentQuestionButton.disabled = sharedAttachments.get(activeAttachmentId)?.status !== "processed";
  }
}

async function analyzeSelectedDocumentImage() {
  const imageId = attachmentVisualElement?.value;
  if (!imageId || !activeAttachmentId) return;
  attachmentVisualButton.disabled = true;
  if (attachmentStatus) attachmentStatus.textContent = "Waiting for approval before any document image is sent to Gemini.";
  try {
    const result = await window.lisa.analyzeDocumentImage(activeAttachmentId, imageId, attachmentQuestion?.value || "");
    if (attachmentStatus) attachmentStatus.textContent = result.message || (result.cancelled ? "Document image sharing cancelled." : "Document image queued for Gemini Live.");
  } catch (error) {
    if (attachmentStatus) attachmentStatus.textContent = error.message;
  } finally {
    attachmentVisualButton.disabled = false;
  }
}

function attachLocalFile(file) {
  if (!(file instanceof File)) return Promise.resolve();
  const operationId = `drop-${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
  if (file.size < 1 || file.size > 20 * 1024 * 1024) {
    if (attachmentStatus) attachmentStatus.textContent = `${file.name}: empty files and files over 20 MiB cannot be attached.`;
    return Promise.resolve();
  }
  const reader = new FileReader();
  attachmentProcessing.set(operationId, { name: file.name, status: "Reading locally", progress: 0, reader });
  renderSharedAttachments();
  reader.onprogress = (event) => {
    if (event.lengthComputable) setAttachmentProgress(operationId, { name: file.name, status: "Reading locally", progress: Math.min(99, Math.round(event.loaded / event.total * 100)), reader });
  };
  return new Promise((resolve) => {
    reader.onerror = () => {
      setAttachmentProgress(operationId, { name: file.name, status: "error", message: "The file could not be read." });
      resolve();
    };
    reader.onabort = () => {
      setAttachmentProgress(operationId, { name: file.name, status: "cancelled", message: "Attachment read cancelled." });
      resolve();
    };
    reader.onload = async () => {
      try {
        const bytes = new Uint8Array(reader.result);
        const result = await window.lisa.addAttachment({ name: file.name, bytes });
        renderSharedAttachments(result.attachments);
        activeAttachmentId = result.item.id;
        if (attachmentStatus) attachmentStatus.textContent = `${result.item.name} attached locally. Choose Process locally to extract its content.`;
        attachmentProcessing.delete(operationId);
        renderSharedAttachments();
      } catch (error) {
        setAttachmentProgress(operationId, { name: file.name, status: "error", message: error.message });
      }
      resolve();
    };
    reader.readAsArrayBuffer(file);
  });
}

async function chooseSharedFiles() {
  const processId = `picker-${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
  attachmentProcessing.set(processId, { name: "Selected files", status: "Waiting for file selection", progress: 0, processId });
  renderSharedAttachments();
  if (attachmentStatus) attachmentStatus.textContent = "Choose up to 12 files. They are read locally into temporary session memory.";
  try {
    const result = await window.lisa.chooseAttachments(processId);
    renderSharedAttachments(result.attachments);
    if (result.attachments?.length) activeAttachmentId = result.attachments.at(-1).id;
    if (attachmentStatus && !result.cancelled) attachmentStatus.textContent = "Files are attached locally. Choose Process locally to extract content; AI disclosure remains off.";
  } catch (error) {
    if (attachmentStatus) attachmentStatus.textContent = `Attachment failed: ${error.message}`;
  } finally {
    attachmentProcessing.delete(processId);
    renderSharedAttachments();
  }
}

async function pasteClipboardImage() {
  if (attachmentStatus) attachmentStatus.textContent = "Checking the clipboard for an image…";
  try {
    const result = await window.lisa.pasteClipboardImage();
    renderSharedAttachments(result.attachments);
    activeAttachmentId = result.item.id;
    renderSharedAttachments();
    if (attachmentStatus) attachmentStatus.textContent = "Clipboard image attached locally. It has not been sent to an AI provider.";
  } catch (error) {
    if (attachmentStatus) attachmentStatus.textContent = error.message;
  }
}

async function cancelAttachment(id) {
  const operation = attachmentProcessing.get(id);
  if (!operation) return;
  if (operation.reader?.readyState === FileReader.LOADING) operation.reader.abort();
  if (operation.processId) await window.lisa.cancelAttachmentProcessing(operation.processId).catch(() => {});
  attachmentProcessing.delete(id);
  renderSharedAttachments();
}

async function refreshScreenSources() {
  if (!window.lisa?.getScreenCaptureSources) {
    setScreenVisionStatus("Screen capture is unavailable in this build.");
    return;
  }
  screenRefreshButton.disabled = true;
  setScreenVisionStatus("Finding available windows and displays…", true);
  try {
    const sources = await window.lisa.getScreenCaptureSources();
    const previousId = screenSourcePicker.value;
    screenSourcePicker.replaceChildren(new Option("Choose a window or display…", ""));
    const previousShareId = screenSharingSource?.value || "";
    if (screenSharingSource) screenSharingSource.replaceChildren(new Option("Choose a window or display…", ""));
    for (const source of sources) {
      const option = new Option(source.label, source.id);
      option.dataset.captureType = source.type;
      screenSourcePicker.add(option);
      if (screenSharingSource) {
        const shareOption = new Option(source.label, source.id);
        shareOption.dataset.captureType = source.type;
        screenSharingSource.add(shareOption);
      }
    }
    if (sources.some((source) => source.id === previousId)) screenSourcePicker.value = previousId;
    if (screenSharingSource && sources.some((source) => source.id === previousShareId)) screenSharingSource.value = previousShareId;
    screenCaptureButton.disabled = !screenSourcePicker.value;
    setScreenVisionStatus(sources.length
      ? `${sources.length} window or display source(s) ready. Nothing is being shared.`
      : "No eligible windows or displays were found.");
  } catch (error) {
    setScreenVisionStatus(`Could not list screen sources: ${error.message}`);
  } finally {
    screenRefreshButton.disabled = screenObservationState === "running";
  }
}

async function clearCurrentScreenCapture() {
  window.clearTimeout(screenPreviewExpiryTimer);
  screenPreviewExpiryTimer = undefined;
  const captureId = currentScreenCaptureId;
  currentScreenCaptureId = undefined;
  if (screenPreview) {
    screenPreview.removeAttribute("src");
    screenPreview.hidden = true;
  }
  if (screenShareButton) screenShareButton.disabled = true;
  if (screenClearButton) screenClearButton.disabled = true;
  if (captureId) {
    try { await window.lisa.clearScreenCapture(captureId); } catch { /* the capture may already have expired */ }
  }
}

async function captureScreenPreview(activeWindow = false) {
  if (screenCaptureInFlight) return;
  const sourceId = screenSourcePicker?.value;
  if (!activeWindow && !sourceId) {
    setScreenVisionStatus("Choose a window or display first.");
    return;
  }
  screenCaptureInFlight = true;
  screenCaptureButton.disabled = true;
  screenCaptureActiveButton.disabled = true;
  setScreenVisionStatus("Capturing a local preview…", true);
  try {
    await clearCurrentScreenCapture();
    const capture = activeWindow
      ? await window.lisa.captureActiveWindow()
      : await window.lisa.captureScreenSource(sourceId);
    currentScreenCaptureId = capture.captureId;
    screenPreview.src = capture.imageData;
    screenPreview.alt = `Local preview of ${capture.source.label}`;
    screenPreview.hidden = false;
    screenShareButton.disabled = false;
    screenClearButton.disabled = false;
    window.clearTimeout(screenPreviewExpiryTimer);
    screenPreviewExpiryTimer = window.setTimeout(() => {
      void clearCurrentScreenCapture().then(() => setScreenVisionStatus("Preview expired and was cleared from memory."));
    }, capture.expiresInMs || 60_000);
    setScreenVisionStatus(`Preview ready for ${capture.source.label}. No image has been sent.`);
  } catch (error) {
    setScreenVisionStatus(`Capture failed: ${error.message}`);
  } finally {
    screenCaptureInFlight = false;
    screenCaptureButton.disabled = !screenSourcePicker.value;
    screenCaptureActiveButton.disabled = false;
  }
}

async function readScreenTextLocally() {
  screenReadTextInFlight = true;
  screenReadTextButton.disabled = true;
  screenLocalText.hidden = false;
  screenLocalText.textContent = "Reading visible screen text locally…";
  setScreenVisionStatus("Windows OCR is reading locally…", true);
  try {
    const result = await window.lisa.readScreenTextLocally();
    screenLocalText.textContent = result?.text || "No readable text was found.";
    setScreenVisionStatus("Local OCR finished. Its result was not sent to Gemini.");
  } catch (error) {
    screenLocalText.textContent = `Local OCR failed: ${error.message}`;
    setScreenVisionStatus(`Local OCR failed: ${error.message}`);
  } finally {
    screenReadTextInFlight = false;
    screenReadTextButton.disabled = screenObservationState === "running";
  }
}

async function shareCurrentScreenCapture() {
  if (screenShareInFlight) return;
  if (!currentScreenCaptureId) {
    setScreenVisionStatus("Capture a preview before sharing.");
    return;
  }
  screenShareInFlight = true;
  screenShareButton.disabled = true;
  screenClearButton.disabled = true;
  screenCaptureButton.disabled = true;
  screenCaptureActiveButton.disabled = true;
  setScreenVisionStatus("Waiting for your confirmation before sending…", true);
  try {
    const result = await window.lisa.shareScreenCapture(currentScreenCaptureId, screenQuestion.value);
    if (result?.cancelled) {
      setScreenVisionStatus(result.message || "Screen sharing cancelled. The image was not sent.");
      return;
    }
    await clearCurrentScreenCapture();
    setScreenVisionStatus(result?.message || "Image sent to Gemini. No live screen observation is active.");
  } catch (error) {
    setScreenVisionStatus(`Could not share the image: ${error.message}`);
  } finally {
    screenShareInFlight = false;
    screenCaptureButton.disabled = !screenSourcePicker.value;
    screenCaptureActiveButton.disabled = false;
    screenShareButton.disabled = !currentScreenCaptureId;
    screenClearButton.disabled = !currentScreenCaptureId;
  }
}

function debugVoice(tag, message) {
  if (voiceSettings?.voiceDebug) console.info(`[${tag}] ${message}`);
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
  void window.lisa.logVoiceDiagnostic({ stage: logStage, message }).catch((logError) => {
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
  if (listening && state === "Listening" && liveTranscriptEl) {
    liveTranscriptEl.textContent = detail ||
      (isWakeSessionActive()
        ? "Awake — speak commands without repeating a wake phrase. Say Bye to return to standby."
        : "Listening for two claps to wake.");
  }
  if (micBadge) {
    micBadge.textContent = muted ? "Mic: Muted" : listening ? "Mic: Listening" : "Mic: Paused";
    micBadge.classList.toggle("is-on", listening && !muted);
    micBadge.classList.remove("is-quiet");
  }
  microphoneIndicator.textContent = muted
    ? "Microphone is muted"
    : listening
      ? isWakeSessionActive()
        ? "Microphone is on; voice commands active"
        : "Microphone monitoring for double-clap wake"
      : "Microphone is off";
  microphonePrivacy.textContent = muted
    ? "Microphone is muted."
    : listening
      ? isWakeSessionActive()
        ? geminiLive
          ? "Gemini Live voice session is active; audio streams to Google."
          : geminiConnecting && voiceSettings?.voiceEngine === "online"
            ? "Online mode is connecting to Gemini Live; microphone audio is buffered locally for up to 8 seconds."
            : geminiConnecting
              ? "Shruti remains active while Gemini Live connects; Auto mode switches after the current offline utterance."
          : "Continuous offline speech recognition is active; supported commands run locally."
        : "Standby: microphone monitors for a double-clap wake; speech commands are not transcribed."
      : "Listening is paused; the microphone is off.";
  updateMicrophoneButtons();
  window.lisa.setVoiceState(state, detail);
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

function refreshMediaSession() {
  if (mediaPollPending || !window.lisa?.getMediaState) {
    return mediaStatusPromise;
  }
  mediaPollPending = true;
  mediaStatusPromise = (async () => {
    try {
      const res = await window.lisa.getMediaState();
      const audio = res?.data?.audio;
      const sessions = Array.isArray(audio?.sessions) ? audio.sessions : [];
      if (audio?.known === false) {
        activeMediaState = { playing: false, session: null };
        segmenter?.setMediaPlaying?.(false);
        updatePipelineDiagnostic("media", `status unknown: ${audio.error || "media detection unavailable"}; voice commands remain enabled`);
        return;
      }
      const playingSession = sessions.find((s) => String(s?.status || "").toLowerCase() === "playing") || null;
      activeMediaState = { playing: Boolean(playingSession), session: playingSession };
      segmenter?.setMediaPlaying?.(activeMediaState.playing);
      updatePipelineDiagnostic(
        "media",
        playingSession
          ? `playing: ${playingSession.title || playingSession.appId || "untitled media"}`
          : "no active media session",
      );
    } catch (error) {
      activeMediaState = { playing: false, session: null };
      segmenter?.setMediaPlaying?.(false);
      updatePipelineDiagnostic("media", `status unavailable: ${error.message}`);
    } finally {
      mediaPollPending = false;
    }
  })();
  return mediaStatusPromise;
}

async function refreshAIStatus() {
  if (!window.lisa?.getAIStatus) return;
  try {
    const status = await window.lisa.getAIStatus();
    const provider = status.provider || "AI provider";
    updatePipelineDiagnostic("ai", `${provider}: ${status.message || (status.available ? "available" : "unavailable")}`);
  } catch (error) {
    updatePipelineDiagnostic("ai", `status unavailable: ${error.message}`);
  }
}

async function duckMediaForVoice() {
  if (audioDuckedByVoice || voiceSettings?.duckAudioOnVoice === false || !activeMediaState.playing || !window.lisa?.duckAudio) {
    return;
  }
  audioDuckedByVoice = true;
  window.clearTimeout(mediaDuckRestoreTimer);
  try {
    await window.lisa.duckAudio();
    updatePipelineDiagnostic("media", "playback volume lowered while listening");
  } catch (error) {
    audioDuckedByVoice = false;
    updatePipelineDiagnostic("media", `could not lower playback volume: ${error.message}`);
  }
}

async function restoreMediaAfterVoice() {
  window.clearTimeout(mediaDuckRestoreTimer);
  if (!audioDuckedByVoice || !window.lisa?.restoreAudio) {
    return;
  }
  try {
    await window.lisa.restoreAudio();
    audioDuckedByVoice = false;
    updatePipelineDiagnostic("media", activeMediaState.playing ? "playback volume restored" : "media idle");
  } catch (error) {
    updatePipelineDiagnostic("media", `could not restore playback volume: ${error.message}`);
  }
}

function doubleClapWakeRequired() {
  return voiceSettings?.requireClapWake === true || standbyRequiresClap;
}

function isWakeSessionActive() {
  return !doubleClapWakeRequired() || clapWakeActive;
}

function restoreMediaUnlessAwaitingCommand() {
  void restoreMediaAfterVoice();
}

async function speak(text, options = {}) {
  const spokenText = String(text || "").trim();
  if (!spokenText || !window.lisa?.speak) {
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
  debugVoice("TTS", "Starting assistant speech output");
  try {
    await window.lisa.speak(spokenText, options);
  } catch (error) {
    updatePipelineDiagnostic("speech", `speech warning: ${error.message}`);
  } finally {
    speaking = false;
    speechEndedAt = Date.now();
    postSpeechCooldownUntil = speechEndedAt + 220;
    debugVoice("VOICE", "Listening resumed after assistant speech");
    if (listening && voiceState !== "Error") {
      setVoiceState(activeExecutions > 0 ? "Executing" : "Listening");
    }
  }
}

async function interruptCurrentSpeech() {
  if (!voiceCore.isAssistantAudioPlaying({
    ttsSpeaking: speaking,
    providerLive: geminiLive,
    voiceState,
  })) {
    return;
  }
  try {
    if (geminiLive) {
      // Keep the Live session open so detected user audio can interrupt its response.
      flushGeminiPlayback();
      debugVoice("GEMINI", "Assistant response playback interrupted by user speech");
    } else if (window.lisa?.interruptSpeech) {
      await window.lisa.interruptSpeech();
      debugVoice("TTS", "Windows SAPI speech interrupted by user speech");
    }
  } catch {
    // Ignore interrupt error when speech has already completed.
  } finally {
    speaking = false;
    speechEndedAt = Date.now();
    postSpeechCooldownUntil = speechEndedAt + 120;
  }
}

function updateMicrophoneButtons() {
  microphoneLabel.textContent = !voiceSettings
    ? "Starting voice controls…"
    : muted || !voiceSettings.listeningEnabled
      ? "Enable voice listening"
      : voiceState === "Error" && !listening ? "Retry microphone" : "Pause listening";
  muteButton.textContent = muted ? "Unmute microphone" : "Mute microphone";
  dictationButton.textContent = dictationFinalizing
    ? "Finalizing dictation…"
    : manualDictation ? "Stop and transcribe" : "Start dictation";
  dictationButton.disabled = dictationFinalizing;
  dictationButton.setAttribute("aria-pressed", String(manualDictation));
  if (appDictationButton) {
    appDictationButton.textContent = appVoiceDictationActive ? "Stop app dictation" : "Type to app";
    appDictationButton.setAttribute("aria-pressed", String(appVoiceDictationActive));
  }
  microphoneButton.disabled = !voiceSettings;
}

function updateAppDictationStatus(message = "") {
  if (!appDictationStatus) return;
  appDictationStatus.hidden = !message;
  appDictationStatus.textContent = message;
}

async function startAppVoiceDictation() {
  if (appVoiceDictationActive) return;
  if (manualDictation || dictationFinalizing) {
    throw new Error("Finish the review dictation before starting app dictation.");
  }
  if (muted || !voiceSettings?.listeningEnabled) {
    throw new Error("Turn on microphone listening before starting app dictation.");
  }
  appVoiceDictationActive = true;
  appVoiceDictationWindow = undefined;
  appVoiceDictationGeneration += 1;
  window.clearTimeout(geminiRetryTimer);
  geminiRetryTimer = undefined;
  segmenter?.reset();
  clearDoubleClapWake();
  updateMicrophoneButtons();
  updateAppDictationStatus("App dictation is on. Switch to the document or message field you want to type into.");

  try {
    if (!listening) await startCapture();
    if (!listening) throw new Error("Microphone capture is not available.");
    await interruptCurrentSpeech();
    if (geminiLive || geminiConnecting || geminiActivationPending) {
      await window.lisa.geminiStop().catch(() => {});
      resetGeminiStreamState();
      updatePipelineDiagnostic("gemini", "paused for local Shruti app dictation");
    }
    if (listening) setVoiceState("Listening", "Local dictation is waiting for the target application.");
    const deadline = Date.now() + 10_000;
    let active;
    while (Date.now() < deadline && appVoiceDictationActive) {
      const response = await window.lisa.desktopVoiceAction("active_window");
      active = response?.data;
      const selfWindow = /^(?:electron|lisa)$/iu.test(String(active?.process || "")) || /\blisa\b/iu.test(String(active?.title || ""));
      if (active && active.hwnd && !selfWindow) break;
      updateAppDictationStatus("App dictation is armed. Bring the document, browser, WhatsApp, or mail window to the foreground.");
      await new Promise((resolve) => setTimeout(resolve, 400));
    }
    if (!appVoiceDictationActive) return;
    if (!active?.hwnd || /^(?:electron|lisa)$/iu.test(String(active.process || "")) || /\blisa\b/iu.test(String(active.title || ""))) {
      throw new Error("No external application became active. Focus the target text field and try again.");
    }
    appVoiceDictationWindow = active;
    const target = [active.process, active.title].filter(Boolean).join(" — ").slice(0, 120);
    updateAppDictationStatus(`App dictation is on — ${target}. Say “stop dictation” or “Bye” to finish.`);
    updatePipelineDiagnostic("vad", "local app dictation active; transcripts go directly to the foreground app through Go UI Automation");
    setVoiceState("Listening", "Local Shruti dictation is typing into the selected application.");
  } catch (error) {
    await stopAppVoiceDictation(false);
    throw error;
  }
}

async function stopAppVoiceDictation(resumeProvider = true) {
  if (!appVoiceDictationActive) return;
  appVoiceDictationActive = false;
  appVoiceDictationWindow = undefined;
  appVoiceDictationGeneration += 1;
  segmenter?.reset();
  updateMicrophoneButtons();
  updateAppDictationStatus("");
  updatePipelineDiagnostic("vad", "app dictation stopped");
  if (resumeProvider && listening && !muted && geminiEngineWanted()) {
    void connectGeminiInBackground(captureGeneration, audioContext);
  }
}

async function typeAppDictationTranscript(transcript, generation = appVoiceDictationGeneration) {
  const text = voiceCore.sanitizeTranscript(transcript);
  if (!text || !appVoiceDictationActive || generation !== appVoiceDictationGeneration) return;
  if (!appVoiceDictationWindow) {
    updateAppDictationStatus("Waiting for a supported application window; this phrase was not typed.");
    return;
  }
  appVoiceDictationWriteQueue = appVoiceDictationWriteQueue.then(async () => {
    if (!appVoiceDictationActive || generation !== appVoiceDictationGeneration) return;
    try {
      const result = await window.lisa.desktopVoiceAction("type", {
        text,
        expectedWindow: appVoiceDictationWindow,
      });
      if (!appVoiceDictationActive || generation !== appVoiceDictationGeneration) return;
      addMessage("user", text);
      addMessage("assistant", result?.output || "Dictated text was sent to the active application.");
      updateAppDictationStatus(`App dictation is on — ${appVoiceDictationWindow.process || appVoiceDictationWindow.title}.`);
      updatePipelineDiagnostic("transcription", `Shruti dictated ${text.length} characters to the foreground app`);
    } catch (error) {
      updateAppDictationStatus(`App dictation stopped: ${error.message}`);
      await stopAppVoiceDictation(false);
      addMessage("assistant", `App dictation stopped: ${error.message}`);
    }
  }).catch((error) => {
    updateAppDictationStatus(`App dictation failed: ${error.message}`);
  });
  await appVoiceDictationWriteQueue;
}

async function runDesktopTextIntent(intent, originalTranscript = "") {
  if (intent?.kind === "start_dictation") {
    if (intent.app) {
      await window.lisa.executeCommand(`open ${intent.app}`, false, { skipDedup: true });
      await new Promise((resolve) => setTimeout(resolve, 450));
    }
    await startAppVoiceDictation();
    if (originalTranscript) addMessage("user", originalTranscript);
    addMessage("assistant", "Local voice dictation is active. Speak naturally; say stop dictation or Bye when finished.");
    return { output: "Local app dictation started." };
  }
  if (intent?.kind === "stop_dictation") {
    await stopAppVoiceDictation();
    if (originalTranscript) addMessage("user", originalTranscript);
    addMessage("assistant", "App dictation stopped.");
    return { output: "App dictation stopped." };
  }
  if (intent?.kind !== "desktop_action") return null;
  if (originalTranscript) addMessage("user", originalTranscript);
  try {
    const expectedWindow = appVoiceDictationActive ? appVoiceDictationWindow : undefined;
    const result = await window.lisa.executeDesktopTextIntent(intent, expectedWindow);
    if (result?.error) throw new Error(result.error);
    addMessage("assistant", result?.output || "The desktop text action was completed.");
    return result;
  } catch (error) {
    addMessage("assistant", `Text action failed: ${error.message}`);
    return { error: error.message };
  }
}
function copyDictationRange(chunks, sampleCount, start, end) {
  const range = new Float32Array(Math.max(0, end - start));
  for (const chunk of chunks) {
    const chunkStart = chunk.start;
    const chunkEnd = chunkStart + chunk.samples.length;
    const overlapStart = Math.max(start, chunkStart);
    const overlapEnd = Math.min(end, chunkEnd);
    if (overlapEnd > overlapStart) {
      range.set(
        chunk.samples.subarray(overlapStart - chunkStart, overlapEnd - chunkStart),
        overlapStart - start,
      );
    }
  }
  return range;
}

function appendDictationFrame(samples, sampleOffset) {
  const relativeStart = Math.max(0, sampleOffset - dictationStartSampleOffset);
  if (relativeStart >= Math.ceil(dictationSampleRate * MAX_DICTATION_MS / 1000)) {
    void finishManualDictation(true);
    return;
  }
  const remaining = Math.ceil(dictationSampleRate * MAX_DICTATION_MS / 1000) - relativeStart;
  const accepted = samples.subarray(0, Math.min(samples.length, remaining)).slice();
  dictationChunks.push({ start: relativeStart, samples: accepted });
  dictationSamples = Math.max(dictationSamples, relativeStart + accepted.length);
  if (accepted.length < samples.length) {
    void finishManualDictation(true);
    return;
  }
  if (Date.now() - lastDictationPartialAt >= DICTATION_PREVIEW_INTERVAL_MS &&
    dictationSamples >= Math.ceil(dictationSampleRate * 2)) {
    inspectDictationPartial();
  }
}

function inspectDictationPartial() {
  if (!manualDictation || dictationPartialInFlight || !dictationSampleRate) {
    return;
  }
  const generation = dictationGeneration;
  const windowSamples = Math.ceil(dictationSampleRate * DICTATION_PREVIEW_WINDOW_MS / 1000);
  const start = Math.max(0, dictationSamples - windowSamples);
  const snapshot = copyDictationRange(dictationChunks, dictationSamples, start, dictationSamples);
  if (snapshot.length === 0) {
    return;
  }
  dictationPartialInFlight = true;
  lastDictationPartialAt = Date.now();
  dictationPartialPromise = (async () => {
    try {
      const mono16k = voiceCore.resampleTo16k(snapshot, dictationSampleRate);
      const prepared = voiceCore.prepareSpeechAudio(mono16k, voiceCore.TARGET_SAMPLE_RATE);
      const result = await window.lisa.transcribeAudio(
        voiceCore.encodeWav(prepared, voiceCore.TARGET_SAMPLE_RATE),
        transcriptionLanguage(),
      );
      const partial = voiceCore.sanitizeTranscript(typeof result === "string" ? result : result?.text);
      debugVoice("SHRUTI PARTIAL", "Dictation preview updated; preview is never executed.");
      if (partial && manualDictation && generation === dictationGeneration && liveTranscriptEl) {
        liveTranscriptEl.textContent = `Dictation preview (not executed): ${partial}`;
      }
    } catch (error) {
      if (manualDictation && generation === dictationGeneration) {
        updatePipelineDiagnostic("transcription", `dictation preview failed: ${error.message}`);
      }
    } finally {
      dictationPartialInFlight = false;
    }
  })();
}

async function finishManualDictation(limitReached = false) {
  if (!manualDictation) {
    return;
  }
  manualDictation = false;
  dictationFinalizing = true;
  dictationGeneration += 1;
  segmenter?.reset();
  clearDoubleClapWake();
  updateMicrophoneButtons();
  if (liveTranscriptEl) {
    liveTranscriptEl.textContent = "Finalizing dictation; this text will not be executed automatically…";
  }
  try {
    await dictationPartialPromise;
    const chunks = dictationChunks;
    const sampleCount = dictationSamples;
    const sampleRate = dictationSampleRate;
    if (sampleCount === 0 || !sampleRate) {
      if (liveTranscriptEl) {
        liveTranscriptEl.textContent = "No dictation audio was captured.";
      }
      return;
    }
    const chunkSamples = Math.ceil(sampleRate * DICTATION_CHUNK_MS / 1000);
    const overlapSamples = Math.ceil(sampleRate * DICTATION_OVERLAP_MS / 1000);
    let transcript = "";
    let recognitionMs = 0;
    let preprocessingMs = 0;
    let decoderMs = 0;
    for (let start = 0; start < sampleCount; start += chunkSamples - overlapSamples) {
      const end = Math.min(sampleCount, start + chunkSamples);
      const audioChunk = copyDictationRange(chunks, sampleCount, start, end);
      const preprocessingStartedAt = Date.now();
      const mono16k = voiceCore.resampleTo16k(audioChunk, sampleRate);
      const prepared = voiceCore.prepareSpeechAudio(mono16k, voiceCore.TARGET_SAMPLE_RATE);
      const wav = voiceCore.encodeWav(prepared, voiceCore.TARGET_SAMPLE_RATE);
      preprocessingMs += Date.now() - preprocessingStartedAt;
      const requestStartedAt = Date.now();
      const result = await window.lisa.transcribeAudio(
        wav,
        transcriptionLanguage(),
      );
      recognitionMs += result?.totalMs ?? Date.now() - requestStartedAt;
      if (Number.isFinite(result?.decodeMs)) {
        decoderMs += result.decodeMs;
      }
      const text = voiceCore.sanitizeTranscript(typeof result === "string" ? result : result?.text);
      transcript = voiceCore.mergeTranscriptChunks(transcript, text);
      if (liveTranscriptEl) {
        liveTranscriptEl.textContent = `Finalizing dictation: ${Math.min(100, Math.round(end * 100 / sampleCount))}%`;
      }
    }
    dictationChunks = [];
    dictationSamples = 0;
    if (transcript) {
      commandInput.value = transcript;
      showRawTranscript(transcript);
      if (recognizedTranscriptEl) {
        recognizedTranscriptEl.textContent = transcript;
      }
      document.querySelector('[data-open-drawer="console"]').click();
      window.setTimeout(() => {
        commandInput.focus();
        commandInput.setSelectionRange(commandInput.value.length, commandInput.value.length);
      }, 0);
      if (liveTranscriptEl) {
        liveTranscriptEl.textContent = "Dictation ready to review and edit. Press Send when ready.";
      }
      latencyMetrics.recordingMs = sampleCount * 1000 / sampleRate;
      latencyMetrics.preprocessingMs = preprocessingMs;
      latencyMetrics.decoderMs = decoderMs || null;
      latencyMetrics.transcriptionMs = recognitionMs;
      renderLatencyMetrics();
    } else if (liveTranscriptEl) {
      liveTranscriptEl.textContent = "No speech was recognized in the dictation.";
      if (recognizedTranscriptEl) {
        recognizedTranscriptEl.textContent = "No words detected in the dictation.";
      }
    }
    updatePipelineDiagnostic(
      "transcription",
      `${transcript ? "dictation ready for review" : "no dictation text"}${limitReached ? "; 15 minute recording limit reached" : ""}`,
    );
  } catch (error) {
    reportVoiceError("transcription", error);
  } finally {
    dictationChunks = [];
    dictationSamples = 0;
    dictationSampleRate = 0;
    dictationFinalizing = false;
    updateMicrophoneButtons();
    if (limitReached) {
      setVoiceState("Listening", "The 15-minute dictation limit was reached; review the transcript.");
    }
  }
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
  const { rms, decibels, clippedRatio } = voiceCore.analyzeAudio(samples);
  clippedSamples += Math.round(clippedRatio * samples.length);
  analyzedAudioSamples += samples.length;
  const totalClippedRatio = analyzedAudioSamples > 0 ? clippedSamples / analyzedAudioSamples : 0;
  updatePipelineDiagnostic("clipping", `${(totalClippedRatio * 100).toFixed(2)}% of samples`);
  inputLevelMeter.value = Math.min(1, rms * 8);
  inputLevelLabel.textContent = `${Number.isFinite(decibels) ? `${Math.round(decibels)} dBFS` : "-inf dBFS"}${clippedRatio >= 0.01 ? " (clipping)" : ""}`;
  const now = Date.now();
  if (!listening || activeExecutions > 0 || now - lastHearingFeedbackAt < 650) {
    return;
  }
  lastHearingFeedbackAt = now;
  const voiceDetected = Boolean(segmenter?.active);
  const quietInput = !voiceDetected && (!Number.isFinite(decibels) || decibels < -55);
  if (micBadge) {
    micBadge.textContent = quietInput ? "Mic: Quiet input" : voiceDetected ? "Mic: Hearing voice" : "Mic: Receiving audio";
    micBadge.classList.toggle("is-quiet", quietInput);
    micBadge.classList.toggle("is-on", listening && !muted && !quietInput);
  }
  if (liveTranscriptEl) {
    if (manualDictation) {
      liveTranscriptEl.textContent = quietInput
        ? `Microphone is on, but input is very quiet (${Math.round(decibels)} dBFS). Speak closer or check the selected input.`
        : "Audio is reaching LISA. Dictation is recording; stop to transcribe and review.";
    } else if (voiceDetected) {
      liveTranscriptEl.textContent = "I hear your voice. Keep speaking; I’ll transcribe after you pause.";
    } else {
      liveTranscriptEl.textContent = quietInput
        ? `Microphone is on, but input is very quiet (${Math.round(decibels)} dBFS). Check the selected input and Windows mic level.`
        : "Microphone audio is arriving; waiting for a speech segment.";
    }
  }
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
  const updated = await window.lisa.setVoiceSetting(key, value);
  voiceSettings = { ...voiceSettings, ...updated };
  return updated;
}

function renderLatencyMetrics() {
  const format = (value) => value === null ? "not measured" : `${value} ms`;
  latencyOutput.textContent = [
    `Recording duration: ${format(latencyMetrics.recordingMs)}`,
    `Audio preprocessing: ${format(latencyMetrics.preprocessingMs)}`,
    `Cactus process (model load + inference): ${format(latencyMetrics.cactusMs)}`,
    `Shruti time to first token: ${format(latencyMetrics.ttftMs)}`,
    `Shruti decode speed: ${latencyMetrics.decodeTps === null ? "not reported" : `${latencyMetrics.decodeTps} tokens/s`}`,
    `Speech transcription wall time: ${format(latencyMetrics.transcriptionMs)}`,
    `Command routing: ${format(latencyMetrics.routeMs)}`,
    `Command execution: ${format(latencyMetrics.execMs)}`,
    `First AI text token: ${format(latencyMetrics.firstAiTokenMs)}`,
  ].join("\n");
}

function renderVoiceSettings() {
  transcriptionVocabularyInput.value = voiceSettings?.transcriptionVocabulary || "";
  voicePreRollInput.value = String(voiceSettings?.preRollMs ?? 320);
  voicePostRollInput.value = String(voiceSettings?.postRollMs ?? 450);
  if (communicationModePicker) {
    communicationModePicker.value = voiceSettings?.communicationMode === "one-way" ? "one-way" : "two-way";
  }
  if (voiceEnginePicker) {
    voiceEnginePicker.value = ["auto", "offline", "online"].includes(voiceSettings?.voiceEngine)
      ? voiceSettings.voiceEngine
      : "auto";
  }
  const geminiInfo = voiceSettings?.gemini;
  updatePipelineDiagnostic(
    "gemini",
    geminiInfo?.configured
      ? `configured: ${geminiInfo.model || "gemini-live"}; engine=${geminiInfo.engine || "auto"}`
      : "GEMINI_API_KEY not configured; Shruti offline provider selected",
  );
  if (duckAudioToggle) {
    duckAudioToggle.checked = voiceSettings?.duckAudioOnVoice !== false;
  }
  const wakeToggle = document.querySelector("#require-clap-wake");
  if (wakeToggle) {
    wakeToggle.checked = voiceSettings?.requireClapWake === true;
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

function updateShrutiDiagnostics(runtime = voiceSettings?.runtime || {}) {
  updatePipelineDiagnostic(
    "shruti",
    `${runtime.available ? "ready" : runtime.message || "unavailable"}; engine=${runtime.enginePath || "unknown"}; model=${runtime.modelPath || "unknown"}`,
  );
}

function wakeWithDoubleClap() {
  const wasAwake = isWakeSessionActive();
  standbyRequiresClap = false;
  clapWakeActive = true;
  document.body.classList.add("is-awake");
  if (!wasAwake) {
    setVisualizerPhase("waking", 1200, "listening");
    lastAcceptedTranscript = "";
    lastAcceptedTranscriptAt = 0;
    setVoiceState(
      "Listening",
      "Awake — speak commands without repeating a wake phrase. Say Bye to return to standby.",
    );
    updatePipelineDiagnostic("wakeWord", "awake; continuous commands enabled until Bye");
  }
  void refreshMediaSession();
}

function clearDoubleClapWake() {
  clapWakeActive = false;
  standbyRequiresClap = false;
  doubleClapDetector?.reset();
  document.body.classList.remove("is-awake");
  void restoreMediaAfterVoice();
}

function enterDoubleClapStandby() {
  setVisualizerPhase("goodbye", 2200, "standby");
  clapWakeActive = false;
  standbyRequiresClap = true;
  doubleClapDetector?.reset();
  lastAcceptedTranscript = "";
  lastAcceptedTranscriptAt = 0;
  document.body.classList.remove("is-awake");
  updatePipelineDiagnostic("wakeWord", "standby; waiting for a double clap");
  setVoiceState("Listening", "Standby — double-clap to wake LISA.");
  void restoreMediaAfterVoice();
}

function setVisualizerPhase(phase, durationMs, nextPhase) {
  window.clearTimeout(visualizerPhaseTimer);
  document.body.dataset.visualizerPhase = phase;
  if (!durationMs) {
    return;
  }
  visualizerPhaseTimer = window.setTimeout(() => {
    if (document.body.dataset.visualizerPhase === phase) {
      document.body.dataset.visualizerPhase = nextPhase;
    }
  }, durationMs);
}

async function persistVoiceSetting(key, value) {
  try {
    return await saveVoiceSetting(key, value);
  } catch (error) {
    setVoiceState("Error", `Could not save ${key}: ${error.message}`);
    throw error;
  }
}

async function ensureDiagnosticCapture() {
  if (!listening) {
    if (muted || !voiceSettings?.listeningEnabled) {
      throw new Error("Turn on listening and unmute the microphone before recording diagnostics.");
    }
    await startCapture();
  }
  if (!listening || !audioContext || !audioNode || !mediaStream) {
    throw new Error("Microphone capture is not ready. Check microphone permission and the selected input device.");
  }
  return mediaStream.getAudioTracks()[0];
}

function currentMicrophoneDiagnostic() {
  const track = mediaStream?.getAudioTracks()[0];
  if (!track) throw new Error("No active microphone track was found.");
  const settings = track.getSettings?.() || {};
  if (track.readyState !== "live" || track.muted) {
    throw new Error(track.muted ? "The microphone track is muted by Windows." : "The microphone track is no longer live.");
  }
  return {
    name: track.label || "System default input",
    state: track.readyState,
    sampleRate: settings.sampleRate || audioContext?.sampleRate || null,
    channels: settings.channelCount || null,
    echoCancellation: settings.echoCancellation ?? "unknown",
    noiseSuppression: settings.noiseSuppression ?? "unknown",
    autoGainControl: settings.autoGainControl ?? "unknown",
  };
}

function acceptDiagnosticFrame(samples) {
  const recording = diagnosticRecording;
  if (!recording) return;
  const count = Math.min(samples.length, recording.targetSamples - recording.sampleCount);
  if (count > 0) {
    recording.chunks.push(samples.subarray(0, count));
    recording.sampleCount += count;
  }
  const now = Date.now();
  if (now - recording.lastUpdateAt >= 200) {
    recording.lastUpdateAt = now;
    const seconds = recording.sampleCount / recording.sampleRate;
    recordFiveSecondsButton.textContent = `Recording ${seconds.toFixed(1)} / 5.0 s`;
  }
  if (recording.sampleCount < recording.targetSamples) return;

  window.clearTimeout(recording.timeout);
  diagnosticRecording = undefined;
  const samplesOut = new Float32Array(recording.targetSamples);
  let offset = 0;
  for (const chunk of recording.chunks) {
    const length = Math.min(chunk.length, samplesOut.length - offset);
    samplesOut.set(chunk.subarray(0, length), offset);
    offset += length;
    if (offset === samplesOut.length) break;
  }
  diagnosticAudio = { samples: samplesOut, sampleRate: recording.sampleRate, capturedAt: new Date().toISOString() };
  playRecordingButton.disabled = false;
  transcribeRecordingButton.disabled = false;
  recordFiveSecondsButton.disabled = false;
  const stats = voiceCore.analyzeAudio(samplesOut);
  manualDiagnosticOutput.textContent = [
    "Captured exactly 5.00 seconds from the shared microphone stream.",
    `AudioContext sample rate: ${recording.sampleRate} Hz; samples: ${samplesOut.length.toLocaleString()}`,
    `Input RMS: ${stats.rms.toFixed(4)} (${stats.decibels.toFixed(1)} dBFS); peak: ${stats.peak.toFixed(4)}`,
    "VAD and wake-word gates were bypassed. This diagnostic recording is not dispatched as a command.",
  ].join("\n");
  recordFiveSecondsButton.textContent = "Record five seconds";
  recording.resolve(diagnosticAudio);
}

function recordDiagnosticAudio() {
  if (diagnosticRecording) throw new Error("A diagnostic recording is already running.");
  if (manualDictation || dictationFinalizing) throw new Error("Stop manual dictation before starting the microphone diagnostic.");
  if (speaking || voiceState === "Speaking") throw new Error("Wait for LISA to finish speaking before recording the microphone diagnostic.");
  return ensureDiagnosticCapture().then(() => new Promise((resolve, reject) => {
    const sampleRate = audioContext.sampleRate;
    const recording = {
      sampleRate,
      targetSamples: Math.round(sampleRate * 5),
      sampleCount: 0,
      chunks: [],
      lastUpdateAt: 0,
      resolve,
      reject,
      timeout: undefined,
    };
    diagnosticRecording = recording;
    recordFiveSecondsButton.disabled = true;
    playRecordingButton.disabled = true;
    transcribeRecordingButton.disabled = true;
    recordFiveSecondsButton.textContent = "Recording 0.0 / 5.0 s";
    manualDiagnosticOutput.textContent = "Recording five seconds from the shared microphone. Speak a short test phrase; commands are not executed.";
    recording.timeout = window.setTimeout(() => {
      if (diagnosticRecording !== recording) return;
      diagnosticRecording = undefined;
      recordFiveSecondsButton.disabled = false;
      recordFiveSecondsButton.textContent = "Record five seconds";
      reject(new Error("The microphone stopped delivering audio before the five-second recording completed."));
    }, 8000);
  }));
}

async function transcribeDiagnosticAudio(recording = diagnosticAudio) {
  if (!recording?.samples?.length) throw new Error("Record five seconds before running the Shruti diagnostic.");
  const startedAt = Date.now();
  const mono16k = voiceCore.resampleTo16k(recording.samples, recording.sampleRate);
  const prepared = voiceCore.prepareSpeechAudio(mono16k, voiceCore.TARGET_SAMPLE_RATE, { amplifyQuiet: true });
  const wav = voiceCore.encodeWav(prepared, voiceCore.TARGET_SAMPLE_RATE);
  const result = await window.lisa.transcribeAudio(wav, transcriptionLanguage());
  const text = typeof result === "string" ? result : result?.text || "";
  const elapsed = result?.totalMs ?? Date.now() - startedAt;
  showRawTranscript(text);
  if (recognizedTranscriptEl) recognizedTranscriptEl.textContent = text || "No words detected in the diagnostic recording.";
  manualDiagnosticOutput.textContent = [
    `Shruti diagnostic completed in ${elapsed} ms${Number.isFinite(result?.ttftMs) ? ` (first token ${result.ttftMs} ms)` : ""}.`,
    `16 kHz mono PCM16 WAV: ${wav.byteLength.toLocaleString()} bytes.`,
    `Transcript preview only: ${text || "(no words recognized)"}`,
    "This transcript was not routed to command execution.",
  ].join("\n");
  return text;
}

async function runMicrophoneDiagnostic() {
  await ensureDiagnosticCapture();
  const report = currentMicrophoneDiagnostic();
  updatePipelineDiagnostic(
    "microphone",
    `diagnostic passed: ${report.name}; ${report.sampleRate || "unknown"} Hz, ${report.channels || "unknown"} channel(s); EC=${report.echoCancellation}, NS=${report.noiseSuppression}, AGC=${report.autoGainControl}`,
  );
  manualDiagnosticOutput.textContent = [
    "Microphone track is live and delivering to the active AudioWorklet.",
    `Input: ${report.name}`,
    `Negotiated settings: ${report.sampleRate || "unknown"} Hz, ${report.channels || "unknown"} channel(s).`,
    `Echo cancellation: ${report.echoCancellation}; noise suppression: ${report.noiseSuppression}; automatic gain: ${report.autoGainControl}.`,
    `AudioWorklet frames received: ${audioFramesReceived}; sample count: ${capturedSamples.toLocaleString()}.`,
  ].join("\n");
  return report;
}

async function playDiagnosticRecording() {
  if (!diagnosticAudio?.samples?.length) throw new Error("Record five seconds before playback.");
  if (!audioContext || audioContext.state === "closed") throw new Error("The shared audio output is unavailable. Resume microphone capture first.");
  await voiceCore.resumeAudioContext(audioContext);
  const buffer = audioContext.createBuffer(1, diagnosticAudio.samples.length, diagnosticAudio.sampleRate);
  buffer.copyToChannel(diagnosticAudio.samples, 0);
  const source = audioContext.createBufferSource();
  source.buffer = buffer;
  source.connect(audioContext.destination);
  diagnosticPlayback = true;
  segmenter?.reset();
  manualDiagnosticOutput.textContent = "Playing the captured recording through the selected speaker output.";
  try {
    await new Promise((resolve, reject) => {
      source.onended = resolve;
      try { source.start(); } catch (error) { reject(error); }
    });
  } finally {
    window.setTimeout(() => { diagnosticPlayback = false; }, 700);
  }
  return true;
}

async function testGeminiConnection() {
  const result = await window.lisa.geminiStart();
  if (!result?.ok) throw new Error(result?.message || "Gemini Live is not configured or disabled by the selected engine.");
  manualDiagnosticOutput.textContent = `Gemini Live connection passed (${result.model || "configured model"}). Setup completed; the main voice mode was not changed.`;
  return result;
}

async function testGeminiAudioTransport() {
  await testGeminiConnection();
  const silence = new Float32Array(1600); // 100 ms, mono, 16 kHz: no speech or command content.
  const probe = await window.lisa.geminiAudioProbe(voiceCore.encodePcm16(silence));
  manualDiagnosticOutput.textContent = `Gemini Live accepted ${probe.bytes} bytes of 16 kHz mono PCM16 silence. This verifies transport acceptance only, not speech recognition.`;
  return probe;
}

async function testSpeakerOutput() {
  let context = audioContext;
  const ownsContext = !context || context.state === "closed";
  if (ownsContext) context = new AudioContext();
  await voiceCore.resumeAudioContext(context);
  const oscillator = context.createOscillator();
  const gain = context.createGain();
  oscillator.type = "sine";
  oscillator.frequency.value = 660;
  gain.gain.value = 0.04;
  oscillator.connect(gain);
  gain.connect(context.destination);
  if (listening) {
    diagnosticPlayback = true;
    segmenter?.reset();
  }
  manualDiagnosticOutput.textContent = "Playing a short test tone through the current Windows speaker output.";
  try {
    await new Promise((resolve, reject) => {
      oscillator.onended = resolve;
      try {
        oscillator.start();
        oscillator.stop(context.currentTime + 0.45);
      } catch (error) { reject(error); }
    });
  } finally {
    oscillator.disconnect();
    gain.disconnect();
    if (listening) window.setTimeout(() => { diagnosticPlayback = false; }, 700);
    if (ownsContext) await context.close();
  }
  manualDiagnosticOutput.textContent = "Speaker test tone finished. Confirm that it was audible from the selected Windows output.";
}

async function testCompleteVoicePipeline() {
  await runMicrophoneDiagnostic();
  const recording = await recordDiagnosticAudio();
  return transcribeDiagnosticAudio(recording);
}

async function exportSanitizedVoiceDiagnostics() {
  const track = mediaStream?.getAudioTracks()[0];
  const actual = track?.getSettings?.() || {};
  const safe = {
    exportedAt: new Date().toISOString(),
    voiceState,
    listening,
    communicationMode: voiceSettings?.communicationMode || "unknown",
    voiceEngine: voiceSettings?.voiceEngine || "unknown",
    microphone: {
      active: Boolean(track && track.readyState === "live"),
      muted: Boolean(track?.muted),
      sampleRate: actual.sampleRate || audioContext?.sampleRate || null,
      channelCount: actual.channelCount || null,
      echoCancellation: actual.echoCancellation ?? null,
      noiseSuppression: actual.noiseSuppression ?? null,
      autoGainControl: actual.autoGainControl ?? null,
    },
    audio: {
      workletFrames: audioFramesReceived,
      capturedSamples,
      audioGaps,
      reorderedAudioFrames,
      clippedRatio: analyzedAudioSamples ? clippedSamples / analyzedAudioSamples : null,
    },
    providers: {
      shruti: voiceSettings?.runtime?.last?.status || "unknown",
      geminiConfigured: Boolean(voiceSettings?.gemini?.configured),
      geminiState: voiceSettings?.gemini?.state || "unknown",
    },
    latency: { ...latencyMetrics },
    privacy: "Transcript text, microphone names, vocabulary, file paths, and credentials are excluded.",
  };
  const result = await window.lisa.exportVoiceDiagnostics(safe);
  manualDiagnosticOutput.textContent = result?.saved
    ? `Exported sanitized voice diagnostics to ${result.filePath}. Transcript text, microphone names, vocabulary, and credentials were excluded.`
    : "Voice diagnostics export cancelled.";
}

async function runPerformanceDiagnostics() {
  diagnosticsButton.disabled = true;
  diagnosticsOutput.textContent = "Measuring system usage…";
  try {
    const metrics = await window.lisa.getDiagnostics();
    const gpu = metrics.gpu.available
      ? `${metrics.gpu.name}: ${metrics.gpu.usedMiB}/${metrics.gpu.totalMiB} MiB VRAM, ${metrics.gpu.utilizationPercent}%`
      : metrics.gpu.error;
    const processes = metrics.appProcesses
      .map((process) => `${process.type} PID ${process.pid}: ${process.cpuPercent}% CPU, ${process.workingSetMiB} MiB`)
      .join("\n");
    diagnosticsOutput.textContent = [
      `Measured: ${metrics.measuredAt}`,
      `System CPU: ${metrics.systemCpuPercent}%`,
      `LISA main-process CPU: ${metrics.mainProcessCpuPercent}%`,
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
  if (appVoiceDictationActive) {
    void stopAppVoiceDictation(false);
  }
  if (diagnosticRecording) {
    const recording = diagnosticRecording;
    diagnosticRecording = undefined;
    window.clearTimeout(recording.timeout);
    recordFiveSecondsButton.disabled = false;
    recordFiveSecondsButton.textContent = "Record five seconds";
    recording.reject(new Error("Microphone capture stopped before the diagnostic recording completed."));
  }
  diagnosticPlayback = false;
  window.clearTimeout(captureRecoveryTimer);
  captureRecoveryTimer = undefined;
  window.clearTimeout(captureHealthyTimer);
  captureHealthyTimer = undefined;
  window.clearTimeout(captureTrackMuteTimer);
  captureTrackMuteTimer = undefined;
  const nodeToFlush = audioNode;
  if (nodeToFlush && listening) {
    nodeToFlush.port.postMessage({ type: "flush" });
    await new Promise((resolve) => window.setTimeout(resolve, 30));
  }
  if (manualDictation) {
    void finishManualDictation();
  } else {
    segmenter?.reset();
  }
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
  if (audioAnalyser) {
    try {
      audioAnalyser.disconnect();
    } catch {
      // Analyser may already be disconnected with the closed context.
    }
    audioAnalyser = undefined;
  }
  if (window.LisaAudioTap) {
    window.LisaAudioTap = null;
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
  doubleClapDetector?.reset();
  doubleClapDetector = undefined;
  resetGeminiStreamState();
  if (window.lisa?.geminiStop) {
    void window.lisa.geminiStop().catch(() => { });
  }
  clearDoubleClapWake();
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

async function startManualDictation() {
  if (manualDictation || dictationFinalizing) {
    return;
  }
  await transcriptionQueue;
  if (!listening) {
    await startCapture();
  }
  if (!listening || !audioContext) {
    throw new Error("Microphone capture is not available for dictation.");
  }
  dictationChunks = [];
  dictationSamples = 0;
  dictationSampleRate = audioContext.sampleRate;
  dictationStartSampleOffset = capturedSamples;
  dictationGeneration += 1;
  dictationPartialInFlight = false;
  dictationPartialPromise = Promise.resolve();
  lastDictationPartialAt = Date.now();
  manualDictation = true;
  segmenter?.reset();
  clearDoubleClapWake();
  updateMicrophoneButtons();
  updatePipelineDiagnostic("vad", "manual dictation recording; no commands are executed");
  setVoiceState("Listening", "Dictation is recording. Stop to transcribe and review before sending.");
  if (liveTranscriptEl) {
    liveTranscriptEl.textContent = "Dictation recording… partial previews are never executed.";
  }
}

async function resumeActiveAudioContext(context) {
  if (audioContextResumePending) {
    return false;
  }
  audioContextResumePending = true;
  try {
    const sampleRate = await voiceCore.resumeAudioContext(context);
    updatePipelineDiagnostic("audioContext", `running at ${sampleRate} Hz; resampling to 16000 Hz`);
    return true;
  } catch (error) {
    await stopCapture("Error", `Microphone AudioContext could not resume: ${error.message}`);
    reportVoiceError("audioContext", error);
    return false;
  } finally {
    audioContextResumePending = false;
  }
}

function scheduleCaptureRecovery({ trackEnded = false, workletTimeout = false, deviceUnavailable = false } = {}) {
  if (captureRecoveryTimer) return;
  const plan = voiceCore.getCaptureRecoveryPlan({
    trackEnded,
    workletTimeout,
    deviceUnavailable,
  });
  if (!plan.shouldRetry || muted || !voiceSettings?.listeningEnabled) {
    return;
  }
  if (captureRetryCount >= 5) {
    updatePipelineDiagnostic("microphone", "recovery stopped after five attempts; check Windows microphone access and device availability");
    setVoiceState("Error", "Microphone recovery failed after five attempts. Check the selected input and Windows privacy settings, then retry.");
    return;
  }
  captureRetryCount += 1;
  if (plan.useDefaultDevice) {
    voiceSettings.microphoneDeviceId = "";
    void persistVoiceSetting("microphoneDeviceId", "").catch((error) => {
      reportVoiceError("microphone", error);
    });
  }
  updatePipelineDiagnostic(
    "microphone",
    `capture interrupted; retry ${captureRetryCount}/5 using ${plan.useDefaultDevice ? "system default" : "selected microphone"}`
  );
  const delayMs = Math.max(plan.delayMs, voiceCore.getCaptureRecoveryDelay(captureRetryCount));
  setVoiceState("Listening", `Restarting microphone (${captureRetryCount}/5) in ${Math.ceil(delayMs / 1000)}s…`);
  captureRecoveryTimer = window.setTimeout(() => {
    captureRecoveryTimer = undefined;
    if (!muted && voiceSettings?.listeningEnabled && !listening) {
      void startCapture();
    }
  }, delayMs);
}

function geminiEngineWanted() {
  if (appVoiceDictationActive) return false;
  const engine = voiceSettings?.voiceEngine || "auto";
  return voiceCore.shouldUseGemini(
    engine,
    voiceSettings?.gemini?.configured === true,
    geminiBroken,
  );
}

function scheduleGeminiRetry() {
  if (appVoiceDictationActive || geminiRetryTimer || voiceSettings?.voiceEngine !== "auto" || !voiceSettings?.gemini?.configured) return;
  const delay = geminiRetryDelay;
  geminiRetryDelay = Math.min(geminiRetryDelay * 3, 60000);
  debugVoice("PROVIDER", `Gemini Live reconnect scheduled in ${Math.round(delay / 1000)} seconds`);
  geminiRetryTimer = window.setTimeout(async () => {
    geminiRetryTimer = undefined;
    if (appVoiceDictationActive || muted || !voiceSettings?.listeningEnabled || voiceSettings?.voiceEngine !== "auto") return;
    geminiBroken = false;
    if (listening && audioContext) {
      void connectGeminiInBackground(captureGeneration, audioContext);
    } else {
      geminiFailures = 0;
      await startCapture();
    }
  }, delay);
}

function resetGeminiStreamState() {
  geminiLive = false;
  geminiConnecting = false;
  geminiActivationPending = false;
  geminiConnectGeneration = -1;
  geminiResampler = undefined;
  geminiPcmPending = [];
  geminiPcmPendingCount = 0;
  pendingGeminiAudioBuffer?.clear();
  pendingGeminiAudioBuffer = undefined;
  geminiTurnAudioBuffer?.clear();
  geminiTurnAudioBuffer = undefined;
  geminiTurnUserTranscriptSeen = false;
  geminiTurnToolCallSeen = false;
  geminiBufferDroppedSamples = 0;
  geminiBufferDropLogAt = 0;
}

function rememberGeminiTurnAudio(input) {
  if (!(input instanceof Float32Array) || input.length === 0 || !audioContext) return;
  const maximumSamples = Math.round(audioContext.sampleRate * MAX_PENDING_GEMINI_SECONDS);
  if (!geminiTurnAudioBuffer || geminiTurnAudioBuffer.maximumSamples !== maximumSamples) {
    geminiTurnAudioBuffer = new voiceCore.BoundedAudioFrameBuffer(maximumSamples);
  }
  const queued = geminiTurnAudioBuffer.push(input);
  if (queued.droppedSamples > 0 && Date.now() - geminiBufferDropLogAt >= 1000) {
    geminiBufferDropLogAt = Date.now();
    debugVoice("BUFFER", `Gemini fallback turn buffer full; discarded ${Math.round(queued.droppedSamples * 1000 / audioContext.sampleRate)} ms of oldest audio`);
  }
}

function recoverGeminiTurnWithShruti(buffered, sampleRate) {
  if (!segmenter || !Array.isArray(buffered?.frames) || buffered.frames.length === 0) return 0;
  segmenter.reset();
  const utterances = [];
  for (const frame of buffered.frames) {
    const utterance = segmenter.push(frame);
    if (utterance) utterances.push(utterance);
  }
  const tail = segmenter.finish();
  if (tail) utterances.push(tail);
  segmenter.reset();
  if (utterances.length === 0) {
    debugVoice("BUFFER", "Gemini fallback buffer contained no VAD-qualified speech");
    updatePipelineDiagnostic("vad", "Gemini failed; buffered audio contained no VAD-qualified speech");
    return 0;
  }
  segmentCapturedNearAssistantSpeech = speaking || Date.now() - speechEndedAt < 3000;
  debugVoice("BUFFER", `Recovered ${utterances.length} VAD-qualified utterance(s) for single-provider Shruti fallback`);
  updatePipelineDiagnostic("gemini", `session failed; routing ${utterances.length} uncommitted buffered utterance(s) to Shruti once`);
  for (const utterance of utterances) queueTranscription(utterance, sampleRate);
  return utterances.length;
}

function queuePendingGeminiAudio(input) {
  if (!(input instanceof Float32Array) || input.length === 0 || !audioContext) return;
  const maximumSamples = Math.round(audioContext.sampleRate * MAX_PENDING_GEMINI_SECONDS);
  if (!pendingGeminiAudioBuffer || pendingGeminiAudioBuffer.maximumSamples !== maximumSamples) {
    pendingGeminiAudioBuffer = new voiceCore.BoundedAudioFrameBuffer(maximumSamples);
  }
  const queued = pendingGeminiAudioBuffer.push(input);
  if (queued.droppedSamples > 0) {
    geminiBufferDroppedSamples += queued.droppedSamples;
    if (Date.now() - geminiBufferDropLogAt >= 1000) {
      geminiBufferDropLogAt = Date.now();
      const droppedMs = Math.round(geminiBufferDroppedSamples * 1000 / audioContext.sampleRate);
      updatePipelineDiagnostic("gemini", `connection delayed; discarded ${droppedMs} ms of oldest audio after the ${MAX_PENDING_GEMINI_SECONDS} second buffer filled`);
      debugVoice("BUFFER", `Gemini setup buffer full; ${droppedMs} ms oldest audio discarded`);
    }
  }
}

function flushPendingGeminiAudio() {
  if (!geminiResampler || !pendingGeminiAudioBuffer?.sampleCount) return;
  const queued = pendingGeminiAudioBuffer.drain();
  const bufferedSamples = queued.sampleCount;
  for (const chunk of queued.frames) streamGeminiAudio(chunk);
  flushGeminiAudio();
  debugVoice("BUFFER", `Forwarded ${((bufferedSamples / audioContext.sampleRate) || 0).toFixed(2)} seconds of buffered audio to Gemini Live`);
}

function activateGeminiSession(session, generation, context) {
  if (appVoiceDictationActive || generation !== captureGeneration || audioContext !== context || !listening || muted) {
    return false;
  }
  if (voiceSettings?.voiceEngine === "auto" &&
      (segmenter?.active || queuedTranscriptionCount > 0 || activeExecutions > 0)) {
    geminiActivationPending = true;
    updatePipelineDiagnostic("gemini", "connected; waiting for the current Shruti utterance and command to finish before switching providers");
    return false;
  }
  geminiActivationPending = false;
  geminiConnecting = false;
  geminiLive = true;
  geminiFailures = 0;
  geminiBroken = false;
  geminiRetryDelay = 5000;
  window.clearTimeout(geminiRetryTimer);
  geminiRetryTimer = undefined;
  geminiResampler = new voiceCore.StreamingResampler(
    context.sampleRate,
    voiceCore.TARGET_SAMPLE_RATE,
  );
  flushPendingGeminiAudio();
  updatePipelineDiagnostic("gemini", `live session ready (${session?.model || "gemini-live"})`);
  debugVoice("PROVIDER", `Gemini Live connected (${session?.model || "configured model"})`);
  return true;
}

function tryActivatePendingGemini() {
  if (appVoiceDictationActive || !geminiActivationPending || !listening || !audioContext ||
      segmenter?.active || queuedTranscriptionCount > 0 || activeExecutions > 0) {
    return;
  }
  // The session was already negotiated. The next captured frame starts the
  // live stream after the active offline utterance has been consumed.
  const context = audioContext;
  geminiActivationPending = false;
  geminiConnecting = false;
  geminiLive = true;
  geminiResampler = new voiceCore.StreamingResampler(context.sampleRate, voiceCore.TARGET_SAMPLE_RATE);
  flushPendingGeminiAudio();
  updatePipelineDiagnostic("gemini", "live session ready; switched providers after the offline utterance completed");
}

async function connectGeminiInBackground(generation, context) {
  if (appVoiceDictationActive || geminiConnectGeneration === generation || geminiLive || !listening || generation !== captureGeneration) return;
  geminiConnectGeneration = generation;
  geminiConnecting = true;
  updatePipelineDiagnostic("gemini", "microphone is active; connecting Gemini Live in the background");
  try {
    const session = await window.lisa.geminiStart();
    if (generation !== captureGeneration || audioContext !== context || !listening || muted ||
        !voiceSettings?.listeningEnabled) {
      await window.lisa.geminiStop().catch(() => {});
      return;
    }
    if (!session?.ok) throw new Error(session?.message || "Gemini Live is unavailable.");
    geminiFailures = 0;
    geminiBroken = false;
    activateGeminiSession(session, generation, context);
  } catch (error) {
    if (generation !== captureGeneration || !listening) return;
    geminiConnecting = false;
    const pendingSeconds = audioContext && (pendingGeminiAudioBuffer?.sampleCount || 0) > 0
      ? (pendingGeminiAudioBuffer?.sampleCount || 0) / audioContext.sampleRate
      : 0;
    geminiFailures += 1;
    geminiBroken = geminiFailures >= 2;
    updatePipelineDiagnostic(
      "gemini",
      `connect failed: ${error.message}${voiceSettings?.voiceEngine === "online" ? "" : "; Shruti offline remains active"}`,
    );
    debugVoice("PROVIDER", `Gemini Live failed: ${error.message}`);
    if (voiceSettings?.voiceEngine === "online") {
      if (pendingSeconds > 0) {
        const message = `Gemini Live failed after buffering ${pendingSeconds.toFixed(1)} seconds of audio. Online mode cannot transcribe offline: ${error.message}`;
        debugVoice("BUFFER", `${pendingSeconds.toFixed(1)} seconds of buffered audio expired with surfaced provider failure`);
        await stopCapture("Error", message);
        setVoiceState("Error", message);
      } else {
        await stopCapture("Error", `Gemini Live unavailable: ${error.message}`);
        setVoiceState("Error", `Gemini Live unavailable: ${error.message}`);
      }
    } else if (!voiceSettings?.runtime?.available) {
      await stopCapture("Error", "Gemini Live failed and Shruti offline is unavailable.");
      setVoiceState("Error", "Gemini Live failed and Shruti offline is unavailable.");
    } else {
      scheduleGeminiRetry();
    }
  } finally {
    if (geminiConnectGeneration === generation) geminiConnectGeneration = -1;
  }
}

function flushGeminiAudio() {
  if (geminiPcmPendingCount === 0) {
    return;
  }
  const merged = new Float32Array(geminiPcmPendingCount);
  let offset = 0;
  for (const chunk of geminiPcmPending) {
    merged.set(chunk, offset);
    offset += chunk.length;
  }
  geminiPcmPending = [];
  geminiPcmPendingCount = 0;
  const encoded = voiceCore.encodePcm16(merged);
  try {
    window.lisa.geminiAudio(encoded);
  } catch (error) {
    updatePipelineDiagnostic("gemini", `could not queue ${encoded.byteLength} bytes of PCM16 audio: ${error.message}`);
    debugVoice("GEMINI", `Audio IPC send failed: ${error.message}`);
    if (geminiLive) void handleGeminiFailure(error.message);
  }
}

function streamGeminiAudio(input) {
  if (!geminiResampler) {
    return;
  }
  const pcm = geminiResampler.push(input);
  if (pcm.length === 0) {
    return;
  }
  geminiPcmPending.push(pcm);
  geminiPcmPendingCount += pcm.length;
  if (geminiPcmPendingCount >= 1600) {
    flushGeminiAudio();
  }
}

function ensureGeminiPlaybackContext() {
  if (!geminiPlaybackContext || geminiPlaybackContext.state === "closed") {
    try {
      geminiPlaybackContext = new AudioContext({ sampleRate: 24000 });
    } catch {
      geminiPlaybackContext = new AudioContext();
    }
    geminiPlaybackNextTime = 0;
  }
  if (geminiPlaybackContext.state === "suspended") {
    void geminiPlaybackContext.resume();
  }
  return geminiPlaybackContext;
}

function flushGeminiPlayback() {
  geminiPlaybackNextTime = 0;
  for (const source of geminiPlaybackSources) {
    try {
      source.stop();
    } catch {
      // Source may have already finished.
    }
    try {
      source.disconnect();
    } catch {
      // Already disconnected.
    }
  }
  geminiPlaybackSources.clear();
}

function playGeminiAudioChunk(base64) {
  if (typeof base64 !== "string" || !base64) {
    return;
  }
  try {
    const bytes = Uint8Array.from(atob(base64), (char) => char.charCodeAt(0));
    const samples = voiceCore.decodePcm16(bytes.buffer);
    if (samples.length === 0) {
      return;
    }
    const context = ensureGeminiPlaybackContext();
    const buffer = context.createBuffer(1, samples.length, 24000);
    buffer.copyToChannel(samples, 0);
    const source = context.createBufferSource();
    source.buffer = buffer;
    source.connect(context.destination);
    const startAt = Math.max(context.currentTime, geminiPlaybackNextTime);
    source.start(startAt);
    geminiPlaybackNextTime = startAt + buffer.duration;
    geminiPlaybackSources.add(source);
    source.onended = () => {
      geminiPlaybackSources.delete(source);
    };
    if (listening && voiceState === "Listening") {
      setVoiceState("Speaking", "Gemini Live is responding.");
    }
  } catch (error) {
    updatePipelineDiagnostic("gemini", `playback failed: ${error.message}`);
  }
}

function handleGeminiEvent(event) {
  if (!event || typeof event !== "object") {
    return;
  }
  switch (event.type) {
    case "audio":
      playGeminiAudioChunk(event.data);
      break;
    case "interrupted":
      window.clearTimeout(geminiDrainTimer);
      geminiDrainTimer = undefined;
      flushGeminiPlayback();
      if (listening && voiceState === "Speaking") {
        setVoiceState("Listening", "Gemini Live — speak naturally, or say Bye for standby.");
      }
      break;
    case "vision-input-queued":
      setScreenVisionStatus(`Image queued for Gemini Live from ${event.source || "the selected image"}; waiting for the model response.`);
      updatePipelineDiagnostic("gemini", `vision frame queued (${event.model || "Gemini Live"}; ${event.imageBytes || 0} bytes)`);
      break;
    case "vision-response-received":
      setScreenVisionStatus(`Gemini Live response started for ${event.source || "the shared screen"}.`);
      break;
    case "vision-response-complete":
      if (!event.responseReceived) {
        setScreenVisionStatus("Gemini Live ended the turn without a visible multimodal response. Check the latest transcript before relying on it.");
        updatePipelineDiagnostic("gemini", "vision turn completed without a response payload");
      } else {
        setScreenVisionStatus(`Gemini Live response received in ${event.latencyMs ?? "?"} ms. Check the conversation transcript for its answer.`);
        updatePipelineDiagnostic("gemini", `multimodal response received (${event.latencyMs ?? "?"} ms)`);
      }
      break;
    case "vision-response-failed":
      setScreenVisionStatus(`Gemini did not complete the screen response: ${event.message || "unknown error"}`);
      updatePipelineDiagnostic("gemini", `vision response failed: ${event.message || "unknown error"}`);
      break;
    case "vision-send-failed":
      setScreenVisionStatus(`Could not queue the screen image: ${event.message || "unknown error"}`);
      updatePipelineDiagnostic("gemini", `vision image rejected: ${event.message || "unknown error"}`);
      break;
    case "vision-context-frame-queued":
      updatePipelineDiagnostic("gemini", `live screen frame queued (${event.model || "Gemini Live"}; ${event.imageBytes || 0} bytes; server receipt not confirmed)`);
      break;
    case "vision-context-frame-skipped":
      if (screenSharingStatus) screenSharingStatus.textContent = `A screen update was skipped: ${event.reason || "Gemini Live was not ready"}`;
      break;
    case "vision-context-frame-failed":
      if (screenSharingStatus) screenSharingStatus.textContent = `Screen frame could not be queued: ${event.message || "unknown error"}`;
      updatePipelineDiagnostic("gemini", `live screen frame rejected: ${event.message || "unknown error"}`);
      break;
    case "user-transcript": {
      const text = voiceCore.sanitizeTranscript(event.text);
      if (!text) {
        break;
      }
      if ((screenObservationState === "running" || screenSharingActive) && isStopScreenObservationPhrase(text)) {
        if (event.final) addMessage("user", text);
        void interruptCurrentSpeech();
        void stopScreenObservationFromUI();
        updatePipelineDiagnostic("wakeWord", "screen observation stopped from Gemini microphone transcript");
        break;
      }
      if (micBadge) {
        micBadge.textContent = "Mic: Hearing voice";
        micBadge.classList.remove("is-quiet");
        micBadge.classList.add("is-on");
      }
      if (commandBadge) {
        commandBadge.textContent = event.final ? "Voice transcribed" : "Hearing voice…";
        commandBadge.classList.toggle("is-detected", !event.final);
      }
      if (event.final) {
        geminiTurnUserTranscriptSeen = true;
        showRawTranscript(text);
        if (recognizedTranscriptEl) {
          recognizedTranscriptEl.textContent = text;
        }
        addMessage("user", text);
        updatePipelineDiagnostic("transcription", `Gemini heard: ${text}`);
      } else if (liveTranscriptEl && !event.interim) {
        liveTranscriptEl.textContent = `You: ${text}`;
      } else if (liveTranscriptEl && event.interim) {
        liveTranscriptEl.textContent = `You: ${text}…`;
      }
      break;
    }
    case "assistant-transcript": {
      const text = voiceCore.sanitizeTranscript(event.text);
      if (!text) {
        break;
      }
      if (event.final) {
        addMessage("assistant", text);
        updatePipelineDiagnostic("transcription", `Gemini replied: ${text.slice(0, 80)}`);
      } else if (liveTranscriptEl) {
        liveTranscriptEl.textContent = `LISA: ${text}`;
      }
      break;
    }
    case "turn-complete": {
      geminiTurnAudioBuffer?.clear();
      geminiTurnUserTranscriptSeen = false;
      geminiTurnToolCallSeen = false;
      const backlogMs = geminiPlaybackContext && geminiPlaybackContext.state !== "closed"
        ? Math.max(0, (geminiPlaybackNextTime - geminiPlaybackContext.currentTime) * 1000)
        : 0;
      window.clearTimeout(geminiDrainTimer);
      geminiDrainTimer = window.setTimeout(() => {
        geminiDrainTimer = undefined;
        if (listening && voiceState === "Speaking") {
          setVoiceState("Listening", "Gemini Live — speak naturally, or say Bye for standby.");
        }
      }, backlogMs + 150);
      break;
    }
    case "state":
      updatePipelineDiagnostic("gemini", `${event.state}${event.detail ? ` (${event.detail})` : ""}`);
      if (event.state === "ready" && listening && voiceState === "Listening") {
        setVoiceState("Listening", "Gemini Live ready — speak naturally.");
      }
      if ((event.state === "error" || event.state === "closed") && geminiLive) {
        void handleGeminiFailure(event.detail || "Gemini Live session ended.");
      }
      break;
    case "error":
      updatePipelineDiagnostic("gemini", `error: ${event.message}`);
      if (geminiLive) {
        void handleGeminiFailure(event.message || "Gemini Live error.");
      }
      break;
    case "audio-send-failed":
      updatePipelineDiagnostic("gemini", `audio frame rejected: ${event.message || "unknown error"}`);
      if (geminiLive) {
        void handleGeminiFailure(event.message || "Gemini Live rejected microphone audio.");
      }
      break;
    case "tool-call":
      geminiTurnToolCallSeen = true;
      updatePipelineDiagnostic("gemini", "desktop tool call routed through the Go backend and existing permission checks");
      break;
    default:
      break;
  }
}

async function handleGeminiFailure(message) {
  const uncommittedAudioSeconds = audioContext && geminiTurnAudioBuffer?.sampleCount
    ? geminiTurnAudioBuffer.sampleCount / audioContext.sampleRate
    : 0;
  const canRecoverBufferedTurn = voiceSettings?.voiceEngine === "auto" &&
    voiceSettings?.runtime?.available && !geminiTurnUserTranscriptSeen && !geminiTurnToolCallSeen;
  const bufferedTurn = canRecoverBufferedTurn ? geminiTurnAudioBuffer?.drain() : null;
  geminiLive = false;
  geminiConnecting = false;
  geminiActivationPending = false;
  geminiResampler = undefined;
  geminiPcmPending = [];
  geminiPcmPendingCount = 0;
  geminiTurnAudioBuffer?.clear();
  geminiTurnAudioBuffer = undefined;
  geminiTurnUserTranscriptSeen = false;
  geminiTurnToolCallSeen = false;
  geminiFailures += 1;
  geminiBroken = geminiFailures >= 2;
  updatePipelineDiagnostic("gemini", `session failed: ${message}`);
  debugVoice("PROVIDER", `Gemini Live disconnected: ${message}`);
  flushGeminiPlayback();
  if (voiceSettings?.voiceEngine === "online") {
    const detail = uncommittedAudioSeconds > 0
      ? `Gemini Live unavailable: ${message}. ${uncommittedAudioSeconds.toFixed(1)} seconds of the current turn could not be replayed in Online mode.`
      : `Gemini Live unavailable: ${message}`;
    if (listening) await stopCapture("Error", detail);
    setVoiceState("Error", detail);
    return;
  }
  if (listening && voiceSettings?.runtime?.available) {
    if (bufferedTurn?.sampleCount > 0 && audioContext) {
      recoverGeminiTurnWithShruti(bufferedTurn, audioContext.sampleRate);
    } else {
      segmenter?.reset();
    }
    updatePipelineDiagnostic("vad", "Gemini disconnected; continuing with local Shruti recognition");
    setVoiceState("Listening", "Gemini Live disconnected. Shruti offline is still listening.");
    scheduleGeminiRetry();
  } else if (voiceSettings?.listeningEnabled && !muted && voiceSettings?.runtime?.available) {
    await startCapture();
    scheduleGeminiRetry();
  } else {
    setVoiceState("Error", "Gemini Live failed and Shruti offline is unavailable.");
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
    await stopCapture("Sleep", muted ? "Microphone is muted." : "Listening is paused.");
    return;
  }
  const preferGemini = geminiEngineWanted();
  debugVoice("PROVIDER", `Selected ${preferGemini ? "Gemini Live" : "Shruti offline"} for ${voiceSettings?.voiceEngine || "auto"} mode`);
  const shrutiReady = voiceSettings?.runtime?.available === true;
  if (!preferGemini && !shrutiReady) {
    updatePipelineDiagnostic("shruti", voiceSettings?.runtime?.message || "Offline runtime unavailable");
    await stopCapture("Offline", voiceSettings?.runtime?.message || "Configure offline voice recognition.");
    return;
  }
  updatePipelineDiagnostic(
    "gemini",
    preferGemini
      ? `online voice preferred (${voiceSettings?.gemini?.model || "gemini-live"})`
      : voiceSettings?.gemini?.configured
        ? "offline engine selected; Shruti path active"
        : "no GEMINI_API_KEY configured; Shruti path active",
  );
  const generation = ++captureGeneration;
  captureStartPromise = (async () => {
    let failed = false;
    let failureStage = "microphone";
    let frameTimeout;
    try {
      audioFramesReceived = 0;
      capturedSamples = 0;
      expectedAudioSequence = 0;
      audioGaps = 0;
      reorderedAudioFrames = 0;
      clippedSamples = 0;
      analyzedAudioSamples = 0;
      resetGeminiStreamState();
      geminiConnecting = preferGemini;
      updatePipelineDiagnostic("audioGaps", "none detected");
      updatePipelineDiagnostic("audioFrameOrder", "in order");
      updatePipelineDiagnostic("clipping", "0.00%");
      updatePipelineDiagnostic("microphone", "requesting access");
      updatePipelineDiagnostic("audioWorklet", "loading");
      updatePipelineDiagnostic("vad", "waiting for speech");
      updatePipelineDiagnostic("transcription", "idle");
      updatePipelineDiagnostic(
        "wakeWord",
        isWakeSessionActive() ? "awake; continuous commands enabled until Bye" : "waiting for a double clap",
      );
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
          `${context.state} at ${context.sampleRate} Hz; resampling to 16000 Hz`,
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
      const inputSettings = microphoneTrack?.getSettings?.() || {};
      const inputName = microphoneTrack?.label || "default input";
      updatePipelineDiagnostic(
        "microphone",
        `access granted: ${inputName}; channels=${inputSettings.channelCount ?? "unknown"}; ${inputSampleRate || "unknown"} Hz; EC=${inputSettings.echoCancellation ?? "unknown"}, NS=${inputSettings.noiseSuppression ?? "unknown"}, AGC=${inputSettings.autoGainControl ?? "unknown"}`,
      );
      debugVoice("MIC", `Microphone connected: ${inputName}${inputSampleRate ? ` (${inputSampleRate} Hz)` : ""}`);
      microphoneTrack?.addEventListener("mute", () => {
        updatePipelineDiagnostic("microphone", "input track is muted");
        window.clearTimeout(captureTrackMuteTimer);
        captureTrackMuteTimer = window.setTimeout(() => {
          if (generation === captureGeneration && microphoneTrack?.muted) {
            void stopCapture("Listening", "Microphone input stopped; restarting capture.");
            scheduleCaptureRecovery({ deviceUnavailable: true });
          }
        }, 2000);
      });
      microphoneTrack?.addEventListener("unmute", () => {
        window.clearTimeout(captureTrackMuteTimer);
        captureTrackMuteTimer = undefined;
        updatePipelineDiagnostic("microphone", microphoneTrack.label || "input track active");
      });
      microphoneTrack?.addEventListener("ended", () => {
        if (generation === captureGeneration) {
          void stopCapture("Listening", "Microphone track ended; restarting capture.");
          scheduleCaptureRecovery({ trackEnded: true });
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
        `running at ${actualSampleRate} Hz; resampling to 16000 Hz`,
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
      audioNode = new AudioWorkletNode(audioContext, "lisa-capture", {
        numberOfInputs: 1,
        numberOfOutputs: 1,
        outputChannelCount: [1],
      });
      const mutedOutput = audioContext.createGain();
      mutedOutput.gain.value = 0;
      segmenter = new voiceCore.VoiceActivitySegmenter({
        sampleRate: context.sampleRate,
        threshold: 0.002,
        onsetMs: 60,
        silenceMs: voiceSettings?.postRollMs ?? 450,
        preRollMs: voiceSettings?.preRollMs ?? 320,
        minimumMs: 100,
        maximumMs: 30000,
        adaptive: true,
      });
      doubleClapDetector = new voiceCore.DoubleClapDetector({ sampleRate: context.sampleRate });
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
        const frame = data && data.samples ? data : null;
        const sequence = frame && Number.isInteger(frame.sequence) ? frame.sequence : expectedAudioSequence;
        if (sequence < expectedAudioSequence) {
          reorderedAudioFrames += 1;
          updatePipelineDiagnostic(
            "audioFrameOrder",
            `${reorderedAudioFrames} duplicate or out-of-order frames discarded`,
          );
          return;
        }
        let missingFrames = sequence - expectedAudioSequence;
        expectedAudioSequence = sequence + 1;
        const input = frame
          ? (frame.samples instanceof Float32Array ? frame.samples : new Float32Array(frame.samples))
          : (data instanceof Float32Array ? data : new Float32Array(data));
        if (generation !== captureGeneration || audioContext !== context || input.length === 0) {
          return;
        }
        audioFramesReceived += 1;
        const sampleOffset = frame && Number.isSafeInteger(frame.sampleOffset) ? frame.sampleOffset : capturedSamples;
        if (sampleOffset > capturedSamples) {
          const gapSamples = sampleOffset - capturedSamples;
          missingFrames = Math.max(
            missingFrames,
            Math.ceil(gapSamples / Math.max(1, Math.round(context.sampleRate * 0.02))),
          );
        }
        if (missingFrames > 0) {
          audioGaps += missingFrames;
          updatePipelineDiagnostic("audioGaps", `${audioGaps} missing 20 ms frames detected`);
        }
        capturedSamples = Math.max(capturedSamples, sampleOffset + input.length);
        if (resolveFirstFrame) {
          resolveFirstFrame(true);
          resolveFirstFrame = undefined;
          cancelPendingFrameCheck = undefined;
          window.clearTimeout(captureHealthyTimer);
          captureHealthyTimer = window.setTimeout(() => { captureRetryCount = 0; }, 10000);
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
          if (audioFramesReceived === 1 || audioFramesReceived % 50 === 0) {
            debugVoice("AUDIO", `${audioFramesReceived} frames received at ${context.sampleRate} Hz`);
          }
        }
        if (now - inputLevelUpdatedAt >= 125) {
          inputLevelUpdatedAt = now;
          updateInputLevel(input);
        }
        if (diagnosticPlayback) {
          segmenter.reset();
          doubleClapDetector?.reset();
          return;
        }
        if (diagnosticRecording) {
          acceptDiagnosticFrame(input);
          segmenter.reset();
          doubleClapDetector?.reset();
          updatePipelineDiagnostic("vad", "manual five-second diagnostic recording; VAD and command routing bypassed");
          return;
        }
        if (speaking || voiceState === "Speaking") {
          if (!bargeInRequested && bargeInDetector?.push(input)) {
            bargeInRequested = true;
            void interruptCurrentSpeech().catch((error) => {
              reportVoiceError("speech", new Error(`Could not interrupt speech: ${error.message}`));
            });
          }
          if (geminiLive && bargeInRequested && !appVoiceDictationActive) {
            rememberGeminiTurnAudio(input);
            streamGeminiAudio(input);
          }
          // Do not accumulate LISA's own speaker output into the VAD segmenter.
          segmenter.reset();
          document.body.classList.remove("is-user-speaking");
          updatePipelineDiagnostic("vad", "paused while LISA is speaking");
          return;
        }
        if (manualDictation) {
          appendDictationFrame(input, frame ? frame.sampleOffset : capturedSamples - input.length);
          updatePipelineDiagnostic("vad", "manual dictation recording; no commands are executed");
          return;
        }
        if (dictationFinalizing) {
          segmenter.reset();
          doubleClapDetector?.reset();
          updatePipelineDiagnostic("vad", "waiting for manual dictation transcription to finish");
          return;
        }
        const clapWakeRequired = !appVoiceDictationActive && doubleClapWakeRequired();
        if (clapWakeRequired && !clapWakeActive && doubleClapDetector?.push(input)) {
          segmenter.reset();
          document.body.classList.remove("is-user-speaking");
          updatePipelineDiagnostic("wakeWord", "double clap detected; LISA is awake");
          wakeWithDoubleClap();
          return;
        }
        if (clapWakeRequired && !clapWakeActive && doubleClapDetector?.clapDetected) {
          segmenter.reset();
          document.body.classList.remove("is-user-speaking");
          return;
        }
        if (clapWakeRequired && !clapWakeActive) {
          segmenter.reset();
          document.body.classList.remove("is-user-speaking");
          updatePipelineDiagnostic(
            "vad",
            activeMediaState.playing
              ? "media playing; waiting for a double-clap wake"
              : "waiting for a double-clap wake",
          );
          return;
        }
        if (voiceSettings?.voiceEngine === "online" && !geminiLive && !appVoiceDictationActive) {
          segmenter.reset();
          if (geminiConnecting) {
            queuePendingGeminiAudio(input);
            updatePipelineDiagnostic(
              "gemini",
              `connecting; buffering ${(((pendingGeminiAudioBuffer?.sampleCount || 0) / context.sampleRate) || 0).toFixed(1)} seconds of microphone audio (bounded to ${MAX_PENDING_GEMINI_SECONDS} seconds)`,
            );
          } else {
            updatePipelineDiagnostic("vad", "online provider unavailable");
          }
          return;
        }
        bargeInDetector?.reset();
        bargeInRequested = false;
        if (Date.now() < postSpeechCooldownUntil) {
          segmenter.reset();
          document.body.classList.remove("is-user-speaking");
          return;
        }
        if (geminiLive && !appVoiceDictationActive) {
          rememberGeminiTurnAudio(input);
          streamGeminiAudio(input);
          return;
        }
        const segmentWasActive = segmenter.active;
        const utterance = segmenter.push(input);
        if (segmentWasActive && !segmenter.active) {
          const finish = segmenter.lastFinish;
          if (utterance) {
            debugVoice("VAD", `Speech end; ${finish?.voicedSamples || utterance.length} voiced samples accepted`);
          } else {
            debugVoice("VAD", `Speech rejected: ${finish?.reason || "utterance did not meet the minimum duration"} (${finish?.voicedSamples || 0} voiced samples)`);
          }
        }
        if (!segmentWasActive && segmenter.active) {
          segmentCapturedNearAssistantSpeech = speaking || voiceState === "Speaking" ||
            (speechEndedAt > 0 && now - speechEndedAt < 3000);
          void duckMediaForVoice();
          debugVoice("VAD", `Speech start; adaptive threshold ${segmenter.threshold.toFixed(4)} RMS`);
        }
        document.body.classList.toggle("is-user-speaking", segmenter.active);
        if (segmenter.active) {
          if (commandBadge) {
            commandBadge.textContent = "Voice detected";
            commandBadge.classList.add("is-detected");
          }
          if (liveTranscriptEl) {
            liveTranscriptEl.textContent = "I hear your voice. Keep speaking; I’ll transcribe after you pause.";
          }
          updatePipelineDiagnostic(
            "vad",
            `speech detected; adaptive threshold ${segmenter.threshold.toFixed(3)} RMS`,
          );
        } else if (!utterance) {
          updatePipelineDiagnostic("vad", "waiting for speech");
        }
        if (utterance) {
          const durationSeconds = utterance.length / context.sampleRate;
          updatePipelineDiagnostic("lastUtterance", `${durationSeconds.toFixed(2)} seconds`);
          updatePipelineDiagnostic("vad", "utterance captured; sending to Shruti");
          if (commandBadge) {
            commandBadge.textContent = "Transcribing voice…";
            commandBadge.classList.remove("is-detected");
          }
          if (liveTranscriptEl) {
            liveTranscriptEl.textContent = "Speech captured. Transcribing locally…";
          }
          queueTranscription(utterance, context.sampleRate);
        }
        tryActivatePendingGemini();
      };
      audioSource.connect(audioNode);
      audioNode.connect(mutedOutput);
      mutedOutput.connect(audioContext.destination);
      audioAnalyser = audioContext.createAnalyser();
      audioAnalyser.fftSize = 2048;
      audioAnalyser.smoothingTimeConstant = 0.8;
      audioSource.connect(audioAnalyser);
      audioAnalyser.connect(mutedOutput);
      window.LisaAudioTap = audioAnalyser;
      if (generation !== captureGeneration) {
        await stopCapture("Sleep", "Listening is paused.");
        return;
      }
      listening = true;
      updateMicrophoneButtons();
      refreshConversationSession();
      setVoiceState(
        "Listening",
        isWakeSessionActive()
          ? "Awake — speak commands without repeating a wake phrase. Say Bye to return to standby."
          : "Listening for two claps to wake.",
      );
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
      debugVoice("VOICE", "Listening resumed; AudioWorklet has delivered the first microphone frame");
      if (preferGemini) {
        void connectGeminiInBackground(generation, context);
      }
      setVoiceState(
        "Listening",
        isWakeSessionActive()
          ? "Awake — speak commands without repeating a wake phrase. Say Bye to return to standby."
          : "Listening for two claps to wake.",
      );
    } catch (error) {
      failed = true;
      window.clearTimeout(frameTimeout);
      const microphoneDetail = failureStage === "microphone"
        ? voiceCore.microphoneErrorHint(error)
        : error.message;
      await stopCapture("Error", `Could not start voice capture: ${microphoneDetail}`);
      reportVoiceError(failureStage, error);
      const unavailable =
        /NotFoundError|NotReadableError|OverconstrainedError|device/i.test(error.message);
      scheduleCaptureRecovery({
        deviceUnavailable: unavailable,
        workletTimeout: failureStage === "audioWorklet",
      });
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
  const mode = voiceSettings?.communicationMode === "two-way" ? "two-way conversation" : "one-way commands";
  const status = listening
    ? `continuous ${mode} (${activeExecutions > 0 ? `${activeExecutions} executing` : "ready"})`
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

function isStopScreenObservationPhrase(text) {
  const normalized = voiceCore.normalizeSpeechText(text);
  return [
    "stop screen observation", "stop screen sharing", "stop sharing screen", "stop sharing my screen", "stop observing screen", "stop observing the screen",
    "stop screen monitoring", "stop watching the screen", "stop watching screen",
    "screen observation band karo", "screen dekhna band karo",
  ].some((phrase) => normalized === phrase || normalized.startsWith(`${phrase} `));
}

function isImmediateStopPhrase(text) {
  const normalized = voiceCore.normalizeSpeechText(text);
  return [
    "stop", "stop all", "stop everything", "cancel", "cancel all", "abort",
    "emergency stop", "ruko", "roko", "band karo", "रुक जाओ", "रुको",
  ].includes(normalized);
}

async function triggerEmergencyStop(reasonText = "stop") {
  await stopAppVoiceDictation(false);
  setVoiceState("Stopped", "Cancelling active commands…");
  if (commandBadge) {
    commandBadge.textContent = "Command: STOP ALL";
    commandBadge.classList.add("is-detected");
  }
  try {
    const res = await window.lisa.cancelAll();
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

function queueTranscription(samples, sampleRate) {
  if (queuedTranscriptionCount >= MAX_QUEUED_TRANSCRIPTIONS) {
    updatePipelineDiagnostic("transcription", `backlog full (${MAX_QUEUED_TRANSCRIPTIONS}); utterance dropped to keep audio memory bounded`);
    if (commandBadge) commandBadge.textContent = "Recognition busy; please repeat";
    return;
  }
  const appDictationCapture = appVoiceDictationActive;
  const appDictationGenerationAtCapture = appVoiceDictationGeneration;
  queuedTranscriptionCount += 1;
  const processUtterance = async () => {
    let failed = false;
    try {
      if (!listening) return;
      const durationSeconds = samples.length / sampleRate;
      latencyMetrics.recordingMs = durationSeconds * 1000;
      updatePipelineDiagnostic("transcription", `encoding ${durationSeconds.toFixed(2)} second utterance`);
      const preprocessingStartedAt = Date.now();
      const mono16k = voiceCore.resampleTo16k(samples, sampleRate);
      const prepared = voiceCore.prepareSpeechAudio(
        mono16k,
        voiceCore.TARGET_SAMPLE_RATE,
        { amplifyQuiet: true },
      );
      const wav = voiceCore.encodeWav(prepared, voiceCore.TARGET_SAMPLE_RATE);
      latencyMetrics.preprocessingMs = Date.now() - preprocessingStartedAt;
      debugVoice("BUFFER", `${durationSeconds.toFixed(2)} seconds encoded as ${wav.byteLength} byte 16 kHz mono PCM16 WAV`);
      updatePipelineDiagnostic(
        "shruti",
        `${sampleRate} Hz → 16000 Hz; ${wav.byteLength} byte WAV`,
      );
      updatePipelineDiagnostic("transcription", "transcribing offline with Shruti");
      const requestStartedAt = Date.now();
      const result = await window.lisa.transcribeAudio(wav, transcriptionLanguage());
      const transcript = typeof result === "string" ? result : result?.text || "";
      latencyMetrics.transcriptionMs = result?.totalMs ?? Date.now() - requestStartedAt;
      latencyMetrics.decoderMs = null;
      latencyMetrics.cactusMs = Number.isFinite(result?.cactusMs) ? result.cactusMs : null;
      latencyMetrics.ttftMs = Number.isFinite(result?.ttftMs) ? result.ttftMs : null;
      latencyMetrics.decodeTps = Number.isFinite(result?.decodeTps) ? result.decodeTps : null;
      renderLatencyMetrics();
      debugVoice("SHRUTI", `transcription completed in ${result?.totalMs ?? Date.now() - requestStartedAt} ms`);
      debugVoice(
        "TRANSCRIPT",
        appDictationCapture ? `dictation transcript received (${transcript.length} characters)` : transcript || "(empty transcript)",
      );
      showRawTranscript(transcript);
      if (recognizedTranscriptEl) {
        recognizedTranscriptEl.textContent = transcript || "No words detected in the last recording.";
      }
      if (transcript && liveTranscriptEl) {
        liveTranscriptEl.textContent = `I heard: ${transcript}`;
      }
      if (!transcript && commandBadge) {
        commandBadge.textContent = "Audio captured; no words recognized";
        commandBadge.classList.remove("is-detected");
      }
      updatePipelineDiagnostic(
        "transcription",
        transcript ? `transcript received in ${latencyMetrics.transcriptionMs} ms` : "Shruti returned no text",
      );
      const transcriptValid = voiceCore.isValidTranscript(transcript);
      if (!transcriptValid) {
        debugVoice("VAD", "utterance rejected: transcript was empty, invalid, or hallucinated");
        updatePipelineDiagnostic("wakeWord", "transcript rejected as empty, invalid, or hallucinated");
        if (activeExecutions === 0) {
          restoreMediaUnlessAwaitingCommand();
        }
        return;
      }
      if ((segmentCapturedNearAssistantSpeech || Date.now() - speechEndedAt < 3000) &&
        voiceCore.resemblesEcho(transcript, lastSpokenText)) {
        debugVoice("VAD", "utterance rejected as assistant speech echo");
        updatePipelineDiagnostic("wakeWord", "self-speech echo rejected");
        if (activeExecutions === 0) {
          restoreMediaUnlessAwaitingCommand();
        }
        return;
      }
      if (voiceCore.resemblesPlayingMedia(transcript, activeMediaState.session)) {
        debugVoice("VAD", "utterance rejected as matching background media metadata");
        updatePipelineDiagnostic("wakeWord", "background media lyrics/audio filtered");
        if (activeExecutions === 0) {
          restoreMediaUnlessAwaitingCommand();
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
        debugVoice("VAD", "duplicate transcript rejected");
        updatePipelineDiagnostic("transcription", "duplicate transcript suppressed");
        if (activeExecutions === 0) {
          restoreMediaUnlessAwaitingCommand();
        }
        return;
      }
      if (appDictationCapture &&
          (!appVoiceDictationActive || appDictationGenerationAtCapture !== appVoiceDictationGeneration)) {
        updatePipelineDiagnostic("transcription", "late dictation segment discarded after app dictation stopped");
        return;
      }
      if (!appDictationCapture && appVoiceDictationActive) {
        updatePipelineDiagnostic("transcription", "pre-dictation segment discarded after app dictation started");
        return;
      }
      if (await handleTranscript(transcript, { appDictationCapture, appDictationGenerationAtCapture })) {
        lastAcceptedTranscript = transcript;
        lastAcceptedTranscriptAt = now;
      } else {
        debugVoice("VAD", "transcript rejected by wake-word or command acceptance policy");
        if (activeExecutions === 0) restoreMediaUnlessAwaitingCommand();
      }
    } catch (error) {
      failed = true;
      reportVoiceError("transcription", error);
    } finally {
      queuedTranscriptionCount = Math.max(0, queuedTranscriptionCount - 1);
      tryActivatePendingGemini();
      if (listening) {
        setVoiceState(
          activeExecutions > 0 ? "Executing" : "Listening",
          failed ? "A transcription failed; microphone is still listening for the next command." : "",
        );
      }
    }
  };
  transcriptionQueue = voiceCore.enqueueRecoverableTask(transcriptionQueue, processUtterance, (error) => {
      reportVoiceError("transcription", new Error(`Offline transcription queue failed: ${error.message}`));
  });
}

function isScreenReferencePrompt(command) {
  const prompt = String(command || "").toLocaleLowerCase();
  if (/\b(?:what am i looking at|what changed(?: on my screen)?|what should i do next|which button should i click|where should i click|explain this|read this|read selected text|explain selected text)\b|स्क्रीन पर क्या|स्क्रीन पे क्या|इस एरर|इस बटन|यहाँ क्या/iu.test(prompt)) return true;
  const intent = /\b(?:what(?:'s| is| does)|explain|describe|read|show|compare|tell me|where|which)\b/iu.test(prompt);
  const target = /\b(?:my|the|this|current|active|selected|visible|shown|screen|screenshot|display|window|page|button|error|code|diagram|paragraph|form|selected text)\b/iu.test(prompt);
  return intent && target;
}

async function sendScreenAwareQuestion(command, originalTranscript) {
  addMessage("user", originalTranscript || command);
  setScreenVisionStatus("Sending your screen-related question to the active Gemini Live conversation…", true);
  try {
    await window.lisa.sendScreenAwareText(command);
  } catch (error) {
    addMessage("assistant", `Could not send the screen question: ${error.message}`);
    setScreenVisionStatus(`Could not send the screen question: ${error.message}`);
  }
}

function enqueueCommand(command, spoken = true, originalTranscript = command) {
  if (isStopScreenObservationPhrase(command)) {
    return (async () => {
      addMessage("user", originalTranscript || command);
      try {
        const status = await window.lisa.stopScreenObservation();
        applyScreenObservationStatus(status);
        addMessage("assistant", status?.detail || "Screen observation stopped.");
      } catch (error) {
        addMessage("assistant", `Could not stop screen observation: ${error.message}`);
      }
    })();
  }
  if (!spoken && screenSharingActive && !screenSharingPaused && isScreenReferencePrompt(command)) {
    return sendScreenAwareQuestion(command, originalTranscript);
  }
  return executeCommand(command, spoken, originalTranscript);
}

async function handleTranscript(transcript, captureOptions = {}) {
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
  if (isStopScreenObservationPhrase(command || safeTranscript)) {
    await stopScreenObservationFromUI();
    updatePipelineDiagnostic("wakeWord", "screen observation stopped by voice command");
    return true;
  }
  if (clapWakeActive) {
    await mediaStatusPromise;
  }
  const mediaWakeRequired = activeMediaState.playing;
  const clapWakeRequired = doubleClapWakeRequired();
  const wakeActivated = clapWakeActive || (!clapWakeRequired && wake.activated);
  if (mediaWakeRequired && !wakeActivated && !appVoiceDictationActive) {
    updatePipelineDiagnostic("wakeWord", "media is playing; double-clap required before a voice command");
    return false;
  }
  if (voiceCore.isStandbyPhrase(command || safeTranscript)) {
    if (clapWakeRequired && !wakeActivated && !appVoiceDictationActive) {
      return false;
    }
    await stopAppVoiceDictation(false);
    enterDoubleClapStandby();
    return true;
  }
  if (isPausePhrase(command || safeTranscript)) {
    void interruptCurrentSpeech();
    await stopAppVoiceDictation(false);
    await window.lisa.setVoiceControl("pause");
    void restoreMediaAfterVoice();
    updatePipelineDiagnostic("wakeWord", "pause phrase recognized");
    return true;
  }
  if (isImmediateStopPhrase(command)) {
    void interruptCurrentSpeech();
    await stopAppVoiceDictation(false);
    await triggerEmergencyStop(preservedTranscript);
    void restoreMediaAfterVoice();
    return true;
  }
  const desktopIntent = voiceCore.parseDesktopTextIntent(command);
  if (appVoiceDictationActive) {
    if (captureOptions.appDictationCapture &&
        (!appVoiceDictationActive || captureOptions.appDictationGenerationAtCapture !== appVoiceDictationGeneration)) {
      return true;
    }
    if (desktopIntent?.kind === "stop_dictation") {
      await stopAppVoiceDictation();
      addMessage("user", preservedTranscript);
      addMessage("assistant", "App dictation stopped.");
      return true;
    }
    if (!appVoiceDictationWindow) {
      updateAppDictationStatus("Waiting for the target application. No text was typed.");
      return true;
    }
    if (desktopIntent?.kind === "desktop_action") {
      await runDesktopTextIntent(desktopIntent, preservedTranscript);
      return true;
    }
    if (desktopIntent?.kind === "start_dictation") {
      return true;
    }
    await typeAppDictationTranscript(preservedTranscript, captureOptions.appDictationGenerationAtCapture ?? appVoiceDictationGeneration);
    return true;
  }
  if (!voiceCore.shouldAcceptHandsFreeCommand(command, wakeActivated, {
    requireWakeTrigger: clapWakeRequired,
    communicationMode: voiceSettings?.communicationMode || "one-way",
  })) {
    const reason = clapWakeRequired && !wakeActivated
      ? "double clap required"
      : "ignored non-command ambient speech";
    updatePipelineDiagnostic("wakeWord", `${reason}: ${command}`);
    if (commandBadge) {
      commandBadge.textContent = clapWakeRequired && !wakeActivated
        ? `Double-clap to wake: "${command}"`
        : `Ignored chatter: "${command.slice(0, 36)}"`;
      commandBadge.classList.remove("is-detected");
    }
    return false;
  }
  if (desktopIntent) {
    await runDesktopTextIntent(desktopIntent, preservedTranscript);
    return true;
  }
  updatePipelineDiagnostic(
    "wakeWord",
    clapWakeRequired
      ? "awake; command detected; session remains active until Bye"
      : wakeActivated ? "wake phrase detected; command detected" : "command detected",
  );
  if (commandBadge) {
    commandBadge.textContent = `Command: ${command.slice(0, 48)}`;
    commandBadge.classList.add("is-detected");
  }
  if (liveTranscriptEl) {
    liveTranscriptEl.textContent = `I heard “${command}”. Command accepted; executing…`;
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
    const result = await window.lisa.getIntegrations();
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
    if (task.status === "queued" || task.status === "running" || task.status === "waiting_for_approval") {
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
    const response = await window.lisa.getTasks();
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
      setVoiceState("Working in background", "LISA is running a background task.");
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
  if (notificationPollPending || typeof window.lisa.getNotifications !== "function") {
    return;
  }
  notificationPollPending = true;
  try {
    const response = await window.lisa.getNotifications();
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
  const executionKey = voiceCore.normalizeSpeechText(trimmed);
  if (executionKey && commandExecutionKeys.has(executionKey)) {
    updatePipelineDiagnostic("command", "duplicate command suppressed while the same action is running");
    return;
  }
  if (executionKey) commandExecutionKeys.add(executionKey);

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
    const result = await window.lisa.executeCommand(trimmed, true, { spoken });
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
    if (spoken && liveTranscriptEl) {
      liveTranscriptEl.textContent = `Command completed: ${reply}`;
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
      await speak(reply, { conversational: voiceCore.isConversationalPrompt(trimmed) });
    }
  } catch (error) {
    updatePipelineDiagnostic("ai", "request failed; see backend error");
    if (!pipelineDiagnostics.backend.includes("responded successfully")) {
      reportVoiceError("backend", error);
    }
    discardAssistantStream();
    addMessage("assistant", error.message);
    if (spoken && liveTranscriptEl) {
      liveTranscriptEl.textContent = `Command failed: ${error.message}`;
    }
    document.body.dataset.execState = "failed";
    setVoiceState("Error", error.message);
  } finally {
    if (executionKey) commandExecutionKeys.delete(executionKey);
    awaitingBackend = false;
    activeExecutions = Math.max(0, activeExecutions - 1);
    processing = activeExecutions > 0;
    activeCommandStartedAt = 0;
    updateTaskCountersDisplay();
    if (activeExecutions === 0) {
      void restoreMediaAfterVoice();
    }
    tryActivatePendingGemini();
    if (listening && voiceState !== "Error") {
      setVoiceState(activeExecutions > 0 ? "Executing" : "Listening");
    }
  }
}

microphoneButton.addEventListener("click", async () => {
  if (!voiceSettings) {
    return;
  }
  const shouldRetry = voiceState === "Error" && !listening && !captureStartPromise && !muted;
  const shouldUnmute = muted;
  const shouldResume = !voiceSettings.listeningEnabled || shouldRetry;
  if (shouldUnmute || shouldResume) {
    captureRetryCount = 0;
    try {
      if (shouldUnmute) {
        await window.lisa.setVoiceControl("unmute");
      }
      if (shouldResume) {
        await window.lisa.setVoiceControl("resume");
      }
    } catch (error) {
      setVoiceState("Error", error.message);
    }
    return;
  }
  await window.lisa.setVoiceControl("pause")
    .catch((error) => setVoiceState("Error", error.message));
});

dictationButton.addEventListener("click", () => {
  const action = manualDictation
    ? finishManualDictation()
    : startManualDictation();
  void action.catch((error) => {
    reportVoiceError("transcription", error);
  });
});

appDictationButton?.addEventListener("click", () => {
  const operation = appVoiceDictationActive
    ? stopAppVoiceDictation()
    : startAppVoiceDictation();
  void operation.catch((error) => {
    updateAppDictationStatus(`App dictation could not start: ${error.message}`);
    addMessage("assistant", `App dictation could not start: ${error.message}`);
  });
});

muteButton.addEventListener("click", () => {
  void window.lisa.setVoiceControl(muted ? "unmute" : "mute")
    .catch((error) => setVoiceState("Error", error.message));
});

stopAllButton?.addEventListener("click", () => {
  void triggerEmergencyStop("Emergency Stop");
});

window.lisa.onVoiceAction((action) => {
  if (action?.type === "start-app-dictation") {
    void startAppVoiceDictation().catch((error) => {
      updateAppDictationStatus(`App dictation could not start: ${error.message}`);
      addMessage("assistant", `App dictation could not start: ${error.message}`);
    });
    return;
  }
  if (action?.type === "stop-app-dictation") {
    void stopAppVoiceDictation();
    return;
  }
  if (!voiceSettings) {
    return;
  }
  if (action === "resume") {
    captureRetryCount = 0;
    voiceSettings.listeningEnabled = true;
    void startCapture();
  } else if (action === "pause") {
    captureRetryCount = 0;
    voiceSettings.listeningEnabled = false;
    void stopCapture("Sleep", "Listening is paused.");
  } else if (action === "mute") {
    captureRetryCount = 0;
    muted = true;
    voiceSettings.muted = true;
    void stopCapture("Sleep", "Microphone is muted.");
  } else if (action === "unmute") {
    captureRetryCount = 0;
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
    await window.lisa.clearConversation();
    conversation.replaceChildren();
    const emptyState = document.createElement("p");
    emptyState.className = "empty-state";
    emptyState.textContent = "Your recent commands and LISA responses will appear here.";
    conversation.append(emptyState);
  } catch (error) {
    setStatus(`Could not clear conversation: ${error.message}`);
  }
});

document.querySelector("#workspace-button").addEventListener("click", async () => {
  try {
    const selected = await window.lisa.chooseWorkspace();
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
transcriptionVocabularyInput.addEventListener("change", () => {
  void persistVoiceSetting("transcriptionVocabulary", transcriptionVocabularyInput.value)
    .catch(() => renderVoiceSettings());
});
for (const [input, key] of [
  [voicePreRollInput, "preRollMs"],
  [voicePostRollInput, "postRollMs"],
]) {
  input.addEventListener("change", () => {
    void persistVoiceSetting(key, Number(input.value)).then(() => {
      if (segmenter) {
        segmenter.preRollSamples = Math.floor(segmenter.sampleRate * voiceSettings.preRollMs / 1000);
        segmenter.silenceSamples = Math.floor(segmenter.sampleRate * voiceSettings.postRollMs / 1000);
        renderPipelineDiagnostics();
      }
    }).catch(() => renderVoiceSettings());
  });
}
communicationModePicker?.addEventListener("change", () => {
  void persistVoiceSetting("communicationMode", communicationModePicker.value).then(() => {
    renderVoiceSettings();
  }).catch(() => {
    renderVoiceSettings();
  });
});
voiceEnginePicker?.addEventListener("change", () => {
  void persistVoiceSetting("voiceEngine", voiceEnginePicker.value).then(() => {
    geminiBroken = false;
    geminiFailures = 0;
    renderVoiceSettings();
    if (listening) {
      void (async () => {
        await stopCapture("Sleep", "");
        await startCapture();
      })();
    }
  }).catch(() => {
    renderVoiceSettings();
  });
});
for (const [selector, key] of [
  ["#require-clap-wake", "requireClapWake"],
  ["#duck-audio-enabled", "duckAudioOnVoice"],
  ["#proactive-enabled", "proactiveSuggestionsEnabled"],
  ["#dnd-enabled", "doNotDisturb"],
  ["#task-announcements", "announceTaskCompletions"],
  ["#reminder-announcements", "announceReminders"],
  ["#message-announcements", "announceMessages"],
]) {
  document.querySelector(selector).addEventListener("change", (event) => {
    const enabled = event.currentTarget.checked;
    void persistVoiceSetting(key, enabled).then(() => {
      if (key === "requireClapWake") {
        clearDoubleClapWake();
        if (listening) {
          const awake = isWakeSessionActive();
          document.body.classList.toggle("is-awake", awake);
          setVoiceState(
            "Listening",
            awake
              ? "Awake — speak commands without repeating a wake phrase. Say Bye to return to standby."
              : "Standby — double-clap to wake LISA.",
          );
        }
        updatePipelineDiagnostic(
          "wakeWord",
          enabled ? "waiting for a double clap" : "continuous listening enabled; say Bye for clap-gated standby",
        );
      }
    }).catch(() => {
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
function runManualDiagnosticAction(button, action) {
  if (!button || button.disabled) return;
  button.disabled = true;
  void Promise.resolve().then(action).catch((error) => {
    manualDiagnosticOutput.textContent = `Diagnostic failed: ${error.message}`;
  }).finally(() => {
    button.disabled = false;
  });
}
testMicrophoneButton?.addEventListener("click", () => {
  runManualDiagnosticAction(testMicrophoneButton, runMicrophoneDiagnostic);
});
recordFiveSecondsButton?.addEventListener("click", () => {
  runManualDiagnosticAction(recordFiveSecondsButton, recordDiagnosticAudio);
});
playRecordingButton?.addEventListener("click", () => {
  runManualDiagnosticAction(playRecordingButton, playDiagnosticRecording);
});
transcribeRecordingButton?.addEventListener("click", () => {
  runManualDiagnosticAction(transcribeRecordingButton, () => transcribeDiagnosticAudio());
});
testGeminiButton?.addEventListener("click", () => {
  runManualDiagnosticAction(testGeminiButton, testGeminiConnection);
});
testGeminiAudioButton?.addEventListener("click", () => {
  runManualDiagnosticAction(testGeminiAudioButton, testGeminiAudioTransport);
});
testSpeakerButton?.addEventListener("click", () => {
  runManualDiagnosticAction(testSpeakerButton, testSpeakerOutput);
});
testVoicePipelineButton?.addEventListener("click", () => {
  runManualDiagnosticAction(testVoicePipelineButton, testCompleteVoicePipeline);
});
exportVoiceDiagnosticsButton?.addEventListener("click", () => {
  runManualDiagnosticAction(exportVoiceDiagnosticsButton, exportSanitizedVoiceDiagnostics);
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

const modeToggle = document.querySelector("#mode-toggle");
let compactMode = false;
modeToggle?.addEventListener("click", async () => {
  compactMode = !compactMode;
  modeToggle.textContent = compactMode ? "Fullscreen mode" : "Compact mode";
  document.body.classList.toggle("ui-compact", compactMode);
  try {
    await window.lisa.setWindowMode?.(compactMode ? "compact" : "fullscreen");
  } catch (error) {
    setStatus(`Could not change window mode: ${error.message}`);
  }
});

function installScreenGuidanceControls() {
  const panel = document.querySelector(".screen-vision-panel");
  if (!panel || document.querySelector("#screen-guidance-target")) return;
  const controls = document.createElement("div");
  controls.className = "screen-guidance-controls";
  const label = document.createElement("label");
  label.htmlFor = "screen-guidance-target";
  label.textContent = "Highlight a visible control";
  const input = document.createElement("input");
  input.id = "screen-guidance-target";
  input.type = "text";
  input.autocomplete = "off";
  input.placeholder = "e.g. Save button or Settings";
  const highlight = document.createElement("button");
  highlight.type = "button";
  highlight.className = "workspace-button";
  highlight.textContent = "Highlight";
  const clear = document.createElement("button");
  clear.type = "button";
  clear.className = "workspace-button";
  clear.textContent = "Clear highlights";
  const hint = document.createElement("p");
  hint.className = "screen-guidance-hint";
  hint.textContent = "Ask in Console or by voice: “What is showing on my screen?”, “What should I do next?”, or “Explain this error.” LISA gives guidance without clicking. Highlights use current UI Automation bounds, ignore mouse input, and clear after 12 seconds.";
  controls.append(label, input, highlight, clear, hint);
  const observationControls = panel.querySelector(".screen-vision-controls");
  if (observationControls) observationControls.after(controls);
  else panel.prepend(controls);
  highlight.addEventListener("click", () => {
    const target = input.value.trim();
    if (!target) {
      setScreenVisionStatus("Enter the accessible name of a visible button, field, or control.");
      input.focus();
      return;
    }
    void enqueueCommand(`highlight ${JSON.stringify(target)}`, false, `Highlight ${target}`);
  });
  clear.addEventListener("click", () => void enqueueCommand("clear highlights", false));
}

installScreenGuidanceControls();
window.lisa.onScreenGuidanceContext?.((context) => {
  renderScreenObservationContext({
    sourceLabel: context?.window || "Active window",
    windowTitle: context?.window || "Active window",
    elements: Array.isArray(context?.elements) ? context.elements : [],
    visibleText: "",
    updatedAt: new Date().toISOString(),
  });
  if (Number.isFinite(context?.latencyMs)) {
    setScreenVisionStatus(`Screen guidance context refreshed locally in ${context.latencyMs} ms.`);
  }
});

window.lisa.onGeminiEvent?.(handleGeminiEvent);
window.lisa.onScreenObservationStatus?.(applyScreenObservationStatus);
window.lisa.onScreenSharingPreview?.((preview = {}) => {
  if (!screenSharingPreview) return;
  if (!preview.active || typeof preview.imageData !== "string") {
    screenSharingPreview.removeAttribute("src");
    screenSharingPreview.hidden = true;
    return;
  }
  screenSharingPreview.src = preview.imageData;
  screenSharingPreview.alt = `Current shared screen preview from ${preview.sourceLabel || "the selected source"}`;
  screenSharingPreview.hidden = false;
  if (screenSharingStatus) screenSharingStatus.textContent = `Current local preview: ${preview.sourceLabel || "the selected source"}; captured ${new Date(preview.capturedAt || Date.now()).toLocaleTimeString()}.`;
});
void window.lisa.getScreenObservationStatus?.()
  .then((status) => applyScreenObservationStatus(status))
  .catch(() => {});
void window.lisa.getAttachments?.()
  .then((items) => renderSharedAttachments(items))
  .catch((error) => { if (attachmentStatus) attachmentStatus.textContent = `Could not load session attachments: ${error.message}`; });
window.lisa.onAttachmentStatus?.((update) => setAttachmentProgress(update.processId, update));

screenRefreshButton?.addEventListener("click", () => void refreshScreenSources());
screenSourcePicker?.addEventListener("change", () => {
  screenCaptureButton.disabled = screenObservationState === "running" || !screenSourcePicker.value;
});
screenSharingTarget?.addEventListener("change", () => {
  if (screenSharingSource) screenSharingSource.disabled = screenSharingTarget.value !== "selected" && !screenSharingActive;
});
screenSharingSource?.addEventListener("change", () => {
  if (screenSharingTarget?.value === "selected" && !screenSharingSource.value) {
    screenSharingStatus.textContent = "Choose a window or display before starting or switching the share.";
  }
});
attachmentAddButton?.addEventListener("click", () => void chooseSharedFiles());
attachmentPasteButton?.addEventListener("click", () => void pasteClipboardImage());
attachmentClearButton?.addEventListener("click", async () => {
  try {
    const result = await window.lisa.clearAttachments();
    sharedAttachments.clear();
    activeAttachmentId = "";
    if (attachmentAnswer) { attachmentAnswer.textContent = ""; attachmentAnswer.hidden = true; }
    if (attachmentDocumentPreview) attachmentDocumentPreview.hidden = true;
    for (const [id, item] of attachmentProcessing) {
      if (item.reader?.readyState === FileReader.LOADING) item.reader.abort();
      if (item.processId) void window.lisa.cancelAttachmentProcessing(item.processId);
      attachmentProcessing.delete(id);
    }
    renderSharedAttachments(result.attachments);
    attachmentStatus.textContent = result.indexesCleared
      ? "Shared file context and persistent local document indexes cleared."
      : "Shared file context cleared from session memory, but the persistent local index could not be cleared.";
  } catch (error) {
    attachmentStatus.textContent = `Could not clear shared context: ${error.message}`;
  }
});
attachmentDropzone?.addEventListener("dragover", (event) => {
  event.preventDefault();
  attachmentDropzone.classList.add("is-dragging");
});
attachmentDropzone?.addEventListener("dragleave", () => attachmentDropzone.classList.remove("is-dragging"));
attachmentDropzone?.addEventListener("drop", (event) => {
  event.preventDefault();
  attachmentDropzone.classList.remove("is-dragging");
  const files = [...(event.dataTransfer?.files || [])].slice(0, 12);
  if (!files.length) return;
  if (attachmentStatus) attachmentStatus.textContent = `Reading ${files.length} dropped file(s) locally…`;
  void Promise.all(files.map(attachLocalFile));
});
attachmentDropzone?.addEventListener("paste", (event) => {
  const imageFile = [...(event.clipboardData?.items || [])]
    .find((item) => item.kind === "file" && item.type.startsWith("image/"))?.getAsFile();
  if (!imageFile) return;
  event.preventDefault();
  void attachLocalFile(new File([imageFile], `clipboard-${Date.now()}.png`, { type: "image/png" }));
});
attachmentList?.addEventListener("click", async (event) => {
  const remove = event.target.closest("[data-remove-attachment]");
  if (remove) {
    try {
      const result = await window.lisa.removeAttachment(remove.dataset.removeAttachment);
      activeAttachmentId = activeAttachmentId === remove.dataset.removeAttachment ? "" : activeAttachmentId;
      renderSharedAttachments(result.attachments);
      if (attachmentStatus) attachmentStatus.textContent = result.indexRemoved
        ? "Attachment and its local index removed."
        : "Attachment removed from session memory, but its persistent local index could not be cleared.";
    } catch (error) {
      if (attachmentStatus) attachmentStatus.textContent = `Could not remove file: ${error.message}`;
    }
    return;
  }
  const cancel = event.target.closest("[data-cancel-attachment]");
  if (cancel) await cancelAttachment(cancel.dataset.cancelAttachment);
  const process = event.target.closest("[data-process-attachment]");
  if (process) await processAttachment(process.dataset.processAttachment);
  const index = event.target.closest("[data-index-attachment]");
  if (index) await indexAttachment(index.dataset.indexAttachment);
});
attachmentActiveSelect?.addEventListener("change", () => {
  activeAttachmentId = attachmentActiveSelect.value;
  if (attachmentAnswer) { attachmentAnswer.textContent = ""; attachmentAnswer.hidden = true; }
  void window.lisa.setActiveDocument(activeAttachmentId).catch(() => {});
  renderSharedAttachments();
  if (attachmentStatus) {
    const active = sharedAttachments.get(activeAttachmentId);
    attachmentStatus.textContent = active
      ? `${active.name} selected as the active document. It remains local and unprocessed.`
      : "No active document selected.";
  }
  void showAttachmentDocument(activeAttachmentId);
});
attachmentQuestionButton?.addEventListener("click", () => void askAboutActiveDocument());
attachmentVisualButton?.addEventListener("click", () => void analyzeSelectedDocumentImage());
screenCaptureButton?.addEventListener("click", () => void captureScreenPreview());
screenCaptureActiveButton?.addEventListener("click", () => void captureScreenPreview(true));
screenReadTextButton?.addEventListener("click", () => void readScreenTextLocally());
screenShareButton?.addEventListener("click", () => void shareCurrentScreenCapture());
screenClearButton?.addEventListener("click", () => {
  void clearCurrentScreenCapture().then(() => setScreenVisionStatus("Preview cleared from memory."));
});
screenObservationStartButton?.addEventListener("click", () => void startScreenObservationFromUI());
screenObservationStopButton?.addEventListener("click", () => void stopScreenObservationFromUI());
screenSharingStartButton?.addEventListener("click", () => void startScreenSharingFromUI());
screenSharingSwitchButton?.addEventListener("click", () => void switchScreenSharingFromUI());
screenSharingPauseButton?.addEventListener("click", () => void pauseScreenSharingFromUI());
screenSharingResumeButton?.addEventListener("click", () => void resumeScreenSharingFromUI());
screenSharingStopButton?.addEventListener("click", () => void stopScreenObservationFromUI());
screenObservationClearButton?.addEventListener("click", async () => {
  try {
    const status = await window.lisa.clearScreenObservationContext();
    applyScreenObservationStatus(status);
    setScreenVisionStatus("Local screen context cleared.");
  } catch (error) {
    setScreenVisionStatus(`Could not clear local screen context: ${error.message}`);
  }
});

window.lisa.onVoiceState((update) => {
  if (update?.state && update.state !== voiceState) {
    voiceState = update.state;
    statusText.textContent = update.state;
    updateMicrophoneButtons();
    if (update.detail) {
      voiceDetail.textContent = update.detail;
    }
  }
});

window.lisa.onTaskEvent?.((task) => {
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

window.lisa.onAssistantDelta((update) => {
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
    voiceSettings = await window.lisa.getVoiceSettings();
    muted = voiceSettings.muted;
    updateShrutiDiagnostics();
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
  window.lisa.getWorkspace().then((workspace) => {
    workspacePath.textContent = workspace;
  }).catch((error) => {
    setStatus(`Could not load workspace: ${error.message}`);
  });
  void loadIntegrations();
  void refreshScreenSources();
  await pollBackgroundTasks();
  taskPollTimer = window.setInterval(() => {
    void pollBackgroundTasks();
  }, 15000);
  void pollDesktopNotifications();
  window.setInterval(() => {
    void pollDesktopNotifications();
  }, 20000);
  void refreshMediaSession();
  void refreshAIStatus();
  window.setInterval(() => void refreshAIStatus(), 30000);
  window.setInterval(() => {
    if (listening && !muted && activeExecutions === 0) {
      void refreshMediaSession();
    }
  }, 5000);
}

if (navigator.mediaDevices?.addEventListener) {
  navigator.mediaDevices.addEventListener("devicechange", () => {
    void Promise.all([refreshMicrophoneDevices(), navigator.mediaDevices.enumerateDevices()]).then(([, devices]) => {
      const selected = voiceSettings?.microphoneDeviceId;
      if (listening && selected && !devices.some((device) => device.kind === "audioinput" && device.deviceId === selected)) {
        void stopCapture("Listening", "Selected microphone disappeared; switching to the system default.");
        scheduleCaptureRecovery({ deviceUnavailable: true });
      }
    }).catch((error) => {
      setVoiceState("Error", `Could not refresh microphone devices: ${error.message}`);
    });
  });
}

void initializeDesktop();
