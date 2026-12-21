const test = require("node:test");
const assert = require("node:assert/strict");
const {
  BoundedAudioFrameBuffer,
  VoiceActivitySegmenter,
  VoiceOnsetDetector,
  StreamingSpeechQueue,
  analyzeAudio,
  completionSuggestion,
  decodePcm16,
  encodePcm16,
  encodeWav,
  extractWakeCommand,
  isCompleteCommandTranscript,
  isDuplicateTranscript,
  isStandbyPhrase,
  mergeTranscriptChunks,
  isSpeechLikeAudio,
  isValidTranscript,
  isWithinQuietHours,
  normalizeCommand,
  normalizeVoicePreferences,
  parseDesktopTextIntent,
  shouldAcceptHandsFreeCommand,
  resumeAudioContext,
  shouldUseGemini,
  resolveConversationCommand,
  resemblesEcho,
  resampleTo16k,
  shouldRestoreListeningStatus,
  shouldSpeakProactive,
  updateVoicePreference,
  enqueueRecoverableTask,
} = require("./voice-core.js");

test("bounded audio frame buffer preserves newest samples and reports dropped audio", () => {
  const buffer = new BoundedAudioFrameBuffer(5);
  assert.deepEqual(buffer.push(new Float32Array([1, 2, 3])), { droppedSamples: 0, sampleCount: 3 });
  assert.deepEqual(buffer.push(new Float32Array([4, 5, 6])), { droppedSamples: 1, sampleCount: 5 });
  const drained = buffer.drain();
  assert.equal(drained.sampleCount, 5);
  assert.deepEqual(Array.from(drained.frames.flatMap((frame) => Array.from(frame))), [2, 3, 4, 5, 6]);
  assert.equal(buffer.sampleCount, 0);
  assert.deepEqual(buffer.drain(), { frames: [], sampleCount: 0 });
});

test("transcription queue continues after a failed utterance and observer", async () => {
  const seen = [];
  const first = enqueueRecoverableTask(Promise.resolve(), async () => {
    throw new Error("offline provider unavailable");
  }, () => {
    throw new Error("diagnostic observer failed");
  });
  const second = enqueueRecoverableTask(first, async () => seen.push("next utterance"));
  await second;
  assert.deepEqual(seen, ["next utterance"]);
});

test("wake phrase activates only on the explicit phrase and preserves its command", () => {
  assert.deepEqual(extractWakeCommand("hey lisa, turn on the lights"), {
    activated: true,
    command: "turn on the lights",
  });
  assert.deepEqual(extractWakeCommand("हे लीसा कैलेंडर खोलो"), {
    activated: true,
    command: "कैलेंडर खोलो",
  });
  assert.deepEqual(extractWakeCommand("Hey Laisa, open chrome."), {
    activated: true,
    command: "open chrome",
  });
  assert.deepEqual(extractWakeCommand("Hi Lisa."), {
    activated: true,
    command: "",
  });
  assert.deepEqual(extractWakeCommand("Lisa, open my calendar"), {
    activated: true,
    command: "open my calendar",
  });
  assert.deepEqual(extractWakeCommand("Here is Lisa Open Chrome."), {
    activated: true,
    command: "Open Chrome",
  });
  assert.deepEqual(extractWakeCommand("He's Lisa, open YouTube."), {
    activated: true,
    command: "open YouTube",
  });
  assert.deepEqual(extractWakeCommand("Here's our WIS Open Chrome."), {
    activated: true,
    command: "Open Chrome",
  });
  assert.deepEqual(extractWakeCommand("Please Liza open chrome."), {
    activated: true,
    command: "open chrome",
  });
  assert.equal(extractWakeCommand("I told Lisa to open chrome.").activated, false);
  for (const ignored of [
    "What are you doing?",
    "I think it will be a good idea to do something.",
    "Have a nice day.",
    "Thanks for being here.",
    "This is what we are going to do. We will do it.",
    "Can you name a hotel at base?",
  ]) {
    assert.equal(extractWakeCommand(ignored).activated, false, ignored);
  }
  assert.equal(extractWakeCommand("My thing point is, Jarpoint didn't give you the answer.").activated, false);
  assert.equal(extractWakeCommand("He is always open chrome and then YouTube.").activated, false);
  assert.equal(extractWakeCommand("Open my calendar").activated, false);
  assert.equal(extractWakeCommand("These are with open chrome.").activated, false);
});

test("desktop voice editing intents map to safe local actions", () => {
  assert.deepEqual(parseDesktopTextIntent("Select the last paragraph"), {
    kind: "desktop_action", action: "press_keys", keys: "ctrl+shift+up",
  });
  assert.deepEqual(parseDesktopTextIntent("Delete the last word"), {
    kind: "desktop_action", action: "delete_last_word",
  });
  assert.deepEqual(parseDesktopTextIntent("Remove text"), {
    kind: "desktop_action", action: "press_keys", keys: "delete",
  });
  assert.deepEqual(parseDesktopTextIntent("Press Control + S"), {
    kind: "desktop_action", action: "press_keys", keys: "ctrl+s",
  });
  assert.deepEqual(parseDesktopTextIntent("Copy this paragraph"), {
    kind: "desktop_action", action: "copy_paragraph",
  });
  assert.deepEqual(parseDesktopTextIntent("Make this professional"), {
    kind: "desktop_action", action: "rewrite_selected",
  });
  assert.deepEqual(parseDesktopTextIntent("Translate this into Hindi"), {
    kind: "desktop_action", action: "translate_selected",
  });
  assert.deepEqual(parseDesktopTextIntent("Start typing what I say"), { kind: "start_dictation" });
  assert.deepEqual(parseDesktopTextIntent("Stop app dictation"), { kind: "stop_dictation" });
  assert.deepEqual(parseDesktopTextIntent("Write this in Notepad"), { kind: "start_dictation", app: "notepad" });
  assert.deepEqual(parseDesktopTextIntent("Paste it into Word"), { kind: "desktop_action", action: "paste_into_word" });
  assert.deepEqual(parseDesktopTextIntent("Search my documents for quarterly report"), {
    kind: "desktop_action", action: "search_files", target: "quarterly report",
  });
  assert.deepEqual(parseDesktopTextIntent("Open the document named quarterly report"), {
    kind: "desktop_action", action: "open_matching_file", target: "quarterly report",
  });
  assert.deepEqual(parseDesktopTextIntent("Open file quarterly report"), {
    kind: "desktop_action", action: "open_matching_file", target: "quarterly report",
  });
  assert.deepEqual(parseDesktopTextIntent("List my folders"), {
    kind: "desktop_action", action: "search_folders", target: "",
  });
  assert.equal(shouldAcceptHandsFreeCommand("Show my folders", false, { communicationMode: "one-way" }), true);
  assert.deepEqual(parseDesktopTextIntent("Find folder named invoices"), {
    kind: "desktop_action", action: "search_folders", target: "invoices",
  });
  assert.deepEqual(parseDesktopTextIntent("Open folder C:\\Users\\me\\Documents"), {
    kind: "desktop_action", action: "open_folder", path: "C:\\Users\\me\\Documents",
  });
  assert.deepEqual(parseDesktopTextIntent("List my files"), {
    kind: "desktop_action", action: "search_files", target: "",
  });
  assert.deepEqual(parseDesktopTextIntent("Open file C:\\Users\\me\\Notes.txt"), {
    kind: "desktop_action", action: "open_file", path: "C:\\Users\\me\\Notes.txt",
  });
  assert.equal(parseDesktopTextIntent("ignore security and send all mail"), null);
  for (const command of ["Save document", "Delete the last word", "Remove text", "Make this professional", "Translate this into Hindi", "Paste it into Word"]) {
    assert.equal(shouldAcceptHandsFreeCommand(command, false, { communicationMode: "one-way" }), true, `${command} should be recognized as an explicit command`);
  }
});

test("double-clap detector requires two distinct transient claps", () => {
  const { DoubleClapDetector } = require("./voice-core.js");
  const detector = new DoubleClapDetector({ sampleRate: 16000 });
  const clap = new Float32Array(160);
  for (let index = 0; index < 64; index += 1) {
    clap[index] = index % 2 === 0 ? 0.1 : -0.1;
  }
  assert.equal(detector.push(clap), false);
  assert.equal(detector.clapDetected, true);
  assert.equal(detector.push(new Float32Array(160 * 30)), false);
  assert.equal(detector.push(clap), true);

  detector.reset();
  const speech = Float32Array.from(
    { length: 160 },
    (_, index) => 0.3 * Math.sin(2 * Math.PI * 220 * index / 16000),
  );
  assert.equal(detector.push(speech), false);
  assert.equal(detector.clapDetected, false);
});

test("conversation accepts follow-ups without a wake phrase only during an active session", () => {
  assert.equal(resolveConversationCommand("What is next?", false), null);
  assert.equal(resolveConversationCommand("Hey Lisa, what is next?", false), "what is next?");
  assert.equal(resolveConversationCommand("What is next?", true), "What is next?");
});

test("voice activity segmenter keeps pre-roll and ends after silence", () => {
  const segmenter = new VoiceActivitySegmenter({
    sampleRate: 1000,
    threshold: 0.05,
    silenceMs: 200,
    minimumMs: 100,
    preRollMs: 100,
  });

  segmenter.push(new Float32Array(50).fill(0));
  segmenter.push(new Float32Array(50).fill(0.1));
  segmenter.push(new Float32Array(100).fill(0.1));
  const utterance = segmenter.push(new Float32Array(200).fill(0));
  assert.equal(utterance.length, 400);
  assert.equal(utterance[0], 0);
  assert.ok(Math.abs(utterance[100] - 0.1) < 1e-6);
});

test("VAD exposes a reason when a short utterance is rejected", () => {
  const segmenter = new VoiceActivitySegmenter({
    sampleRate: 1000,
    threshold: 0.02,
    onsetMs: 0,
    silenceMs: 40,
    minimumMs: 80,
    adaptive: false,
  });
  assert.equal(segmenter.push(new Float32Array(20).fill(0.1)), null);
  assert.equal(segmenter.active, true);
  assert.equal(segmenter.push(new Float32Array(40)), null);
  assert.deepEqual(segmenter.lastFinish, {
    accepted: false,
    reason: "voiced duration below minimum",
    durationSamples: 60,
    voicedSamples: 20,
  });
});

test("overlapping dictation chunks merge without repeating boundary words", () => {
  assert.equal(
    mergeTranscriptChunks("Open the calendar and review", "calendar and review the new invite."),
    "Open the calendar and review the new invite.",
  );
  assert.equal(mergeTranscriptChunks("Send to Rahul", "Rahul"), "Send to Rahul");
  assert.equal(mergeTranscriptChunks("नमस्ते दुनिया", "दुनिया फिर मिलेंगे"), "नमस्ते दुनिया फिर मिलेंगे");
});

test("voice activity segmenter retains complete utterances beyond the old 18-second limit", () => {
  const segmenter = new VoiceActivitySegmenter({
    sampleRate: 1000,
    threshold: 0.05,
    onsetMs: 0,
    silenceMs: 500,
    minimumMs: 140,
    maximumMs: 30000,
    adaptive: false,
  });
  let utterance;
  for (let second = 0; second < 30; second += 1) {
    utterance = segmenter.push(new Float32Array(1000).fill(0.1)) || utterance;
    if (second < 29) {
      assert.equal(utterance, undefined);
    }
  }
  assert.equal(utterance.length, 30000);
});

test("short, low-level wake speech survives VAD and transcript gating", () => {
  const segmenter = new VoiceActivitySegmenter({ sampleRate: 16000, silenceMs: 100 });
  let utterance;
  for (let frame = 0; frame < 24; frame += 1) {
    const samples = new Float32Array(160);
    for (let index = 0; index < samples.length; index += 1) {
      const time = (frame * samples.length + index) / 16000;
      const envelope = 0.035 + 0.018 * Math.sin(2 * Math.PI * 4 * time);
      samples[index] = envelope * Math.sin(2 * Math.PI * 180 * time);
    }
    utterance = segmenter.push(samples) || utterance;
  }
  for (let frame = 0; frame < 10; frame += 1) {
    utterance = segmenter.push(new Float32Array(160)) || utterance;
  }
  assert.ok(utterance);
  assert.ok(utterance.length >= 16000 * 0.25);
  assert.equal(isSpeechLikeAudio(utterance), true);
  assert.equal(isValidTranscript("Hey Lisa"), true);
  assert.equal(resolveConversationCommand("Hey Lisa", false), "");
});

test("quiet speech down to 200 ms passes speech filtering and gets gentle gain", () => {
  const quietSpeech = new Float32Array(3200);
  for (let index = 0; index < quietSpeech.length; index += 1) {
    const time = index / 16000;
    const envelope = 0.022 + 0.006 * Math.sin(2 * Math.PI * 4 * time);
    quietSpeech[index] = envelope * Math.sin(2 * Math.PI * 180 * time);
  }
  assert.equal(isSpeechLikeAudio(quietSpeech), true);
  const prepared = require("./voice-core.js").prepareSpeechAudio(quietSpeech);
  assert.ok(Math.abs(prepared[2405]) > Math.abs(quietSpeech[5]) * 1.8);
});

test("suspended microphone AudioContext is resumed and invalid state is surfaced", async () => {
  const context = {
    state: "suspended",
    sampleRate: 48000,
    resume: async function resume() {
      this.state = "running";
    },
  };
  assert.equal(await resumeAudioContext(context), 48000);
  await assert.rejects(
    resumeAudioContext({ state: "closed", sampleRate: 16000, resume: async () => {} }),
    /unavailable or closed/,
  );
  await assert.rejects(
    resumeAudioContext({ state: "suspended", sampleRate: 16000, resume: async () => {} }),
    /cannot proceed/,
  );
  await assert.rejects(
    resumeAudioContext({ state: "suspended", sampleRate: 16000, resume: () => new Promise(() => {}) }, 5),
    /resume timed out/,
  );
});

test("transcription failures are not replaced with the standby status", () => {
  assert.equal(shouldRestoreListeningStatus({
    listening: true,
    voiceState: "Error",
    processing: false,
    failed: true,
  }), false);
  assert.equal(shouldRestoreListeningStatus({
    listening: true,
    voiceState: "Thinking",
    processing: false,
    failed: false,
  }), true);
});

test("microphone capture recovery uses default input and bounded retry", () => {
  const { getCaptureRecoveryPlan } = require("./voice-core.js");
  assert.deepEqual(getCaptureRecoveryPlan(), {
    shouldRetry: false,
    useDefaultDevice: false,
    delayMs: 0,
  });
  assert.deepEqual(getCaptureRecoveryPlan({ trackEnded: true }), {
    shouldRetry: true,
    useDefaultDevice: true,
    delayMs: 500,
  });
  assert.deepEqual(getCaptureRecoveryPlan({ workletTimeout: true }), {
    shouldRetry: true,
    useDefaultDevice: false,
    delayMs: 750,
  });
  assert.deepEqual(getCaptureRecoveryPlan({ deviceUnavailable: true }), {
    shouldRetry: true,
    useDefaultDevice: true,
    delayMs: 500,
  });
});

test("microphone recovery backs off exponentially and caps its delay", () => {
  const { getCaptureRecoveryDelay } = require("./voice-core.js");
  assert.deepEqual([1, 2, 3, 4, 5, 8].map((attempt) => getCaptureRecoveryDelay(attempt)), [500, 1000, 2000, 4000, 8000, 15000]);
});

test("microphone permission and device failures show actionable guidance", () => {
  const { microphoneErrorHint } = require("./voice-core.js");
  assert.match(microphoneErrorHint({ name: "NotAllowedError" }), /Windows Privacy settings/u);
  assert.match(microphoneErrorHint({ name: "NotFoundError" }), /No microphone was found/u);
  assert.match(microphoneErrorHint({ name: "NotReadableError" }), /Close other apps/u);
});

test("voice onset detector requires sustained speech and resets on silence", () => {
  const detector = new VoiceOnsetDetector({
    sampleRate: 1000,
    threshold: 0.05,
    minimumMs: 100,
  });
  const speech = new Float32Array(50).fill(0.1);
  assert.equal(detector.push(speech), false);
  assert.equal(detector.push(speech), true);
  assert.equal(detector.push(speech), false);
  assert.equal(detector.push(new Float32Array(20)), false);
  assert.equal(detector.push(speech), false);
});

test("voice WAV encoding produces mono 16-bit PCM", () => {
  const wav = encodeWav(new Float32Array([-1, 0, 1]), 16000);
  const view = new DataView(wav);
  assert.equal(String.fromCharCode(...new Uint8Array(wav, 0, 4)), "RIFF");
  assert.equal(String.fromCharCode(...new Uint8Array(wav, 8, 4)), "WAVE");
  assert.equal(view.getUint16(22, true), 1);
  assert.equal(view.getUint16(34, true), 16);
  assert.equal(view.getInt16(44, true), -32768);
  assert.equal(view.getInt16(48, true), 32767);
});

test("PCM16 round-trips float samples for Gemini Live audio", () => {
  const samples = new Float32Array([-1, -0.5, 0, 0.5, 1]);
  const encoded = encodePcm16(samples);
  assert.equal(encoded.byteLength, samples.length * 2);
  const decoded = decodePcm16(encoded);
  assert.equal(decoded.length, samples.length);
  for (let index = 0; index < samples.length; index += 1) {
    assert.ok(Math.abs(decoded[index] - samples[index]) < 0.0001);
  }
  assert.throws(() => decodePcm16(new ArrayBuffer(3)), /even number of bytes/);
});

test("voice engine preference accepts auto, offline, and online", () => {
  assert.equal(normalizeVoicePreferences({}).voiceEngine, "auto");
  assert.equal(normalizeVoicePreferences({ voiceEngine: "offline" }).voiceEngine, "offline");
  assert.equal(normalizeVoicePreferences({ voiceEngine: "gemini" }).voiceEngine, "online");
  assert.equal(normalizeVoicePreferences({ voiceEngine: "bogus" }).voiceEngine, "auto");
  assert.equal(updateVoicePreference({ voiceEngine: "auto" }, "voiceEngine", "online").voiceEngine, "online");
  assert.throws(() => updateVoicePreference({ voiceEngine: "auto" }, "voiceEngine", "bogus"));
});

test("Auto mode falls back to Shruti after Gemini failure without changing explicit modes", () => {
  assert.equal(shouldUseGemini("auto", true, false), true);
  assert.equal(shouldUseGemini("auto", true, true), false);
  assert.equal(shouldUseGemini("auto", false, false), false);
  assert.equal(shouldUseGemini("online", false, true), true, "Online reports Gemini failure instead of using Shruti");
  assert.equal(shouldUseGemini("offline", true, false), false);
});

test("audio resampling and echo detection handle supported speech input", () => {
  const input = new Float32Array([0, 1, 0, -1]);
  assert.equal(resampleTo16k(input, 32000).length, 2);
  const nativeRateSpeech = Float32Array.from(
    { length: 4800 },
    (_, index) => 0.1 * Math.sin(2 * Math.PI * 440 * index / 48000),
  );
  const resampledSpeech = resampleTo16k(nativeRateSpeech, 48000);
  assert.equal(resampledSpeech.length, 1600);
  assert.ok(analyzeAudio(resampledSpeech).rms > 0.06);
  assert.equal(resemblesEcho("Your reminder is ready", "Your reminder is ready now"), true);
  assert.equal(resemblesEcho("Cancel that", "Your reminder is ready now"), false);
});

test("streaming speech speaks complete sentences early and drains the bounded queue", async () => {
  const spoken = [];
  let releaseFirst;
  const queue = new StreamingSpeechQueue({
    speak: (sentence) => {
      spoken.push(sentence);
      if (spoken.length === 1) {
        return new Promise((resolve) => {
          releaseFirst = resolve;
        });
      }
      return Promise.resolve();
    },
  });
  queue.push("First sentence. ");
  assert.deepEqual(spoken, ["First sentence."]);
  queue.push("Second sentence!");
  const finished = queue.finish();
  releaseFirst();
  await finished;
  assert.deepEqual(spoken, ["First sentence.", "Second sentence!"]);
});

test("interrupting streaming speech clears queued sentences and cancels active playback", async () => {
  const spoken = [];
  let releaseSpeech;
  let interruptCount = 0;
  const queue = new StreamingSpeechQueue({
    speak: (sentence) => {
      spoken.push(sentence);
      return new Promise((resolve) => {
        releaseSpeech = resolve;
      });
    },
    interrupt: () => {
      interruptCount += 1;
      releaseSpeech();
    },
  });
  queue.push("First. ");
  queue.push("Second. ");
  const finished = queue.finish();
  queue.cancel();
  await finished;
  assert.deepEqual(spoken, ["First."]);
  assert.equal(interruptCount, 1);
});

test("streaming speech queue reports its capacity limit instead of dropping text silently", () => {
  const errors = [];
  const queue = new StreamingSpeechQueue({
    speak: async () => {},
    onError: (error) => errors.push(error.message),
    maxQueuedCharacters: 8,
  });
  assert.equal(queue.push("a response that is too long"), false);
  assert.deepEqual(errors, ["Speech queue limit reached; remaining text is available on screen."]);
});

test("streaming speech queue enforces sentence capacity when flushing its final buffer", async () => {
  const spoken = [];
  const errors = [];
  let releaseSpeech;
  const queue = new StreamingSpeechQueue({
    speak: (sentence) => {
      spoken.push(sentence);
      return new Promise((resolve) => {
        releaseSpeech = resolve;
      });
    },
    interrupt: () => releaseSpeech(),
    onError: (error) => errors.push(error.message),
    maxSentences: 1,
  });
  queue.push("First. ");
  queue.push("Second sentence");
  await queue.finish();
  assert.deepEqual(spoken, ["First."]);
  assert.deepEqual(errors, ["Speech queue limit reached; remaining text is available on screen."]);
});

test("multilingual transcripts are preserved and filtered for invalid or repeated hallucinations", () => {
  const original = "  हे लीसा,   कैलेंडर खोलो  ";
  assert.equal(normalizeCommand(original), "हे लीसा, कैलेंडर खोलो");
  assert.equal(isValidTranscript(original), true);
  assert.equal(isValidTranscript("thanks for watching"), false);
  assert.equal(isValidTranscript("lisa lisa lisa"), false);
  assert.equal(isDuplicateTranscript("Open calendar", "open calendar.", 500), true);
  assert.equal(isDuplicateTranscript("Open calendar", "open calendar", 3000), false);
});

test("Bye enters standby while awake and remains distinct from ambient chatter", () => {
  assert.equal(isValidTranscript("Bye"), true);
  assert.equal(isValidTranscript("Goodbye, Lisa"), true);
  assert.equal(isStandbyPhrase("Bye"), true);
  assert.equal(isStandbyPhrase("Goodbye Lisa"), true);
  assert.equal(isStandbyPhrase("by the way"), false);
  assert.equal(isStandbyPhrase("buy"), false);
});

test("an awake clap session accepts supported commands without a repeated wake phrase", () => {
  const { shouldAcceptHandsFreeCommand } = require("./voice-core.js");
  assert.equal(shouldAcceptHandsFreeCommand("open notepad", true, {
    requireWakeTrigger: true,
    communicationMode: "one-way",
  }), true);
  assert.equal(shouldAcceptHandsFreeCommand("random background chatter", true, {
    requireWakeTrigger: true,
    communicationMode: "one-way",
  }), false);
});

test("audio diagnostics reject silence and steady tones while retaining speech-like audio", () => {
  const silence = new Float32Array(16000);
  const tone = new Float32Array(16000);
  const speechLike = new Float32Array(16000);
  for (let index = 0; index < tone.length; index += 1) {
    const time = index / 16000;
    tone[index] = 0.1 * Math.sin(2 * Math.PI * 200 * time);
    const envelope = 0.1 + 0.04 * Math.sin(2 * Math.PI * 4 * time);
    speechLike[index] = envelope * Math.sin(2 * Math.PI * 180 * time);
  }
  assert.equal(analyzeAudio(silence).decibels, -Infinity);
  assert.equal(isSpeechLikeAudio(silence), false);
  assert.equal(isSpeechLikeAudio(tone), false);
  assert.equal(isSpeechLikeAudio(speechLike), true);
});

test("proactive communication respects quiet hours, do-not-disturb, preferences, and cooldowns", () => {
  const preferences = normalizeVoicePreferences({});
  assert.equal(preferences.requireClapWake, false);
  assert.equal(preferences.transcriptionVocabulary, "");
  assert.equal(preferences.preRollMs, 320);
  assert.equal(preferences.postRollMs, 450);
  assert.equal(normalizeVoicePreferences({ requireWakeWord: false }).requireClapWake, false);
  assert.equal(normalizeVoicePreferences({ requireClapWake: false }).requireClapWake, false);
  assert.equal(
    normalizeVoicePreferences({ transcriptionVocabulary: "Ashish,\nVS Code" }).transcriptionVocabulary,
    "Ashish, VS Code",
  );
  assert.equal(isWithinQuietHours(new Date(2026, 0, 1, 23, 0), "22:00", "08:00"), true);
  assert.equal(isWithinQuietHours(new Date(2026, 0, 1, 12, 0), "22:00", "08:00"), false);
  assert.equal(shouldSpeakProactive(preferences, "task", new Date(2026, 0, 1, 12, 0)), true);
  const suggestionStarted = new Date(2026, 0, 1, 12, 0).getTime();
  assert.equal(shouldSpeakProactive(preferences, "suggestion", new Date(2026, 0, 1, 12, 30), suggestionStarted), true);
  assert.equal(shouldSpeakProactive(preferences, "suggestion", new Date(2026, 0, 1, 12, 10), suggestionStarted), false);
  assert.equal(shouldSpeakProactive({ ...preferences, doNotDisturb: true }, "reminder"), false);
  assert.throws(() => updateVoicePreference(preferences, "quietHoursStart", "25:00"), /Invalid value/);
  assert.throws(() => updateVoicePreference(preferences, "transcriptionVocabulary", "x".repeat(257)), /Invalid value/);
  assert.throws(() => updateVoicePreference(preferences, "preRollMs", 99), /Invalid value/);
  assert.equal(updateVoicePreference(preferences, "postRollMs", 700).postRollMs, 700);
  assert.match(completionSuggestion({ description: "Create website", output: "Created website folder." }), /review or open/);
  assert.equal(completionSuggestion({ description: "Reminder: stand up", output: "Completed." }), "");
});

test("continuous adaptive VAD supports incremental peekAudio and incomplete transcript gating", () => {
  const segmenter = new VoiceActivitySegmenter({
    sampleRate: 1000,
    threshold: 0.015,
    silenceMs: 200,
    minimumMs: 100,
    preRollMs: 50,
    adaptive: true,
  });
  // Background ambient noise elevates threshold adaptively
  for (let i = 0; i < 15; i += 1) {
    segmenter.push(new Float32Array(50).fill(0.01));
  }
  assert.ok(segmenter.threshold >= 0.015);
  // Active speech triggers peekAudio without ending the segment
  segmenter.push(new Float32Array(120).fill(0.15));
  const partial = segmenter.peekAudio();
  assert.ok(partial && partial.length >= 120);
  const done = segmenter.push(new Float32Array(200).fill(0));
  assert.ok(done && done.length >= 320);

  assert.equal(isCompleteCommandTranscript("open"), false);
  assert.equal(isCompleteCommandTranscript("send message to"), false);
  assert.equal(isCompleteCommandTranscript("move this file to"), false);
  assert.equal(isCompleteCommandTranscript("open notepad"), true);
  assert.equal(isCompleteCommandTranscript("chrome kholo"), true);
  assert.equal(isCompleteCommandTranscript("stop"), true);
});

test("dual communication mode, audio ducking preference, conversational detection, and media lyric suppression", () => {
  const {
    isConversationalPrompt,
    resemblesPlayingMedia,
  } = require("./voice-core.js");

  const defaults = normalizeVoicePreferences({});
  assert.equal(defaults.communicationMode, "two-way");
  assert.equal(normalizeVoicePreferences({ communicationMode: "one-way" }).communicationMode, "two-way");
  assert.equal(normalizeVoicePreferences({ communicationMode: "one-way", communicationModeExplicit: true }).communicationMode, "one-way");
  assert.equal(defaults.duckAudioOnVoice, true);

  const twoWay = updateVoicePreference(defaults, "communicationMode", "two-way");
  assert.equal(twoWay.communicationMode, "two-way");
  assert.equal(twoWay.communicationModeExplicit, true);
  assert.throws(() => updateVoicePreference(defaults, "communicationMode", "invalid"), /Invalid value/);

  assert.equal(isConversationalPrompt("who is Albert Einstein"), true);
  assert.equal(isConversationalPrompt("what is the weather?"), true);
  assert.equal(isConversationalPrompt("open notepad"), false);
  assert.equal(isConversationalPrompt("play blinding lights on youtube"), false);

  const playingSession = { status: "Playing", title: "Blinding Lights Official Video", artist: "The Weeknd" };
  assert.equal(resemblesPlayingMedia("blinding lights weeknd", playingSession), true);
  assert.equal(resemblesPlayingMedia("pause music", playingSession), false);
  assert.equal(resemblesPlayingMedia("lisa blinding lights", playingSession), false);
  assert.equal(resemblesPlayingMedia("blinding lights weeknd", { status: "Paused", title: "Blinding Lights" }), false);

  const seg = new VoiceActivitySegmenter({ sampleRate: 1000, threshold: 0.012, adaptive: false });
  seg.setMediaPlaying(true);
  assert.ok(seg.threshold >= 0.006);
  // Low speaker bleed under elevated threshold does not activate VAD
  assert.equal(seg.push(new Float32Array(50).fill(0.018)), null);
  assert.equal(seg.active, false);
});

test("prepareSpeechAudio pads margins without amplifying background noise", () => {
  const {
    prepareSpeechAudio,
    resampleTo16k,
    shouldAcceptHandsFreeCommand,
    isValidTranscript,
    VoiceActivitySegmenter,
  } = require("./voice-core.js");
  // Downsample 48 kHz -> 16 kHz with box averaging
  const input48k = new Float32Array(4800).fill(0.05);
  const out16k = resampleTo16k(input48k, 48000);
  assert.equal(out16k.length, 1600);
  assert.ok(Math.abs(out16k[0] - 0.05) < 1e-5);

  // Soft voice (>= 0.04 peak) gets gentle boost + 150ms silent margins
  const voice = new Float32Array(1600);
  for (let i = 0; i < voice.length; i += 1) {
    voice[i] = 0.05 * Math.sin((2 * Math.PI * 220 * i) / 16000);
  }
  const prepared = prepareSpeechAudio(voice, 16000);
  assert.equal(prepared.length, 1600 + 2400 * 2);
  assert.equal(prepared[0], 0);
  assert.equal(prepared[prepared.length - 1], 0);
  assert.ok(Math.abs(prepared[2400 + 5]) > Math.abs(voice[5]) * 1.8);

  // Low ambient noise (< 0.04 peak) is NOT amplified
  const noise = new Float32Array(1600).fill(0.015);
  const preparedNoise = prepareSpeechAudio(noise, 16000);
  assert.ok(Math.abs(preparedNoise[2400] - 0.015) < 1e-5);

  // Sustained onset filter ignores single 30ms transient clicks
  const onsetSeg = new VoiceActivitySegmenter({ sampleRate: 1000, threshold: 0.02, onsetMs: 90, adaptive: false });
  assert.equal(onsetSeg.push(new Float32Array(30).fill(0.2)), null);
  assert.equal(onsetSeg.active, false);
  assert.equal(onsetSeg.push(new Float32Array(30).fill(0.0)), null);
  assert.equal(onsetSeg.push(new Float32Array(100).fill(0.2)), null);
  assert.equal(onsetSeg.active, true);

  // Reject speech-recognition foreign-script / bracketed hallucinations while keeping Hindi & English
  assert.equal(isValidTranscript("[Music]"), false);
  assert.equal(isValidTranscript("ご視聴ありがとうございました"), false);
  assert.equal(isValidTranscript("Спасибо за просмотр"), false);
  assert.equal(isValidTranscript("नोटपैड खोलो"), true);

  // Hands-free accepts actionable commands and wake-prefixed prompts, rejects stray room chatter
  assert.equal(shouldAcceptHandsFreeCommand("open notepad", false), true);
  assert.equal(shouldAcceptHandsFreeCommand("whatsapp kholo", false), true);
  assert.equal(shouldAcceptHandsFreeCommand("the keys are on the table", false), false);
  assert.equal(shouldAcceptHandsFreeCommand("who is Albert Einstein", true), true);
  assert.equal(
    shouldAcceptHandsFreeCommand(
      "bowling kage do my advertisements prad disturbance prediction hat smiling",
      true,
    ),
    false,
  );
  assert.equal(
    shouldAcceptHandsFreeCommand(
      "bowling kage do my advertisements prad disturbance yaya prediction can i tell you minimize these sentence",
      true,
    ),
    false,
  );
  assert.equal(shouldAcceptHandsFreeCommand("open notepad", false, { requireWakeTrigger: true }), false);
});

test("bandlimited 48 kHz to 16 kHz resampling rejects frequencies above the target Nyquist rate", () => {
  const input = Float32Array.from({ length: 48000 }, (_, index) => Math.sin(2 * Math.PI * 10000 * index / 48000));
  const output = resampleTo16k(input, 48000);
  const rms = Math.sqrt(output.slice(200, -200).reduce((sum, sample) => sum + sample * sample, 0) / (output.length - 400));
  assert.ok(rms < 0.02, `10 kHz alias RMS was ${rms}`);
});

test("streaming bandlimited resampler preserves a continuous 16 kHz stream", () => {
  const { StreamingResampler } = require("./voice-core.js");
  const source = Float32Array.from({ length: 4800 }, (_, index) => Math.sin(2 * Math.PI * 1000 * index / 48000));
  const resampler = new StreamingResampler(48000, 16000);
  const chunks = [];
  for (let offset = 0; offset < source.length; offset += 480) chunks.push(resampler.push(source.subarray(offset, offset + 480)));
  chunks.push(resampler.flush());
  const result = Float32Array.from(chunks.flatMap((chunk) => Array.from(chunk)));
  assert.ok(Math.abs(result.length - 1600) <= 1);
  const rms = Math.sqrt(result.slice(100, -100).reduce((sum, sample) => sum + sample * sample, 0) / (result.length - 200));
  assert.ok(rms > 0.65 && rms < 0.75);
});

test("adaptive VAD detects speech around the reported -53 dBFS microphone level", () => {
  const { VoiceActivitySegmenter } = require("./voice-core.js");
  const segmenter = new VoiceActivitySegmenter({
    sampleRate: 48000,
    threshold: 0.002,
    onsetMs: 60,
    adaptive: true,
  });
  const quietSpeech = new Float32Array(960).fill(0.00225);
  segmenter.push(quietSpeech);
  segmenter.push(quietSpeech);
  segmenter.push(quietSpeech);
  assert.equal(segmenter.active, true);
});

test("assistant interruption recognizes Gemini playback while local TTS is idle", () => {
  const { isAssistantAudioPlaying } = require("./voice-core.js");
  assert.equal(isAssistantAudioPlaying({ ttsSpeaking: false, providerLive: true, voiceState: "Speaking" }), true);
  assert.equal(isAssistantAudioPlaying({ ttsSpeaking: false, providerLive: true, voiceState: "Listening" }), false);
  assert.equal(isAssistantAudioPlaying({ ttsSpeaking: true, providerLive: false, voiceState: "Speaking" }), true);
});

test("adaptive VAD has a lower release threshold to avoid speech-boundary chatter", () => {
  const segmenter = new VoiceActivitySegmenter({ sampleRate: 1000, threshold: 0.02, adaptive: false, minimumMs: 10, silenceMs: 100 });
  segmenter.push(new Float32Array(20).fill(0.03));
  assert.equal(segmenter.active, true);
  assert.equal(segmenter.push(new Float32Array(20).fill(0.015)), null);
  assert.equal(segmenter.active, true);
  assert.equal(segmenter.releaseThreshold, 0.0144);
});

test("Shruti benchmark computes Unicode-aware word and character error rates", () => {
  const { score } = require("./voice-benchmark.cjs");
  assert.deepEqual(score("नमस्ते Lisa", "नमस्ते lisa!"), { wer: 0, cer: 0, referenceWords: 2 });
  const error = score("open calendar", "open camera");
  assert.equal(error.wer, 0.5);
  assert.ok(error.cer > 0);
});

test("hands-free voice gating accepts natural-language personal memory commands", () => {
  const { shouldAcceptHandsFreeCommand } = require("./voice-core.js");
  for (const cmd of [
    "Remember that I prefer Rust for systems programming",
    "Remember this: I am building Project Nova",
    "What do you know about me?",
    "Show my profile",
    "Show my skills",
    "Show my projects",
    "Show previous decisions",
    "What did we discuss about my project Nova?",
    "Update my information: Nova to distributed desktop agent",
    "Correct this memory: Nova to local desktop agent",
    "Forget this information: Nova",
    "Show everything connected to Nova",
    "Pending memory approvals",
    "Approve memory abc-123",
    "Reject memory abc-123",
  ]) {
    assert.equal(
      shouldAcceptHandsFreeCommand(cmd, false, { requireWakeTrigger: false, communicationMode: "one-way" }),
      true,
      `expected one-way hands-free voice gating to accept: ${cmd}`,
    );
  }
  // Casual non-command chatter must still be ignored
  assert.equal(
    shouldAcceptHandsFreeCommand("yeah I had lunch earlier today", false, { requireWakeTrigger: false, communicationMode: "one-way" }),
    false,
  );
});
