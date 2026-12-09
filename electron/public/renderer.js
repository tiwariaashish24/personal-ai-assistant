const voiceCore = window.LisaVoiceCore;
const microphoneButton = document.querySelector("#microphone-button");
const microphoneLabel = document.querySelector("#microphone-label");
const muteButton = document.querySelector("#mute-button");
const dictationButton = document.querySelector("#dictation-button");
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
let commandExecutionKeys = new Set();
let manualDictation = false;
let dictationFinalizing = false;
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
let geminiResampler;
let geminiPcmPending = [];
let geminiPcmPendingCount = 0;
let geminiPlaybackContext;
let geminiPlaybackSources = new Set();
let geminiPlaybackNextTime = 0;
let geminiDrainTimer;
let geminiFailures = 0;
let geminiBroken = false;
let geminiRetryTimer;
let geminiRetryDelay = 5000;
const DICTATION_CHUNK_MS = 24_000;
const DICTATION_OVERLAP_MS = 1_500;
const DICTATION_PREVIEW_WINDOW_MS = 8_000;
const DICTATION_PREVIEW_INTERVAL_MS = 6_000;
const MAX_DICTATION_MS = 15 * 60_000;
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
  return voiceSettings?.requireClapWake !== false ||
    standbyRequiresClap ||
    activeMediaState.playing;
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
  try {
    await window.lisa.speak(spokenText, options);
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
    } else if (window.lisa?.interruptSpeech) {
      await window.lisa.interruptSpeech();
    }
  } catch {
    // Ignore interrupt error when speech has already completed.
  } finally {
    speaking = false;
    speechEndedAt = Date.now();
    postSpeechCooldownUntil = speechEndedAt + 350;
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
  microphoneButton.disabled = !voiceSettings;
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
    `Shruti inference: ${format(latencyMetrics.decoderMs)}`,
    `Speech transcription: ${format(latencyMetrics.transcriptionMs)}`,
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
  const engine = voiceSettings?.voiceEngine || "auto";
  if (engine === "online") return true;
  if (engine === "offline" || geminiBroken) {
    return false;
  }
  return engine === "auto" && voiceSettings?.gemini?.configured === true;
}

function scheduleGeminiRetry() {
  if (geminiRetryTimer || voiceSettings?.voiceEngine !== "auto" || !voiceSettings?.gemini?.configured) return;
  const delay = geminiRetryDelay;
  geminiRetryDelay = Math.min(geminiRetryDelay * 3, 60000);
  debugVoice("PROVIDER", `Gemini Live reconnect scheduled in ${Math.round(delay / 1000)} seconds`);
  geminiRetryTimer = window.setTimeout(async () => {
    geminiRetryTimer = undefined;
    if (muted || !voiceSettings?.listeningEnabled || voiceSettings?.voiceEngine !== "auto") return;
    geminiBroken = false;
    geminiFailures = 0;
    if (listening) await stopCapture("Sleep", "Switching back to Gemini Live.");
    await startCapture();
  }, delay);
}

function resetGeminiStreamState() {
  geminiLive = false;
  geminiResampler = undefined;
  geminiPcmPending = [];
  geminiPcmPendingCount = 0;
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
  window.lisa.geminiAudio(voiceCore.encodePcm16(merged));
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
    case "user-transcript": {
      const text = voiceCore.sanitizeTranscript(event.text);
      if (!text) {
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
    default:
      break;
  }
}

async function handleGeminiFailure(message) {
  geminiLive = false;
  resetGeminiStreamState();
  geminiFailures += 1;
  geminiBroken = geminiFailures >= 2;
  updatePipelineDiagnostic("gemini", `session failed: ${message}`);
  debugVoice("PROVIDER", `Gemini Live disconnected: ${message}`);
  flushGeminiPlayback();
  const wasListening = listening;
  if (wasListening) {
    await stopCapture("Sleep", "");
  }
  if (voiceSettings?.voiceEngine === "online") {
    setVoiceState("Error", `Gemini Live unavailable: ${message}`);
    return;
  }
  if (voiceSettings?.listeningEnabled && !muted) {
    if (geminiBroken && !voiceSettings?.runtime?.available) {
      setVoiceState("Offline", "Gemini Live failed and Shruti offline is unavailable.");
      return;
    }
    await startCapture();
    scheduleGeminiRetry();
  } else if (!wasListening) {
    setVoiceState("Sleep", `Gemini Live unavailable: ${message}`);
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
        `access granted: ${inputName}${inputSampleRate ? ` (${inputSampleRate} Hz)` : ""}; EC=${inputSettings.echoCancellation ?? "unknown"}, NS=${inputSettings.noiseSuppression ?? "unknown"}, AGC=${inputSettings.autoGainControl ?? "unknown"}`,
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
      if (preferGemini) {
        updatePipelineDiagnostic("gemini", "connecting to Gemini Live…");
        try {
          const session = await window.lisa.geminiStart();
          if (generation !== captureGeneration || muted || !voiceSettings?.listeningEnabled) {
            await window.lisa.geminiStop().catch(() => { });
            await stopCapture("Sleep", muted ? "Microphone is muted." : "Listening is paused.");
            return;
          }
          if (!session?.ok) {
            throw new Error(session?.message || "Gemini Live is unavailable.");
          }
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
          updatePipelineDiagnostic("gemini", `live session ready (${session.model || "gemini-live"})`);
          debugVoice("PROVIDER", `Gemini Live connected (${session.model || "configured model"})`);
        } catch (error) {
          geminiLive = false;
          geminiFailures += 1;
          geminiBroken = geminiFailures >= 2;
          updatePipelineDiagnostic("gemini", `connect failed: ${error.message}; using Shruti offline`);
          debugVoice("PROVIDER", `Gemini Live failed: ${error.message}; selecting Shruti offline`);
          if (voiceSettings?.voiceEngine === "online" || !shrutiReady) {
            throw error;
          }
          scheduleGeminiRetry();
        }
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
        if (speaking || voiceState === "Speaking") {
          if (!bargeInRequested && bargeInDetector?.push(input)) {
            bargeInRequested = true;
            void interruptCurrentSpeech().catch((error) => {
              reportVoiceError("speech", new Error(`Could not interrupt speech: ${error.message}`));
            });
          }
          if (geminiLive && bargeInRequested) streamGeminiAudio(input);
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
        const clapWakeRequired = doubleClapWakeRequired();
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
        bargeInDetector?.reset();
        bargeInRequested = false;
        if (Date.now() < postSpeechCooldownUntil) {
          segmenter.reset();
          document.body.classList.remove("is-user-speaking");
          return;
        }
        if (geminiLive) {
          streamGeminiAudio(input);
          return;
        }
        const segmentWasActive = segmenter.active;
        const utterance = segmenter.push(input);
        if (!segmentWasActive && segmenter.active) {
          segmentCapturedNearAssistantSpeech = speaking || voiceState === "Speaking" ||
            (speechEndedAt > 0 && now - speechEndedAt < 3000);
          void duckMediaForVoice();
          debugVoice("VAD", `Speech detected at RMS ${segmenter.threshold.toFixed(4)}`);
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
      setVoiceState(
        "Listening",
        isWakeSessionActive()
          ? "Awake — speak commands without repeating a wake phrase. Say Bye to return to standby."
          : "Listening for two claps to wake.",
      );
    } catch (error) {
      failed = true;
      window.clearTimeout(frameTimeout);
      await stopCapture("Error", `Could not start voice capture: ${error.message}`);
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

async function triggerEmergencyStop(reasonText = "stop") {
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
  const processUtterance = async () => {
    if (!listening) {
      return;
    }
    let failed = false;
    const durationSeconds = samples.length / sampleRate;
    latencyMetrics.recordingMs = durationSeconds * 1000;
    updatePipelineDiagnostic("transcription", `encoding ${durationSeconds.toFixed(2)} second utterance`);
    const preprocessingStartedAt = Date.now();
    try {
      const mono16k = voiceCore.resampleTo16k(samples, sampleRate);
      const prepared = voiceCore.prepareSpeechAudio(
        mono16k,
        voiceCore.TARGET_SAMPLE_RATE,
        { amplifyQuiet: true },
      );
      const wav = voiceCore.encodeWav(prepared, voiceCore.TARGET_SAMPLE_RATE);
      latencyMetrics.preprocessingMs = Date.now() - preprocessingStartedAt;
      updatePipelineDiagnostic(
        "shruti",
        `${sampleRate} Hz → 16000 Hz; ${wav.byteLength} byte WAV`,
      );
      updatePipelineDiagnostic("transcription", "transcribing offline with Shruti");
      const requestStartedAt = Date.now();
      const result = await window.lisa.transcribeAudio(wav, transcriptionLanguage());
      const transcript = typeof result === "string" ? result : result?.text || "";
      latencyMetrics.transcriptionMs = result?.totalMs ?? Date.now() - requestStartedAt;
      latencyMetrics.decoderMs = Number.isFinite(result?.decodeMs) ? result.decodeMs : null;
      renderLatencyMetrics();
      debugVoice("SHRUTI FINAL", transcript || "(empty transcript)");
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
        updatePipelineDiagnostic("wakeWord", "transcript rejected as empty, invalid, or hallucinated");
        if (activeExecutions === 0) {
          restoreMediaUnlessAwaitingCommand();
        }
        return;
      }
      if ((segmentCapturedNearAssistantSpeech || Date.now() - speechEndedAt < 3000) &&
        voiceCore.resemblesEcho(transcript, lastSpokenText)) {
        updatePipelineDiagnostic("wakeWord", "self-speech echo rejected");
        if (activeExecutions === 0) {
          restoreMediaUnlessAwaitingCommand();
        }
        return;
      }
      if (voiceCore.resemblesPlayingMedia(transcript, activeMediaState.session)) {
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
        updatePipelineDiagnostic("transcription", "duplicate transcript suppressed");
        if (activeExecutions === 0) {
          restoreMediaUnlessAwaitingCommand();
        }
        return;
      }
      if (await handleTranscript(transcript)) {
        lastAcceptedTranscript = transcript;
        lastAcceptedTranscriptAt = now;
      } else if (activeExecutions === 0) {
        restoreMediaUnlessAwaitingCommand();
      }
    } catch (error) {
      failed = true;
      reportVoiceError("transcription", error);
    } finally {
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
  if (clapWakeActive) {
    await mediaStatusPromise;
  }
  const mediaWakeRequired = activeMediaState.playing;
  const clapWakeRequired = doubleClapWakeRequired();
  const wakeActivated = clapWakeActive || (!clapWakeRequired && wake.activated);
  if (mediaWakeRequired && !wakeActivated) {
    updatePipelineDiagnostic("wakeWord", "media is playing; double-clap required before a voice command");
    return false;
  }
  if (voiceCore.isStandbyPhrase(command || safeTranscript)) {
    if (clapWakeRequired && !wakeActivated) {
      return false;
    }
    enterDoubleClapStandby();
    return true;
  }
  if (isPausePhrase(command || safeTranscript)) {
    void interruptCurrentSpeech();
    await window.lisa.setVoiceControl("pause");
    void restoreMediaAfterVoice();
    updatePipelineDiagnostic("wakeWord", "pause phrase recognized");
    return true;
  }
  if (isImmediateStopPhrase(command)) {
    void interruptCurrentSpeech();
    await triggerEmergencyStop(preservedTranscript);
    void restoreMediaAfterVoice();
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
      void speak(reply, { conversational: voiceCore.isConversationalPrompt(trimmed) });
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

muteButton.addEventListener("click", () => {
  void window.lisa.setVoiceControl(muted ? "unmute" : "mute")
    .catch((error) => setVoiceState("Error", error.message));
});

stopAllButton?.addEventListener("click", () => {
  void triggerEmergencyStop("Emergency Stop");
});

window.lisa.onVoiceAction((action) => {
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

window.lisa.onGeminiEvent?.(handleGeminiEvent);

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
