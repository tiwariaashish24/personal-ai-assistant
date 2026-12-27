(function attachVoiceCore(root, factory) {
  const voiceCore = factory();
  if (typeof module !== "undefined" && module.exports) {
    module.exports = voiceCore;
  } else {
    root.LisaVoiceCore = voiceCore;
  }
})(globalThis, () => {
  const TARGET_SAMPLE_RATE = 16000;
  const VOICE_PREFERENCE_DEFAULTS = Object.freeze({
    startAtLogin: true,
    listeningEnabled: true,
    muted: false,
    // Keep command recognition active by default; clap-gated standby is opt-in.
    requireClapWake: false,
    communicationMode: "two-way",
    communicationModeExplicit: false,
    voiceEngine: "auto",
    duckAudioOnVoice: true,
    microphoneDeviceId: "",
    transcriptionVocabulary: "",
    preRollMs: 320,
    postRollMs: 450,
    proactiveSuggestionsEnabled: true,
    doNotDisturb: false,
    quietHoursStart: "22:00",
    quietHoursEnd: "08:00",
    proactiveCooldownMinutes: 30,
    lastSuggestionAt: 0,
    announceTaskCompletions: true,
    announceReminders: true,
    announceMessages: true,
    alwaysAllowDesktop: false,
    autoStartObservation: false,
    geminiScreenSharingAuthorized: false,
  });

  function normalizeSpeechText(value) {
    return sanitizeTranscript(value)
      .normalize("NFKC")
      .toLocaleLowerCase()
      .replace(/[.,!?،؛؟।]/g, " ")
      .replace(/\s+/g, " ")
      .trim();
  }

  function sanitizeTranscript(value) {
    return String(value || "")
      .normalize("NFKC")
      .replace(/[\u0000-\u001f\u007f-\u009f\u200b\u200e\u200f\u202a-\u202e\u2060\u2066-\u2069\ufeff]/gu, " ")
      .replace(/\s+/gu, " ")
      .trim();
  }

  function normalizeCommand(value) {
    return sanitizeTranscript(value);
  }

  function isStandbyPhrase(value) {
    return /^(?:bye|goodbye)(?:\s+lisa)?$/u.test(normalizeSpeechText(value));
  }

  function isValidTranscript(value) {
    const text = sanitizeTranscript(value);
    // Reject unrelated scripts that can appear when speech recognition guesses from noise.
    if (/[\u3040-\u30ff\u3400-\u9fff\uac00-\ud7af\u0400-\u04ff\u0600-\u06ff\u0e00-\u0e7f♪♫]/u.test(text)) {
      return false;
    }
    if (/^(?:\[[^\]]*\]|\([^)]*\)|\*[^*]*\*)+$/u.test(text)) {
      return false;
    }
    const words = text.match(/[\p{L}\p{N}]+/gu) || [];
    if (!text || text.length > 1000 || words.length === 0 || words.length > 100) {
      return false;
    }
    if (/^(?:thanks?\s+(?:for\s+watching|you\s+for\s+watching)|thank\s+you(?:\s+for\s+watching)?|please\s+subscribe|subtitles?\s+by|amara\.org|copyright|silence|music|applause|laughter|you|thanks|hmm+|uh+|um+|ah+|oh+)\.?$/iu.test(text)) {
      return false;
    }
    if (words.length === 1 && words[0].length <= 2 && !/^\d+$/u.test(words[0]) && !/^(?:hi|no|ok|go)$/iu.test(words[0])) {
      return false;
    }
    for (let size = 1; size <= Math.min(4, Math.floor(words.length / 3)); size += 1) {
      if (words.length % size !== 0 || words.length / size < 3) {
        continue;
      }
      const pattern = words.slice(0, size).join(" ").toLocaleLowerCase();
      if (Array.from({ length: words.length / size }, (_, index) =>
        words.slice(index * size, (index + 1) * size).join(" ").toLocaleLowerCase(),
      ).every((part) => part === pattern)) {
        return false;
      }
    }
    return true;
  }

  function isCompleteCommandTranscript(value) {
    const text = normalizeSpeechText(value);
    if (!text) {
      return false;
    }
    const incompleteExact = new Set([
      "open", "close", "launch", "start", "minimize", "maximize", "restore", "restart",
      "focus", "switch", "switch to", "navigate", "navigate to", "go to", "play",
      "search", "search for", "send", "send message", "send message to",
      "send whatsapp to", "type", "click", "press", "move", "move this file",
      "move this file to", "rename", "rename it", "rename it to", "set volume",
      "set volume to", "set brightness", "set brightness to", "kholo",
    ]);
    if (incompleteExact.has(text)) {
      return false;
    }
    const words = text.split(" ");
    if (words.length <= 5 && /^(?:to|in|on|for|with|saying|and|then|named)$/u.test(words[words.length - 1])) {
      return false;
    }
    return true;
  }

  function isDuplicateTranscript(value, previousValue, elapsedMs, windowMs = 2500) {
    const current = normalizeSpeechText(value);
    return Boolean(current && current === normalizeSpeechText(previousValue) &&
      Number.isFinite(elapsedMs) && elapsedMs >= 0 && elapsedMs < windowMs);
  }

  function mergeTranscriptChunks(previous, next, maximumOverlapWords = 12) {
    const left = sanitizeTranscript(previous).split(/\s+/u).filter(Boolean);
    const right = sanitizeTranscript(next).split(/\s+/u).filter(Boolean);
    if (left.length === 0) {
      return right.join(" ");
    }
    if (right.length === 0) {
      return left.join(" ");
    }
    const normalizeWord = (word) => word.replace(/[^\p{L}\p{M}\p{N}]/gu, "").toLocaleLowerCase();
    const maximum = Math.min(maximumOverlapWords, left.length, right.length);
    let overlap = 0;
    for (let size = maximum; size > 0; size -= 1) {
      const suffix = left.slice(-size).map(normalizeWord);
      const prefix = right.slice(0, size).map(normalizeWord);
      if (suffix.every((word, index) => word && word === prefix[index]) &&
        (size > 1 || suffix[0].length >= 5)) {
        overlap = size;
        break;
      }
    }
    return sanitizeTranscript([...left, ...right.slice(overlap)].join(" "));
  }

  function normalizeVoicePreferences(saved = {}) {
    const preferences = { ...VOICE_PREFERENCE_DEFAULTS };
    for (const key of ["startAtLogin", "listeningEnabled", "muted", "requireClapWake", "duckAudioOnVoice", "proactiveSuggestionsEnabled",
      "doNotDisturb", "announceTaskCompletions", "announceReminders", "announceMessages", "communicationModeExplicit",
      "alwaysAllowDesktop", "autoStartObservation", "geminiScreenSharingAuthorized"]) {
      if (typeof saved[key] === "boolean") {
        preferences[key] = saved[key];
      }
    }
    if (typeof saved.requireClapWake !== "boolean" && saved.requireWakeWord === true) {
      preferences.requireClapWake = true;
    }
    if (saved.communicationModeExplicit === true &&
      (saved.communicationMode === "one-way" || saved.communicationMode === "two-way")) {
      preferences.communicationMode = saved.communicationMode;
    }
    if (saved.voiceEngine === "auto" || saved.voiceEngine === "offline" || saved.voiceEngine === "online") {
      preferences.voiceEngine = saved.voiceEngine;
    } else if (saved.voiceEngine === "gemini") {
      preferences.voiceEngine = "online";
    }
    if (typeof saved.microphoneDeviceId === "string" && saved.microphoneDeviceId.length <= 512) {
      preferences.microphoneDeviceId = saved.microphoneDeviceId;
    }
    if (typeof saved.transcriptionVocabulary === "string" && saved.transcriptionVocabulary.length <= 256) {
      preferences.transcriptionVocabulary = saved.transcriptionVocabulary.replace(/[\r\n]+/gu, " ").trim();
    }
    if (Number.isInteger(saved.preRollMs) && saved.preRollMs >= 100 && saved.preRollMs <= 1000) {
      preferences.preRollMs = saved.preRollMs;
    }
    if (Number.isInteger(saved.postRollMs) && saved.postRollMs >= 150 && saved.postRollMs <= 1500) {
      preferences.postRollMs = saved.postRollMs;
    }
    for (const key of ["quietHoursStart", "quietHoursEnd"]) {
      if (typeof saved[key] === "string" && /^([01]\d|2[0-3]):[0-5]\d$/u.test(saved[key])) {
        preferences[key] = saved[key];
      }
    }
    if (Number.isInteger(saved.proactiveCooldownMinutes) &&
      saved.proactiveCooldownMinutes >= 1 && saved.proactiveCooldownMinutes <= 1440) {
      preferences.proactiveCooldownMinutes = saved.proactiveCooldownMinutes;
    }
    if (Number.isFinite(saved.lastSuggestionAt) && saved.lastSuggestionAt >= 0) {
      preferences.lastSuggestionAt = saved.lastSuggestionAt;
    }
    return preferences;
  }

  function updateVoicePreference(current, key, value) {
    if (!Object.hasOwn(VOICE_PREFERENCE_DEFAULTS, key)) {
      throw new Error("Unsupported LISA voice preference.");
    }
    const next = normalizeVoicePreferences({
      ...current,
      [key]: value,
      ...(key === "communicationMode" ? { communicationModeExplicit: true } : {}),
    });
    if (next[key] !== value) {
      throw new Error(`Invalid value for LISA preference ${key}.`);
    }
    return next;
  }

  function isWithinQuietHours(date, start, end) {
    if (!/^([01]\d|2[0-3]):[0-5]\d$/u.test(start) ||
      !/^([01]\d|2[0-3]):[0-5]\d$/u.test(end) || start === end) {
      return false;
    }
    const currentMinutes = date.getHours() * 60 + date.getMinutes();
    const toMinutes = (time) => Number(time.slice(0, 2)) * 60 + Number(time.slice(3));
    const startMinutes = toMinutes(start);
    const endMinutes = toMinutes(end);
    return startMinutes < endMinutes
      ? currentMinutes >= startMinutes && currentMinutes < endMinutes
      : currentMinutes >= startMinutes || currentMinutes < endMinutes;
  }

  function shouldSpeakProactive(preferences, kind, now = new Date(), lastSuggestionAt = 0) {
    const date = now instanceof Date ? now : new Date(now);
    if (preferences.doNotDisturb ||
      isWithinQuietHours(date, preferences.quietHoursStart, preferences.quietHoursEnd)) {
      return false;
    }
    if (kind === "reminder") {
      return preferences.announceReminders;
    }
    if (kind === "task") {
      return preferences.announceTaskCompletions;
    }
    if (kind === "message") {
      return preferences.announceMessages !== false;
    }
    if (kind === "suggestion") {
      return preferences.proactiveSuggestionsEnabled &&
        date.getTime() - lastSuggestionAt >= preferences.proactiveCooldownMinutes * 60_000;
    }
    return false;
  }

  function completionSuggestion(task) {
    const description = sanitizeTranscript(task?.description).toLocaleLowerCase();
    const output = sanitizeTranscript(task?.output).toLocaleLowerCase();
    if (description.startsWith("reminder:") ||
      !/\b(created|saved|updated|generated|completed|ready)\b/u.test(output)) {
      return "";
    }
    return "Would you like me to review or open the completed result?";
  }

  function analyzeAudio(samples) {
    if (!(samples instanceof Float32Array) || samples.length === 0) {
      throw new TypeError("audio samples are required");
    }
    let sumSquares = 0;
    let peak = 0;
    let clippedSamples = 0;
    let zeroCrossings = 0;
    for (let index = 0; index < samples.length; index += 1) {
      const sample = samples[index];
      sumSquares += sample * sample;
      peak = Math.max(peak, Math.abs(sample));
      if (Math.abs(sample) >= 0.995) {
        clippedSamples += 1;
      }
      if (index > 0 && ((sample >= 0) !== (samples[index - 1] >= 0))) {
        zeroCrossings += 1;
      }
    }
    const rms = Math.sqrt(sumSquares / samples.length);
    return {
      rms,
      peak,
      decibels: rms > 0 ? 20 * Math.log10(rms) : -Infinity,
      clippedRatio: clippedSamples / samples.length,
      zeroCrossingRate: zeroCrossings / samples.length,
    };
  }

  class DoubleClapDetector {
    constructor({
      sampleRate = TARGET_SAMPLE_RATE,
      minimumIntervalMs = 140,
      maximumIntervalMs = 850,
      minimumRms = 0.012,
      minimumPeak = 0.08,
      minimumCrestFactor = 1.5,
      minimumZeroCrossingRate = 0.08,
    } = {}) {
      if (!Number.isFinite(sampleRate) || sampleRate <= 0) {
        throw new TypeError("a positive sample rate is required");
      }
      this.sampleRate = sampleRate;
      this.windowSamples = Math.max(1, Math.round(sampleRate * 0.01));
      this.minimumIntervalMs = minimumIntervalMs;
      this.maximumIntervalMs = maximumIntervalMs;
      this.minimumRms = minimumRms;
      this.minimumPeak = minimumPeak;
      this.minimumCrestFactor = minimumCrestFactor;
      this.minimumZeroCrossingRate = minimumZeroCrossingRate;
      this.reset();
    }

    push(samples) {
      if (!(samples instanceof Float32Array)) {
        throw new TypeError("audio samples are required");
      }
      this.clapDetected = false;
      for (const sample of samples) {
        const absolute = Math.abs(sample);
        this.sumSquares += sample * sample;
        this.peak = Math.max(this.peak, absolute);
        if (this.previousSample !== undefined && ((sample >= 0) !== (this.previousSample >= 0))) {
          this.zeroCrossings += 1;
        }
        this.previousSample = sample;
        this.windowCount += 1;
        this.sampleCount += 1;
        if (this.windowCount < this.windowSamples) {
          continue;
        }
        const rms = Math.sqrt(this.sumSquares / this.windowCount);
        const zeroCrossingRate = this.zeroCrossings / this.windowCount;
        const isClap = this.peak >= this.minimumPeak &&
          rms >= this.minimumRms &&
          this.peak / rms >= this.minimumCrestFactor &&
          zeroCrossingRate >= this.minimumZeroCrossingRate;
        this.sumSquares = 0;
        this.peak = 0;
        this.zeroCrossings = 0;
        this.windowCount = 0;
        if (!isClap) {
          continue;
        }
        const clapAt = this.sampleCount * 1000 / this.sampleRate;
        if (this.lastClapAt !== null && clapAt - this.lastClapAt < 100) {
          continue;
        }
        this.clapDetected = true;
        if (this.lastClapAt !== null) {
          const interval = clapAt - this.lastClapAt;
          if (interval >= this.minimumIntervalMs && interval <= this.maximumIntervalMs) {
            this.lastClapAt = null;
            return true;
          }
        }
        this.lastClapAt = clapAt;
      }
      return false;
    }

    reset() {
      this.sampleCount = 0;
      this.windowCount = 0;
      this.sumSquares = 0;
      this.peak = 0;
      this.zeroCrossings = 0;
      this.previousSample = undefined;
      this.lastClapAt = null;
      this.clapDetected = false;
    }
  }

  function isSpeechLikeAudio(samples, sampleRate = TARGET_SAMPLE_RATE) {
    if (!(samples instanceof Float32Array) || sampleRate <= 0 ||
      samples.length < sampleRate * 0.14) {
      return false;
    }
    const stats = analyzeAudio(samples);
    if (stats.rms < 0.008 || stats.peak < 0.024 || stats.clippedRatio > 0.14 ||
      stats.zeroCrossingRate < 0.004 || stats.zeroCrossingRate > 0.42) {
      return false;
    }
    const frameSize = Math.max(80, Math.floor(sampleRate * 0.01));
    const totalFrames = Math.floor(samples.length / frameSize);
    const energies = [];
    let voicedFrames = 0;
    for (let offset = 0; offset + frameSize <= samples.length; offset += frameSize) {
      let sumSquares = 0;
      for (let index = offset; index < offset + frameSize; index += 1) {
        sumSquares += samples[index] * samples[index];
      }
      const frameRms = Math.sqrt(sumSquares / frameSize);
      if (frameRms >= 0.004) {
        energies.push(frameRms);
      }
      if (frameRms >= 0.010) {
        voicedFrames += 1;
      }
    }
    if (energies.length < 6 || (totalFrames > 0 && voicedFrames / totalFrames < 0.15)) {
      return false;
    }
    const mean = energies.reduce((total, value) => total + value, 0) / energies.length;
    const variance = energies.reduce((total, value) => total + (value - mean) ** 2, 0) / energies.length;
    return mean > 0 && Math.sqrt(variance) / mean >= 0.04;
  }

  async function resumeAudioContext(context, timeoutMs = 3000) {
    if (!context || context.state === "closed") {
      throw new Error("The microphone AudioContext is unavailable or closed.");
    }
    if (context.state !== "running") {
      let timeout;
      try {
        await Promise.race([
          context.resume(),
          new Promise((resolve, reject) => {
            timeout = setTimeout(
              () => reject(new Error("AudioContext resume timed out; click Retry microphone.")),
              timeoutMs,
            );
          }),
        ]);
      } finally {
        clearTimeout(timeout);
      }
    }
    if (context.state !== "running") {
      throw new Error(`The microphone AudioContext is ${context.state}; audio capture cannot proceed.`);
    }
    if (!Number.isFinite(context.sampleRate) || context.sampleRate <= 0) {
      throw new Error("The microphone AudioContext reported an invalid sample rate.");
    }
    return context.sampleRate;
  }

  function shouldRestoreListeningStatus({ listening, voiceState, processing, failed }) {
    return listening && voiceState !== "Speaking" && !processing && !failed;
  }

  function isAssistantAudioPlaying({ ttsSpeaking, providerLive, voiceState }) {
    return Boolean(ttsSpeaking || (providerLive && voiceState === "Speaking"));
  }

  function shouldUseGemini(engine, configured, failed = false) {
    if (engine === "online") return true;
    return engine === "auto" && configured === true && failed !== true;
  }

  function enqueueRecoverableTask(queue, task, onError = () => {}) {
    if (typeof task !== "function" || typeof onError !== "function") {
      throw new TypeError("queue task and error handler must be functions");
    }
    return Promise.resolve(queue)
      .catch(() => undefined)
      .then(task)
      .catch((error) => {
        try {
          onError(error);
        } catch {
          // An observer failure must not poison subsequent queued work.
        }
      });
  }

  function getCaptureRecoveryPlan({ trackEnded = false, workletTimeout = false, deviceUnavailable = false } = {}) {
    if (!trackEnded && !workletTimeout && !deviceUnavailable) {
      return { shouldRetry: false, useDefaultDevice: false, delayMs: 0 };
    }
    return {
      shouldRetry: true,
      useDefaultDevice: Boolean(deviceUnavailable || trackEnded),
      delayMs: workletTimeout ? 750 : 500,
    };
  }

  function getCaptureRecoveryDelay(attempt, initialDelayMs = 500, maximumDelayMs = 15000) {
    const safeAttempt = Math.max(1, Math.floor(Number(attempt) || 1));
    return Math.min(maximumDelayMs, initialDelayMs * (2 ** (safeAttempt - 1)));
  }

  function microphoneErrorHint(error) {
    const name = String(error?.name || "");
    if (name === "NotAllowedError" || name === "PermissionDeniedError") {
      return "Microphone permission was denied. Allow microphone access for LISA in Windows Privacy settings and restart listening.";
    }
    if (name === "NotFoundError" || name === "DevicesNotFoundError") {
      return "No microphone was found. Connect an input device or select an available microphone.";
    }
    if (name === "NotReadableError" || name === "TrackStartError") {
      return "The microphone is busy or unavailable. Close other apps using it, then retry.";
    }
    if (name === "OverconstrainedError" || name === "ConstraintNotSatisfiedError") {
      return "The selected microphone cannot satisfy the requested audio settings. Select System default or another device.";
    }
    return error?.message || "Microphone capture could not start.";
  }

  class StreamingSpeechQueue {
    constructor({
      speak,
      interrupt = () => { },
      onFirstSpeak = () => { },
      onError = () => { },
      maxSentences = 12,
      maxQueuedCharacters = 2400,
      maxSentenceCharacters = 120,  // speak first chunk sooner during streaming
    } = {}) {
      if (typeof speak !== "function") {
        throw new TypeError("a speech function is required");
      }
      this.speak = speak;
      this.interrupt = interrupt;
      this.onFirstSpeak = onFirstSpeak;
      this.onError = onError;
      this.maxSentences = maxSentences;
      this.maxQueuedCharacters = maxQueuedCharacters;
      this.maxSentenceCharacters = maxSentenceCharacters;
      this.buffer = "";
      this.queue = [];
      this.pumping = null;
      this.active = false;
      this.closed = false;
      this.cancelled = false;
      this.hasContent = false;
      this.firstSpeakSent = false;
    }

    push(delta) {
      if (this.closed || this.cancelled) {
        return false;
      }
      if (typeof delta !== "string") {
        throw new TypeError("streamed speech must be text");
      }
      this.buffer += delta;
      this.hasContent = this.hasContent || Boolean(delta.trim());
      this.extractSentences(false);
      if (this.queue.length + (this.active ? 1 : 0) > this.maxSentences ||
        this.buffer.length + this.queue.reduce((total, sentence) => total + sentence.length, 0) >
        this.maxQueuedCharacters) {
        this.fail(new Error("Speech queue limit reached; remaining text is available on screen."));
        return false;
      }
      this.pump();
      return true;
    }

    async finish() {
      if (this.cancelled) {
        return;
      }
      this.closed = true;
      const remaining = this.buffer.trim();
      this.buffer = "";
      if (remaining) {
        this.queue.push(remaining);
      }
      if (this.queue.length + (this.active ? 1 : 0) > this.maxSentences ||
        this.queue.reduce((total, sentence) => total + sentence.length, 0) >
        this.maxQueuedCharacters) {
        this.fail(new Error("Speech queue limit reached; remaining text is available on screen."));
        return;
      }
      this.pump();
      while (this.pumping) {
        await this.pumping;
      }
    }

    cancel() {
      if (this.cancelled) {
        return Promise.resolve(false);
      }
      this.cancelled = true;
      this.closed = true;
      this.buffer = "";
      this.queue = [];
      if (this.active) {
        return Promise.resolve(this.interrupt())
          .then(() => true)
          .catch((error) => {
            this.onError(error);
            return false;
          });
      }
      return Promise.resolve(true);
    }

    extractSentences(force) {
      while (this.buffer) {
        let boundary = -1;
        for (let index = 0; index < this.buffer.length; index += 1) {
          if (!/[.!?。？！।॥]/u.test(this.buffer[index])) {
            continue;
          }
          let end = index + 1;
          while (/["'”’)\]]/u.test(this.buffer[end] || "")) {
            end += 1;
          }
          if (end < this.buffer.length && /\s/u.test(this.buffer[end])) {
            boundary = end;
            break;
          }
          if (force && end === this.buffer.length) {
            boundary = end;
            break;
          }
        }
        if (boundary !== -1) {
          const sentence = this.buffer.slice(0, boundary).trim();
          this.buffer = this.buffer.slice(boundary).trimStart();
          if (sentence) {
            this.queue.push(sentence);
          }
          continue;
        }
        if (this.buffer.length <= this.maxSentenceCharacters) {
          break;
        }
        let splitAt = this.buffer.lastIndexOf(" ", this.maxSentenceCharacters);
        if (splitAt <= 0) {
          splitAt = this.maxSentenceCharacters;
        }
        const sentence = this.buffer.slice(0, splitAt).trim();
        this.buffer = this.buffer.slice(splitAt).trimStart();
        if (sentence) {
          this.queue.push(sentence);
        }
      }
    }

    pump() {
      if (this.pumping || this.cancelled || this.queue.length === 0) {
        return;
      }
      const run = async () => {
        while (this.queue.length > 0 && !this.cancelled) {
          const sentence = this.queue.shift();
          this.active = true;
          if (!this.firstSpeakSent) {
            this.firstSpeakSent = true;
            this.onFirstSpeak();
          }
          try {
            await this.speak(sentence);
          } catch (error) {
            this.fail(error);
          } finally {
            this.active = false;
          }
        }
      };
      const pumping = run().finally(() => {
        if (this.pumping === pumping) {
          this.pumping = null;
          if (this.queue.length > 0 && !this.cancelled) {
            this.pump();
          }
        }
      });
      this.pumping = pumping;
    }

    fail(error) {
      if (this.cancelled) {
        return;
      }
      this.onError(error);
      this.cancel();
    }
  }

  function extractWakeCommand(value) {
    const text = String(value || "").normalize("NFKC").trim();
    const pattern = /^(?:(?:(?:hey|hi|okay|ok|hay|here'?s|here\s+is|he'?s|he\s+is|हे|है)[\s,.:;!?।-]*)?(?:lisa|liza|leeza|leesa|lises|lissah|lisah|lisas|lisar|lisel|helisa|halisa|लीसा)|heelisa|helisa|halisa|heads\s+are\s+wish|he\s+is\s+our\s+wish|(?:hey|here'?s|here\s+is)[\s,]+(?:our|are|a)\s+wis)(?=$|[\s,.;:!?।-])/iu;
    const match = pattern.exec(text);
    const wakeEnd = match ? match.index + match[0].length : fuzzyWakeEnd(text);
    if (wakeEnd < 0) {
      return { activated: false, command: "" };
    }
    return {
      activated: true,
      command: text.slice(wakeEnd)
        .replace(/^[\s,.:;!?।-]+/, "")
        .replace(/[.।]+$/u, "")
        .trim(),
    };
  }

  function editDistance(a, b) {
    let previous = Array.from({ length: b.length + 1 }, (_, index) => index);
    for (let i = 1; i <= a.length; i += 1) {
      const current = [i];
      for (let j = 1; j <= b.length; j += 1) {
        current[j] = Math.min(
          previous[j] + 1,
          current[j - 1] + 1,
          previous[j - 1] + (a[i - 1] === b[j - 1] ? 0 : 1),
        );
      }
      previous = current;
    }
    return previous[b.length];
  }

  function fuzzyWakeEnd(text) {
    const wordPattern = /[\p{L}']+/gu;
    let word;
    for (let index = 0; index < 2 && (word = wordPattern.exec(text)); index += 1) {
      const letters = word[0].toLocaleLowerCase().replace(/'/g, "");
      if (letters.length >= 4 && letters.length <= 8 && editDistance(letters, "lisa") <= 2) {
        return word.index + word[0].length;
      }
    }
    return -1;
  }

  function resolveConversationCommand(value, conversationActive) {
    const wake = extractWakeCommand(value);
    if (!conversationActive && !wake.activated) {
      return null;
    }
    return wake.activated ? wake.command : String(value || "").trim();
  }

  const RESAMPLE_RADIUS = 12;

  function bandlimitedSample(input, position, cutoff, radius = RESAMPLE_RADIUS) {
    const center = Math.floor(position);
    let weighted = 0;
    let weightSum = 0;
    for (let index = center - radius + 1; index <= center + radius; index += 1) {
      if (index < 0 || index >= input.length) continue;
      const distance = position - index;
      const scaledDistance = distance * cutoff;
      const sinc = Math.abs(scaledDistance) < 1e-8
        ? 1
        : Math.sin(Math.PI * scaledDistance) / (Math.PI * scaledDistance);
      const windowPosition = distance / radius;
      if (Math.abs(windowPosition) >= 1) continue;
      const window = 0.5 + 0.5 * Math.cos(Math.PI * windowPosition);
      const weight = cutoff * sinc * window;
      weighted += input[index] * weight;
      weightSum += weight;
    }
    return weightSum ? weighted / weightSum : 0;
  }

  function resampleTo16k(input, inputRate) {
    if (!(input instanceof Float32Array) || !Number.isFinite(inputRate) || inputRate <= 0) {
      throw new TypeError("audio samples and a positive sample rate are required");
    }
    if (inputRate === TARGET_SAMPLE_RATE) return input.slice();
    const outputLength = Math.floor(input.length * TARGET_SAMPLE_RATE / inputRate);
    if (outputLength === 0) return new Float32Array(0);
    const output = new Float32Array(outputLength);
    const scale = inputRate / TARGET_SAMPLE_RATE;
    const cutoff = Math.min(1, TARGET_SAMPLE_RATE / inputRate);
    const radius = Math.ceil(RESAMPLE_RADIUS / cutoff);
    for (let index = 0; index < outputLength; index += 1) {
      output[index] = bandlimitedSample(input, index * scale, cutoff, radius);
    }
    return output;
  }

  function prepareSpeechAudio(samples, sampleRate = TARGET_SAMPLE_RATE, options = {}) {
    if (!(samples instanceof Float32Array) || samples.length === 0) {
      return samples;
    }
    let peak = 0;
    for (let i = 0; i < samples.length; i += 1) {
      const abs = Math.abs(samples[i]);
      if (abs > peak) {
        peak = abs;
      }
    }
    let gain = 1;
    if (options.amplifyQuiet && peak >= 0.003 && peak < 0.45) {
      // VAD has isolated this utterance; gently recover low-level speech.
      gain = Math.min(6, 0.55 / peak);
    } else if (peak >= 0.02 && peak < 0.45) {
      gain = Math.min(2.2, 0.55 / peak);
    }
    const padSamples = Math.floor(sampleRate * 0.15);
    const out = new Float32Array(samples.length + padSamples * 2);
    for (let i = 0; i < samples.length; i += 1) {
      out[padSamples + i] = Math.max(-0.98, Math.min(0.98, samples[i] * gain));
    }
    return out;
  }

  class StreamingResampler {
    constructor(inputRate, outputRate = TARGET_SAMPLE_RATE) {
      if (!Number.isFinite(inputRate) || inputRate <= 0 ||
        !Number.isFinite(outputRate) || outputRate <= 0) {
        throw new TypeError("resampler rates must be positive numbers");
      }
      this.inputRate = inputRate;
      this.outputRate = outputRate;
      this.step = inputRate / outputRate;
      this.cutoff = Math.min(1, outputRate / inputRate);
      this.radius = Math.ceil(RESAMPLE_RADIUS / this.cutoff);
      this.buffer = [];
      this.buffered = 0;
      this.readIndex = 0;
    }

    push(input) {
      if (!(input instanceof Float32Array) || input.length === 0) {
        return new Float32Array(0);
      }
      this.buffer.push(...input);
      this.buffered += input.length;
      const output = [];
      while (this.readIndex + this.radius < this.buffered) {
        output.push(bandlimitedSample(this.buffer, this.readIndex, this.cutoff, this.radius));
        this.readIndex += this.step;
      }
      this.compact();
      return Float32Array.from(output);
    }

    compact() {
      if (this.buffered === 0) {
        return;
      }
      const keepFrom = Math.max(0, Math.min(this.buffered - 2, Math.floor(this.readIndex) - this.radius));
      if (keepFrom <= 0) {
        return;
      }
      this.buffer = this.buffer.slice(keepFrom);
      this.buffered -= keepFrom;
      this.readIndex -= keepFrom;
    }

    flush() {
      const output = [];
      while (this.readIndex < this.buffered) {
        output.push(bandlimitedSample(this.buffer, this.readIndex, this.cutoff, this.radius));
        this.readIndex += this.step;
      }
      this.buffer = [];
      this.buffered = 0;
      this.readIndex = 0;
      return Float32Array.from(output);
    }
  }

  class BoundedAudioFrameBuffer {
    constructor(maximumSamples) {
      if (!Number.isSafeInteger(maximumSamples) || maximumSamples < 1) {
        throw new TypeError("a positive maximum sample count is required");
      }
      this.maximumSamples = maximumSamples;
      this.frames = [];
      this.sampleCount = 0;
    }

    push(samples) {
      if (!(samples instanceof Float32Array)) {
        throw new TypeError("audio frames must be Float32Array samples");
      }
      if (samples.length === 0) return { droppedSamples: 0, sampleCount: this.sampleCount };
      this.frames.push(samples);
      this.sampleCount += samples.length;
      let droppedSamples = 0;
      while (this.sampleCount > this.maximumSamples && this.frames.length > 0) {
        const excess = this.sampleCount - this.maximumSamples;
        const first = this.frames[0];
        if (first.length <= excess) {
          this.frames.shift();
          this.sampleCount -= first.length;
          droppedSamples += first.length;
        } else {
          this.frames[0] = first.subarray(excess);
          this.sampleCount -= excess;
          droppedSamples += excess;
        }
      }
      return { droppedSamples, sampleCount: this.sampleCount };
    }

    drain() {
      const result = { frames: this.frames, sampleCount: this.sampleCount };
      this.frames = [];
      this.sampleCount = 0;
      return result;
    }

    clear() {
      this.frames = [];
      this.sampleCount = 0;
    }
  }

  function encodeWav(samples, sampleRate = TARGET_SAMPLE_RATE) {
    if (!(samples instanceof Float32Array) || sampleRate <= 0) {
      throw new TypeError("audio samples and a positive sample rate are required");
    }
    const buffer = new ArrayBuffer(44 + samples.length * 2);
    const view = new DataView(buffer);
    const writeText = (offset, text) => {
      for (let index = 0; index < text.length; index += 1) {
        view.setUint8(offset + index, text.charCodeAt(index));
      }
    };
    writeText(0, "RIFF");
    view.setUint32(4, 36 + samples.length * 2, true);
    writeText(8, "WAVE");
    writeText(12, "fmt ");
    view.setUint32(16, 16, true);
    view.setUint16(20, 1, true);
    view.setUint16(22, 1, true);
    view.setUint32(24, sampleRate, true);
    view.setUint32(28, sampleRate * 2, true);
    view.setUint16(32, 2, true);
    view.setUint16(34, 16, true);
    writeText(36, "data");
    view.setUint32(40, samples.length * 2, true);
    for (let index = 0; index < samples.length; index += 1) {
      const sample = Math.max(-1, Math.min(1, samples[index]));
      view.setInt16(44 + index * 2, sample < 0 ? sample * 0x8000 : sample * 0x7fff, true);
    }
    return buffer;
  }

  function encodePcm16(samples) {
    if (!(samples instanceof Float32Array)) {
      throw new TypeError("PCM encoding requires Float32Array samples");
    }
    const buffer = new ArrayBuffer(samples.length * 2);
    const view = new DataView(buffer);
    for (let index = 0; index < samples.length; index += 1) {
      const sample = Math.max(-1, Math.min(1, samples[index]));
      view.setInt16(index * 2, sample < 0 ? sample * 0x8000 : sample * 0x7fff, true);
    }
    return buffer;
  }

  function decodePcm16(buffer) {
    if (!(buffer instanceof ArrayBuffer)) {
      throw new TypeError("PCM decoding requires an ArrayBuffer");
    }
    if (buffer.byteLength % 2 !== 0) {
      throw new TypeError("PCM16 audio must contain an even number of bytes.");
    }
    const view = new DataView(buffer);
    const samples = new Float32Array(buffer.byteLength / 2);
    for (let index = 0; index < samples.length; index += 1) {
      samples[index] = view.getInt16(index * 2, true) / 0x8000;
    }
    return samples;
  }

  class VoiceActivitySegmenter {
    constructor(options = {}) {
      this.sampleRate = options.sampleRate || TARGET_SAMPLE_RATE;
      this.baseThreshold = options.threshold ?? 0.012;
      this.threshold = this.baseThreshold;
      this.releaseThreshold = this.baseThreshold * 0.72;
      this.adaptive = options.adaptive !== false;
      this.noiseFloor = 0;
      this.silenceSamples = Math.floor(this.sampleRate * (options.silenceMs || 600) / 1000);
      this.minimumSamples = Math.floor(this.sampleRate * (options.minimumMs || 180) / 1000);
      this.maximumSamples = Math.floor(this.sampleRate * (options.maximumMs || 12000) / 1000);
      this.preRollSamples = Math.floor(this.sampleRate * (options.preRollMs || 240) / 1000);
      this.onsetSamplesRequired = Math.floor(this.sampleRate * (options.onsetMs || 0) / 1000);
      this.mediaPlaying = Boolean(options.mediaPlaying);
      this.lastFrameVoiced = false;
      this.reset();
    }

    setMediaPlaying(playing) {
      this.mediaPlaying = Boolean(playing);
      if (this.mediaPlaying) {
        this.threshold = Math.max(this.threshold, this.baseThreshold * 2.5, 0.006);
        this.releaseThreshold = this.threshold * 0.72;
      } else {
        this.threshold = Math.max(this.baseThreshold, Math.min(0.03, this.noiseFloor * 2.4));
        this.releaseThreshold = this.threshold * 0.72;
      }
    }

    reset() {
      this.preRoll = [];
      this.preRollLength = 0;
      this.frames = [];
      this.frameLength = 0;
      this.voicedSamples = 0;
      this.pendingOnsetSamples = 0;
      this.silentLength = 0;
      this.active = false;
      this.lastFrameVoiced = false;
    }

    peekAudio() {
      if (!this.active || this.frameLength === 0) {
        return null;
      }
      const snapshot = new Float32Array(this.frameLength);
      let offset = 0;
      for (const frame of this.frames) {
        snapshot.set(frame, offset);
        offset += frame.length;
      }
      return snapshot;
    }

    push(samples) {
      if (!(samples instanceof Float32Array)) {
        throw new TypeError("voice activity input must be Float32Array");
      }
      if (samples.length === 0) {
        return null;
      }
      let sum = 0;
      for (const sample of samples) {
        sum += sample * sample;
      }
      const rms = Math.sqrt(sum / samples.length);
      if (this.adaptive && !this.active) {
        if (this.noiseFloor === 0) {
          this.noiseFloor = Math.min(rms, this.baseThreshold * 0.25);
        } else {
          // Track changing room noise while adapting much more slowly upward,
          // so a voice onset is not immediately learned as background noise.
          const rate = rms < this.noiseFloor ? 0.12 : 0.015;
          this.noiseFloor = this.noiseFloor * (1 - rate) + rms * rate;
        }
        this.threshold = Math.max(this.baseThreshold, Math.min(0.03, this.noiseFloor * 2.4));
        this.releaseThreshold = this.threshold * 0.72;
      }
      if (this.mediaPlaying) {
        this.threshold = Math.max(this.threshold, this.baseThreshold * 2.5, 0.006);
        this.releaseThreshold = this.threshold * 0.72;
      }
      const voiced = rms >= (this.active ? this.releaseThreshold : this.threshold);
      this.lastFrameVoiced = voiced;

      if (!this.active) {
        this.keepPreRoll(samples);
        if (!voiced) {
          this.pendingOnsetSamples = 0;
          return null;
        }
        this.pendingOnsetSamples += samples.length;
        if (this.pendingOnsetSamples < this.onsetSamplesRequired) {
          return null;
        }
        this.active = true;
        this.frames = this.preRoll.map((frame) => frame.slice());
        this.frameLength = this.preRollLength;
        this.voicedSamples = this.pendingOnsetSamples;
        this.pendingOnsetSamples = 0;
        this.silentLength = 0;
      } else {
        this.frames.push(samples.slice());
        this.frameLength += samples.length;
        if (voiced) {
          this.voicedSamples += samples.length;
          this.silentLength = 0;
        } else {
          this.silentLength += samples.length;
        }
      }

      if (this.frameLength >= this.maximumSamples || this.silentLength >= this.silenceSamples) {
        return this.finish();
      }
      return null;
    }

    keepPreRoll(samples) {
      const copy = samples.slice();
      this.preRoll.push(copy);
      this.preRollLength += copy.length;
      while (this.preRollLength > this.preRollSamples && this.preRoll.length > 1) {
        this.preRollLength -= this.preRoll.shift().length;
      }
    }

    finish() {
      let result = null;
      const durationSamples = this.frameLength;
      const voicedSamples = this.voicedSamples;
      if (voicedSamples >= this.minimumSamples) {
        result = new Float32Array(this.frameLength);
        let offset = 0;
        for (const frame of this.frames) {
          result.set(frame, offset);
          offset += frame.length;
        }
      }
      this.reset();
      this.lastFinish = {
        accepted: result !== null,
        reason: result ? "minimum speech duration satisfied" : "voiced duration below minimum",
        durationSamples,
        voicedSamples,
      };
      return result;
    }
  }

  class VoiceOnsetDetector {
    constructor(options = {}) {
      this.sampleRate = options.sampleRate || TARGET_SAMPLE_RATE;
      this.threshold = options.threshold || 0.025;
      this.minimumSamples = Math.floor(this.sampleRate * (options.minimumMs || 180) / 1000);
      this.reset();
    }

    reset() {
      this.voicedSamples = 0;
      this.triggered = false;
    }

    push(samples) {
      if (!(samples instanceof Float32Array)) {
        throw new TypeError("voice onset input must be Float32Array");
      }
      if (samples.length === 0) {
        return false;
      }
      let sum = 0;
      for (const sample of samples) {
        sum += sample * sample;
      }
      if (Math.sqrt(sum / samples.length) < this.threshold) {
        this.reset();
        return false;
      }
      this.voicedSamples += samples.length;
      if (!this.triggered && this.voicedSamples >= this.minimumSamples) {
        this.triggered = true;
        return true;
      }
      return false;
    }
  }

  function resemblesEcho(transcript, spokenText) {
    const heard = normalizeSpeechText(transcript);
    const spoken = normalizeSpeechText(spokenText);
    if (!heard || !spoken) {
      return false;
    }
    if (spoken.includes(heard)) {
      return true;
    }
    const heardWords = heard.split(" ");
    if (heardWords.length < 3) {
      return heard === spoken;
    }
    const spokenWords = new Set(spoken.split(" "));
    const matches = heardWords.filter((word) => spokenWords.has(word)).length;
    return matches / heardWords.length >= 0.8;
  }

  function isConversationalPrompt(text) {
    const normalized = normalizeSpeechText(text);
    if (!normalized) {
      return false;
    }
    if (String(text || "").trim().endsWith("?")) {
      return true;
    }
    return /^(who|what|where|when|why|how|which|whose|whom|explain|describe|tell me|can you explain|define|summarize|translate|compare|kya|kaun|kaise|kyon|kab|kahan|batao)\b/i.test(normalized);
  }

  function resemblesPlayingMedia(transcript, mediaSession) {
    if (!mediaSession || String(mediaSession.status || "").toLowerCase() !== "playing") {
      return false;
    }
    const heard = normalizeSpeechText(transcript);
    if (!heard) {
      return false;
    }
    // Never suppress explicit commands or wake-word triggers
    if (/\blisa\b/i.test(heard) || /^(pause|play|resume|stop|next|previous|volume|mute|unmute|open|close|launch|start|focus|switch|minimize|maximize|restore|send|search|type|click|roko|band|agla|pichla)\b/i.test(heard)) {
      return false;
    }
    const mediaText = normalizeSpeechText(`${mediaSession.title || ""} ${mediaSession.artist || ""}`);
    if (!mediaText) {
      return false;
    }
    const mediaWords = new Set(mediaText.split(" ").filter((w) => w.length >= 3));
    const heardWords = heard.split(" ").filter((w) => w.length >= 3);
    if (heardWords.length === 0 || mediaWords.size === 0) {
      return false;
    }
    const overlap = heardWords.filter((w) => mediaWords.has(w)).length;
    return overlap / heardWords.length >= 0.6;
  }

  function isActionableCommand(text) {
    const normalized = normalizeSpeechText(text);
    if (!normalized) {
      return false;
    }
    if (/^(?:can you|could you|would you|will you|please|kindly|just)\s+/i.test(normalized)) {
      const stripped = normalized.replace(/^(?:(?:can you|could you|would you|will you|please|kindly|just)\s+)+/i, "").trim();
      if (stripped && isActionableCommand(stripped)) {
        return true;
      }
    }
    return /^(?:open|show|close|launch|start|quit|exit|focus|switch|minimize|maximize|restore|restart|type|write|fill|enter|click|double click|right click|middle click|drag|move mouse|move cursor|press|copy|paste|scroll|keep scrolling|stop scrolling|select|play|pause|resume|stop|next|previous|skip|search|find|navigate|go to|set|volume|mute|unmute|increase|decrease|turn up|turn down|turn off|brightness|take screenshot|screenshot|lock|battery|time|what time|send|message|whatsapp|outlook|create|read|list|delete|remove|move|rename|remind|duck|cancel|abort|help|system|permissions|notifications|media|remember\s+(?:this|that)|forget\s+(?:this|that|my|memory)|update\s+(?:my|memory)|correct\s+(?:this\s+)?memory|do you remember|what is my name|what's my name|mera naam|mera resume|downloads mein|kal wali pdf|is document|is excel|meri datesheet|mere project ka|continue reading|kya tum mujhe|pichla kaam|mere projects|where did we leave off|continue (?:my )?previous work|what was my last work|what am i (?:currently )?learning|what are my (?:goals|preferences|pending tasks)|what decisions did we make|what do you remember about|when did i tell you|start a? ?temporary conversation|end temporary conversation|do not remember this conversation|don't remember this conversation|what do you know about me|what did we discuss|what was i working on|when did i start|why do you remember|explain memory|pending memory approvals|approve memory|reject memory|daily briefing|run memory consolidation|consolidate memories|pause proactive|resume proactive|ruko|roko|band|kholo|kolo|chalao|chalu|bajao|lagao|awaaz|awaz|agla|pichla|upar|niche|neeche|daaye|baaye|sabse upar|sabse neeche|save document|delete last word|select last paragraph|make this professional|translate|undo that|undo previous edit|begin dictation|dictation mode)\b/iu.test(normalized) ||
      /\b(?:kholo|kolo|chalao|band karo|roko|badhao|kam karo|dhundo|par click|scroll karo|likho|bharo|dabao)\b/iu.test(normalized);
  }

  function parseDesktopTextIntent(text) {
    const original = sanitizeTranscript(text);
    const heard = normalizeSpeechText(original).replace(/[+]/gu, " ").replace(/\s+/gu, " ").trim();
    if (!heard) return null;
    if (/^(?:start typing what i say|start typing|start app dictation|begin dictation in this app|dictation mode)$/u.test(heard)) {
      return { kind: "start_dictation" };
    }
    if (/^(?:write this in notepad|start dictation in notepad)$/u.test(heard)) {
      return { kind: "start_dictation", app: "notepad" };
    }
    if (/^(?:stop dictation|stop app dictation|finish dictation|done dictating)$/u.test(heard)) {
      return { kind: "stop_dictation" };
    }
    if (/^(?:select the last paragraph|select last paragraph)$/u.test(heard)) {
      return { kind: "desktop_action", action: "press_keys", keys: "ctrl+shift+up" };
    }
    if (/^(?:delete the last word|delete last word|remove the last word)$/u.test(heard)) {
      return { kind: "desktop_action", action: "delete_last_word" };
    }
    if (/^(?:remove text|remove selected text|delete selected text)$/u.test(heard)) {
      return { kind: "desktop_action", action: "press_keys", keys: "delete" };
    }
    if (/^(?:save document|save this document|press control s|press ctrl s|control s|ctrl s)$/u.test(heard)) {
      return { kind: "desktop_action", action: "press_keys", keys: "ctrl+s" };
    }
    if (/^(?:copy this paragraph|copy selected text|copy this text)$/u.test(heard)) {
      if (/^copy this paragraph$/u.test(heard)) {
        return { kind: "desktop_action", action: "copy_paragraph" };
      }
      return { kind: "desktop_action", action: "press_keys", keys: "ctrl+c" };
    }
    if (/^(?:paste it into word|paste into word)$/u.test(heard)) {
      return { kind: "desktop_action", action: "paste_into_word" };
    }
    if (/^(?:list|show)(?: my| the)? folders$/u.test(heard)) {
      return { kind: "desktop_action", action: "search_folders", target: "" };
    }
    if (/^(?:list|show)(?: my| the)? (?:files?|documents?)$/u.test(heard)) {
      return { kind: "desktop_action", action: "search_files", target: "" };
    }
    if (/^(?:undo that|undo previous edit|undo the last edit)$/u.test(heard)) {
      return { kind: "desktop_action", action: "press_keys", keys: "ctrl+z" };
    }
    if (/^(?:make this professional|rewrite selected text|make selected text professional)$/u.test(heard)) {
      return { kind: "desktop_action", action: "rewrite_selected" };
    }
    if (/^(?:translate this into hindi|translate selected content into hindi|translate selected text into hindi|translate this to hindi)$/u.test(heard)) {
      return { kind: "desktop_action", action: "translate_selected" };
    }
    const selection = original.match(/^select text\s+(.+)$/iu);
    if (selection?.[1]) return { kind: "desktop_action", action: "select_text", target: selection[1].trim() };
    const typing = original.match(/^(?:type|write)\s+(.+)$/iu);
    if (typing?.[1] && !/\s+(?:in|into)\s+(?:the\s+)?\S/iu.test(typing[1])) {
      return { kind: "desktop_action", action: "type", text: typing[1].trim() };
    }
    const search = original.match(/^(?:find|search)(?:\s+(?:my|the|a))?\s+(?:files?|documents?)(?:\s+(?:for|named|called))?\s+(.+)$/iu)
      || original.match(/^(?:search|find)\s+for\s+(?:my\s+)?(?:files?|documents?)\s+(.+)$/iu);
    if (search?.[1]) return { kind: "desktop_action", action: "search_files", target: search[1].trim() };
    const folderSearch = original.match(/^(?:find|search)(?:\s+(?:my|the|a))?\s+folders?(?:\s+(?:for|named|called))?\s+(.+)$/iu);
    if (folderSearch?.[1]) return { kind: "desktop_action", action: "search_folders", target: folderSearch[1].trim() };
    const open = original.match(/^open\s+file\s+(.+)$/iu);
    if (open?.[1]) {
      const path = open[1].trim().replace(/^["']|["']$/gu, "");
      if (/[\\/]/u.test(path) || /^[A-Za-z]:/u.test(path)) {
        return { kind: "desktop_action", action: "open_file", path };
      }
      return { kind: "desktop_action", action: "open_matching_file", target: path };
    }
    const openFolder = original.match(/^open\s+folder\s+(.+)$/iu);
    if (openFolder?.[1]) {
      const path = openFolder[1].trim().replace(/^["']|["']$/gu, "");
      if (/[\\/]/u.test(path) || /^[A-Za-z]:/u.test(path)) {
        return { kind: "desktop_action", action: "open_folder", path };
      }
      return { kind: "desktop_action", action: "open_matching_folder", target: path.replace(/^(?:named|called)\s+/iu, "") };
    }
    const openDocument = original.match(/^(?:open|show)(?:\s+(?:my|the))?\s+(?:document|file)(?:\s+(?:named|called))?\s+(.+)$/iu);
    if (openDocument?.[1]) return { kind: "desktop_action", action: "open_matching_file", target: openDocument[1].trim() };
    return null;
  }

  function shouldAcceptHandsFreeCommand(command, wakeActivated, options = {}) {
    if (!isCompleteCommandTranscript(command)) {
      return false;
    }
    if (options.requireWakeTrigger && !wakeActivated) {
      return false;
    }
    const actionable = isActionableCommand(command);
    const conversational = isConversationalPrompt(command);
    if (wakeActivated) {
      return actionable || conversational;
    }
    if (actionable) {
      return true;
    }
    if (options.communicationMode === "two-way" && conversational) {
      return true;
    }
    return false;
  }

  return {
    TARGET_SAMPLE_RATE,
    DoubleClapDetector,
    BoundedAudioFrameBuffer,
    VOICE_PREFERENCE_DEFAULTS,
    StreamingResampler,
    StreamingSpeechQueue,
    VoiceOnsetDetector,
    VoiceActivitySegmenter,
    analyzeAudio,
    completionSuggestion,
    decodePcm16,
    encodePcm16,
    encodeWav,
    extractWakeCommand,
    isActionableCommand,
    isCompleteCommandTranscript,
    isConversationalPrompt,
    isDuplicateTranscript,
    isSpeechLikeAudio,
    isStandbyPhrase,
    isValidTranscript,
    isWithinQuietHours,
    mergeTranscriptChunks,
    normalizeCommand,
    parseDesktopTextIntent,
    normalizeVoicePreferences,
    normalizeSpeechText,
    prepareSpeechAudio,
    sanitizeTranscript,
    resolveConversationCommand,
    resemblesEcho,
    resemblesPlayingMedia,
    resampleTo16k,
    resumeAudioContext,
    shouldAcceptHandsFreeCommand,
    shouldRestoreListeningStatus,
    shouldUseGemini,
    isAssistantAudioPlaying,
    enqueueRecoverableTask,
    getCaptureRecoveryPlan,
    getCaptureRecoveryDelay,
    microphoneErrorHint,
    shouldSpeakProactive,
    updateVoicePreference,
  };
});
