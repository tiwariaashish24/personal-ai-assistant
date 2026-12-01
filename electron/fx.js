/* JARVIS glowdots layer: clean 360-rotating dot sphere + minimal HUD drawer. */
(function () {
  "use strict";

  var glowdots = window.GLOWDOTS;
  if (!glowdots || typeof glowdots.sphere !== "function") {
    document.body.classList.add("fx-unavailable");
    return;
  }

  var PALETTES = {
    idle: ["#0c4a6e", "#0284c7", "#38bdf8", "#bae6fd"],
    awake: ["#0369a1", "#0ea5e9", "#38e1ff", "#e0f2fe"],
    clapAwake: ["#92400e", "#d97706", "#fbbf24", "#fef3c7"],
    alert: ["#0369a1", "#0ea5e9", "#7dd3fc", "#f0f9ff"]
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
    var listening = document.body.classList.contains("is-listening");
    var awake = document.body.classList.contains("is-awake");
    var userSpeaking = document.body.classList.contains("is-user-speaking");
    var hasActiveTasks = document.body.classList.contains("has-active-tasks");
    var hasPendingPerms = document.body.classList.contains("has-pending-permission");

    var palette = PALETTES.idle;
    var intensity = 1.05;
    var bloom = 0.35;
    var rotationSpeed = 0.03;
    var scale = 1.18;
    var target = "sphere";

    if (listening || awake) {
      palette = PALETTES.awake;
      intensity = 1.15;
      bloom = 0.42;
    }
    if (userSpeaking || state === "command-detected") {
      palette = PALETTES.awake;
      intensity = 1.38;
      bloom = 0.52;
      rotationSpeed = 0.045;
    }
    if (hasActiveTasks || state === "thinking" || state === "executing" || state === "working-in-background" || execState === "running" || execState === "pending") {
      palette = PALETTES.alert;
      intensity = userSpeaking ? 1.48 : 1.3;
      bloom = 0.5;
      rotationSpeed = 0.05;
    }
    if (hasPendingPerms) {
      palette = PALETTES.alert;
      intensity = 1.45;
      bloom = 0.55;
    } else if (execState === "completed") {
      palette = PALETTES.awake;
      intensity = 1.32;
      bloom = 0.48;
    } else if (state === "error" || state === "offline" || execState === "failed") {
      intensity = 0.78;
      bloom = 0.24;
    } else if (state === "stopped") {
      intensity = 0.9;
      bloom = 0.28;
    }
    if (awake && !hasPendingPerms && !hasActiveTasks &&
      state !== "error" && state !== "offline" && state !== "stopped") {
      palette = PALETTES.clapAwake;
      intensity = 1.28;
      bloom = 0.56;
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
        size: 1.85,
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
      attributeFilter: ["data-voice-state", "data-exec-state", "class"]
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
