/* JARVIS glowdots layer: clean 360-rotating dot sphere + minimal HUD drawer. */
(function () {
  "use strict";

  var glowdots = window.GLOWDOTS;
  if (!glowdots || typeof glowdots.sphere !== "function") {
    document.body.classList.add("fx-unavailable");
    return;
  }

  var PALETTES = {
    standby: ["#0b102b", "#312e81", "#6366f1", "#e0e7ff"],
    waking: ["#9a3412", "#ea580c", "#fbbf24", "#fff7ed"],
    listening: ["#064e3b", "#0f766e", "#2dd4bf", "#ccfbf1"],
    hearing: ["#075985", "#0284c7", "#38bdf8", "#eff6ff"],
    executing: ["#14532d", "#16a34a", "#4ade80", "#f0fdf4"],
    goodbye: ["#881337", "#db2777", "#fb7185", "#fff1f2"],
    alert: ["#7f1d1d", "#dc2626", "#f87171", "#fee2e2"]
  };

  var core = null;
  var morphTarget = null;
  var pendingMorphTarget = null;
  var morphPending = false;

  function safeUpdate(instance, options) {
    if (!instance) {
      return;
    }
    try {
      instance.update(options);
    } catch (error) {
      console.warn("[fx] update failed:", error);
    }
  }

  function safeMorph(instance, target) {
    if (!instance || morphTarget === target) {
      return;
    }
    if (morphPending) {
      pendingMorphTarget = target;
      return;
    }
    morphPending = true;
    morphTarget = target;
    Promise.resolve(instance.morphTo(target, { duration: 0.75 })).catch(function () {
      morphTarget = null;
    }).finally(function () {
      morphPending = false;
      if (pendingMorphTarget && pendingMorphTarget !== morphTarget) {
        var next = pendingMorphTarget;
        pendingMorphTarget = null;
        safeMorph(instance, next);
      } else {
        pendingMorphTarget = null;
      }
    });
  }

  function applyVoiceState() {
    var state = document.body.dataset.voiceState || "";
    var execState = document.body.dataset.execState || "";
    var phase = document.body.dataset.visualizerPhase || "";
    var listening = document.body.classList.contains("is-listening");
    var awake = document.body.classList.contains("is-awake");
    var userSpeaking = document.body.classList.contains("is-user-speaking");
    var hasActiveTasks = document.body.classList.contains("has-active-tasks");
    var hasPendingPerms = document.body.classList.contains("has-pending-permission");

    var palette = PALETTES.standby;
    var intensity = 0.9;
    var bloom = 0.28;
    var rotationSpeed = 0.025;
    var scale = 1.18;
    var target = "sphere";

    if (phase === "goodbye") {
      palette = PALETTES.goodbye;
      intensity = 1.38;
      bloom = 0.62;
      rotationSpeed = 0.06;
    } else if (hasPendingPerms) {
      palette = PALETTES.alert;
      intensity = 1.45;
      bloom = 0.55;
    } else if (state === "error" || state === "offline" || execState === "failed") {
      palette = PALETTES.alert;
      intensity = 0.88;
      bloom = 0.3;
    } else if (hasActiveTasks || state === "thinking" || state === "executing" ||
      state === "speaking" || state === "working-in-background" ||
      execState === "running" || execState === "pending") {
      palette = PALETTES.executing;
      intensity = 1.42;
      bloom = 0.58;
      rotationSpeed = 0.055;
    } else if (userSpeaking || state === "command-detected") {
      palette = PALETTES.hearing;
      intensity = 1.32;
      bloom = 0.52;
      rotationSpeed = 0.05;
    } else if (phase === "waking") {
      palette = PALETTES.waking;
      intensity = 1.38;
      bloom = 0.6;
      rotationSpeed = 0.06;
    } else if (state === "stopped") {
      palette = PALETTES.alert;
      intensity = 0.95;
      bloom = 0.32;
    } else if (awake) {
      palette = PALETTES.listening;
      intensity = 1.16;
      bloom = 0.44;
    } else if (listening) {
      palette = PALETTES.standby;
      intensity = 1;
      bloom = 0.32;
    }

    safeUpdate(core, {
      palette: palette,
      intensity: intensity,
      bloom: bloom,
      bloomRadius: 6,
      rotationSpeed: rotationSpeed,
      scale: scale
    });
    safeMorph(core, target);
  }

  function init() {
    try {
      core = glowdots.sphere("#fx-orb", {
        count: 20000,
        size: 2.2,
        scale: 1.18,
        intensity: 1.1,
        softness: 0.45,
        dust: 0,
        palette: PALETTES.idle,
        rotationSpeed: 0.03,
        idleMotion: false,
        tilt: 0.18,
        interaction: "repel",
        interactionRadius: 0.6,
        interactionStrength: 0.45,
        clickBurst: false,
        bloom: 0.35,
        bloomRadius: 6,
        entranceDuration: 1.0,
        adaptive: true,
        pauseOffscreen: false,
        seed: 1337
      });

      if (!core.canvas) {
        throw new Error("glowdots could not acquire a WebGL canvas");
      }
    } catch (error) {
      console.warn("[fx] glowdots init failed:", error);
      document.body.classList.add("fx-unavailable");
      if (core) {
        try { core.destroy(); } catch (_) { }
      }
      core = null;
      return;
    }

    var observer = new MutationObserver(applyVoiceState);
    observer.observe(document.body, {
      attributes: true,
      attributeFilter: ["data-voice-state", "data-exec-state", "data-visualizer-phase", "class"]
    });
    applyVoiceState();

    window.addEventListener("pagehide", function () {
      observer.disconnect();
      if (core) { core.destroy(); }
    });

    // Minimal HUD drawer controller for footer/topbar toggles
    var drawer = document.getElementById("hud-drawer");
    var closeBtn = document.getElementById("hud-drawer-close");
    var integrationsBtn = document.getElementById("integrations-button");

    function openDrawerTab(tabName) {
      if (!drawer) { return; }
      drawer.hidden = false;
      document.querySelectorAll("[data-drawer-tab]").forEach(function (btn) {
        btn.classList.toggle("is-active", btn.dataset.drawerTab === tabName);
      });
      document.querySelectorAll("[data-drawer-pane]").forEach(function (pane) {
        var match = pane.dataset.drawerPane === tabName;
        pane.hidden = !match;
        pane.classList.toggle("is-active", match);
      });
    }

    document.querySelectorAll("[data-open-drawer]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        var target = btn.dataset.openDrawer;
        if (drawer && !drawer.hidden) {
          var activeBtn = document.querySelector("[data-drawer-tab].is-active");
          if (activeBtn && activeBtn.dataset.drawerTab === target) {
            drawer.hidden = true;
            return;
          }
        }
        openDrawerTab(target);
      });
    });

    document.querySelectorAll("[data-drawer-tab]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        openDrawerTab(btn.dataset.drawerTab);
      });
    });

    if (closeBtn && drawer) {
      closeBtn.addEventListener("click", function () {
        drawer.hidden = true;
      });
    }

    if (integrationsBtn) {
      integrationsBtn.addEventListener("click", function () {
        openDrawerTab("apps");
      });
    }

    initGoldenOrbSparks();
  }

  function initGoldenOrbSparks() {
    var canvas = document.getElementById("fx-golden-sparks");
    if (!canvas) { return; }
    var ctx = canvas.getContext("2d");
    if (!ctx) { return; }

    var dpr = Math.min(window.devicePixelRatio || 1, 2);
    var size = 388;
    function resize() {
      dpr = Math.min(window.devicePixelRatio || 1, 2);
      var rect = canvas.getBoundingClientRect();
      size = Math.max(200, Math.round(rect.width || 388));
      canvas.width = Math.floor(size * dpr);
      canvas.height = Math.floor(size * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    }
    resize();
    window.addEventListener("resize", resize);

    var sparks = [];
    var maxSparks = 14;
    var lastSpawn = 0;

    function spawnSpark(now) {
      if (sparks.length >= maxSparks) { return; }
      var angle = Math.random() * Math.PI * 2;
      var cx = size * 0.5;
      var cy = size * 0.5;
      var radius = size * 0.34;
      var speed = 0.28 + Math.random() * 0.42;
      sparks.push({
        x: cx + Math.cos(angle) * radius,
        y: cy + Math.sin(angle) * radius,
        vx: Math.cos(angle) * speed,
        vy: Math.sin(angle) * speed - 0.12,
        life: 0,
        maxLife: 1300 + Math.random() * 900,
        radius: 1.2 + Math.random() * 1.4,
        born: now
      });
    }

    var rafId = 0;
    function render(now) {
      rafId = window.requestAnimationFrame(render);
      ctx.clearRect(0, 0, size, size);

      if (now - lastSpawn > 190) {
        lastSpawn = now;
        spawnSpark(now);
      }

      ctx.save();
      ctx.globalCompositeOperation = "lighter";
      for (var i = sparks.length - 1; i >= 0; i -= 1) {
        var s = sparks[i];
        var age = now - s.born;
        if (age >= s.maxLife) {
          sparks.splice(i, 1);
          continue;
        }
        s.x += s.vx;
        s.y += s.vy;
        var progress = age / s.maxLife;
        var alpha = progress < 0.2 ? progress / 0.2 : 1 - (progress - 0.2) / 0.8;
        ctx.beginPath();
        ctx.arc(s.x, s.y, s.radius, 0, Math.PI * 2);
        ctx.fillStyle = "rgba(253, 224, 71, " + (alpha * 0.85).toFixed(3) + ")";
        ctx.shadowColor = "#fbbf24";
        ctx.shadowBlur = 10;
        ctx.fill();
      }
      ctx.restore();
    }
    rafId = window.requestAnimationFrame(render);

    window.addEventListener("pagehide", function () {
      window.cancelAnimationFrame(rafId);
      window.removeEventListener("resize", resize);
    });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
