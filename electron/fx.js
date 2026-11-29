/* JARVIS glowdots layer: GPU particle background + assistant core.
   Loaded as a classic script after vendor/glowdots/*.global.js. */
(function () {
  "use strict";

  var glowdots = window.GLOWDOTS;
  if (!glowdots || typeof glowdots.galaxy !== "function" || typeof glowdots.blackHole !== "function") {
    document.body.classList.add("fx-unavailable");
    return;
  }

  var PALETTES = {
    idle: ["#082f49", "#0e7490", "#22d3ee", "#a5f3fc"],
    awake: ["#1e1b4b", "#4f46e5", "#22d3ee", "#f0abfc"],
    alert: ["#7f1d1d", "#ea580c", "#fbbf24", "#fef3c7"]
  };

  var background = null;
  var core = null;
  var morphTarget = null;
  var morphPending = false;

  function safeUpdate(instance, options) {
    try {
      instance.update(options);
    } catch (error) {
      console.warn("[fx] update failed:", error);
    }
  }

  function safeMorph(instance, target) {
    if (!instance || morphPending || morphTarget === target) {
      return;
    }
    morphPending = true;
    morphTarget = target;
    Promise.resolve(instance.morphTo(target, { duration: 0.9 })).catch(function () {
      morphPending = false;
      morphTarget = null;
    }).finally(function () {
      morphPending = false;
    });
  }

  function applyVoiceState() {
    var state = document.body.dataset.voiceState || "";
    var listening = document.body.classList.contains("is-listening");
    var awake = document.body.classList.contains("is-awake");

    var palette = PALETTES.idle;
    var intensity = 1.0;
    var bloom = 0.35;
    var target = "blackHole";

    if (listening || awake) {
      palette = PALETTES.awake;
      intensity = 1.35;
      bloom = 0.5;
    }
    if (state === "speaking") {
      palette = PALETTES.alert;
      intensity = 1.6;
      bloom = 0.65;
      target = "pulsar";
    } else if (state === "thinking" || state === "working-in-background") {
      target = "lorenz";
    } else if (state === "error" || state === "offline") {
      intensity = 0.7;
      bloom = 0.25;
    }

    safeUpdate(core, {
      palette: palette,
      intensity: intensity,
      bloom: bloom,
      bloomRadius: 6
    });
    safeMorph(core, target);
    safeUpdate(background, {
      palette: palette,
      intensity: listening || awake ? 0.55 : 0.4,
      bloom: listening || awake ? 0.3 : 0.22
    });
  }

  function init() {
    try {
      background = glowdots.galaxy("#fx-background", {
        count: 36000,
        size: 1.5,
        intensity: 0.4,
        softness: 0.55,
        dust: 0.15,
        palette: PALETTES.idle,
        rotationSpeed: 0.03,
        tilt: 0.28,
        interaction: "none",
        idleMotion: true,
        bloom: 0.22,
        bloomRadius: 10,
        vignette: 0.25,
        adaptive: true,
        pauseOffscreen: false,
        seed: 20261129
      });

      core = glowdots.blackHole("#fx-orb", {
        count: 14000,
        size: 1.7,
        intensity: 1.1,
        softness: 0.5,
        palette: PALETTES.idle,
        rotationSpeed: 0.06,
        tilt: 0.35,
        interaction: "repel",
        interactionRadius: 0.6,
        interactionStrength: 0.5,
        clickBurst: true,
        bloom: 0.45,
        bloomRadius: 6,
        entranceDuration: 1.2,
        adaptive: true,
        pauseOffscreen: false,
        seed: 1337
      });

      if (!background.canvas || !core.canvas) {
        throw new Error("glowdots could not acquire a WebGL canvas");
      }
    } catch (error) {
      console.warn("[fx] glowdots init failed:", error);
      document.body.classList.add("fx-unavailable");
      if (background) {
        try { background.destroy(); } catch (_) {}
      }
      if (core) {
        try { core.destroy(); } catch (_) {}
      }
      background = null;
      core = null;
      return;
    }

    var observer = new MutationObserver(applyVoiceState);
    observer.observe(document.body, {
      attributes: true,
      attributeFilter: ["data-voice-state", "class"]
    });
    applyVoiceState();

    window.addEventListener("pagehide", function () {
      observer.disconnect();
      if (background) { background.destroy(); }
      if (core) { core.destroy(); }
    });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
