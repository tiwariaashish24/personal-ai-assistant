/* JARVIS nebula core: Three.js GPU particle sphere, GLSL shaders, bloom,
 * Web Audio FFT reactivity and cinematic state machine.
 * Rendering, audio analysis and animation state are kept in separate
 * sections of this module; the mic capture pipeline lives in renderer.js
 * and exposes window.JarvisAudioTap (an AnalyserNode) while listening. */
import * as THREE from "./vendor/three/three.module.js";

"use strict";

/* ============================== audio analysis ============================== */

const audioTap = {
  analyser: null,
  freq: null,
  time: null,
  level: 0,
  bass: 0,
  mid: 0,
  treble: 0,
  peak: 0,
};

function sampleAudioTap() {
  const tap = window.JarvisAudioTap;
  if (!tap || tap.state !== "running") {
    audioTap.analyser = null;
    return { level: 0, bass: 0, mid: 0, treble: 0 };
  }
  if (audioTap.analyser !== tap) {
    audioTap.analyser = tap;
    const bins = tap.frequencyBinCount || 1024;
    audioTap.freq = new Uint8Array(bins);
    audioTap.time = new Uint8Array(tap.fftSize || 2048);
  }
  const analyser = audioTap.analyser;
  analyser.getByteFrequencyData(audioTap.freq);
  analyser.getByteTimeDomainData(audioTap.time);

  // RMS level from the time-domain signal (real microphone energy).
  let sum = 0;
  const td = audioTap.time;
  for (let i = 0; i < td.length; i += 4) {
    const v = (td[i] - 128) / 128;
    sum += v * v;
  }
  const rms = Math.sqrt(sum / (td.length / 4));
  const level = Math.min(1, rms * 6.5);

  // Band energies from the magnitude spectrum. Bin width depends on the
  // context sample rate; approximate bands in Hz: bass <250, mid <4000.
  const binHz = (analyser.context?.sampleRate || 48000) / analyser.fftSize;
  const bassEnd = Math.max(2, Math.min(audioTap.freq.length - 1, Math.round(250 / binHz)));
  const midEnd = Math.max(bassEnd + 1, Math.min(audioTap.freq.length - 1, Math.round(4000 / binHz)));
  const bandAvg = (from, to) => {
    let acc = 0;
    let n = 0;
    for (let i = from; i < to; i += 2) {
      acc += audioTap.freq[i];
      n += 1;
    }
    return n ? acc / n / 255 : 0;
  };
  const bass = bandAvg(2, bassEnd);
  const mid = bandAvg(bassEnd, midEnd);
  const treble = bandAvg(midEnd, Math.min(audioTap.freq.length, midEnd * 4));
  const peak = Math.max(level, bass * 0.9, mid * 0.75, treble * 0.6);
  return { level, bass, mid, treble, peak };
}

/* ============================== state machine ============================== */

const STATES = {
  sleep: {
    speed: 0.35, size: 0.82, brightness: 0.5, bloom: 0.3, gold: 0.0,
    tint: [0.35, 0.55, 0.9], wave: 0.02, pulse: 0.0, spread: 0.92,
  },
  idle: {
    speed: 0.9, size: 1.0, brightness: 1.0, bloom: 0.5, gold: 0.12,
    tint: [0.25, 0.6, 1.0], wave: 0.06, pulse: 0.0, spread: 1.0,
  },
  awake: {
    speed: 1.15, size: 1.06, brightness: 1.1, bloom: 0.55, gold: 0.65,
    tint: [1.0, 0.72, 0.3], wave: 0.09, pulse: 0.0, spread: 1.05,
  },
  user: {
    speed: 1.5, size: 1.12, brightness: 1.25, bloom: 0.6, gold: 0.2,
    tint: [0.3, 0.75, 1.0], wave: 0.12, pulse: 0.0, spread: 1.1,
  },
  processing: {
    speed: 2.1, size: 1.05, brightness: 1.15, bloom: 0.7, gold: 0.1,
    tint: [0.55, 0.5, 1.0], wave: 0.14, pulse: 0.15, spread: 1.15,
  },
  speaking: {
    speed: 1.7, size: 1.22, brightness: 1.35, bloom: 0.75, gold: 0.85,
    tint: [1.0, 0.78, 0.35], wave: 0.16, pulse: 1.0, spread: 1.2,
  },
  error: {
    speed: 0.5, size: 0.85, brightness: 0.55, bloom: 0.35, gold: 0.0,
    tint: [0.9, 0.3, 0.35], wave: 0.03, pulse: 0.0, spread: 0.9,
  },
};

const state = {
  current: "sleep",
  params: { ...STATES.sleep, tint: [...STATES.sleep.tint] },
};

function resolveVoiceState() {
  const voice = document.body.dataset.voiceState || "";
  const exec = document.body.dataset.execState || "";
  const listening = document.body.classList.contains("is-listening");
  const awake = document.body.classList.contains("is-awake");
  const userSpeaking = document.body.classList.contains("is-user-speaking");
  const activeTasks = document.body.classList.contains("has-active-tasks");
  const pendingPerms = document.body.classList.contains("has-pending-permission");

  if (voice === "error" || voice === "offline" || exec === "failed") {
    return "error";
  }
  if (voice === "speaking") {
    return "speaking";
  }
  if (voice === "thinking" || voice === "executing" ||
      voice === "working-in-background" || exec === "running" ||
      exec === "pending" || activeTasks || pendingPerms) {
    return "processing";
  }
  if (userSpeaking || voice === "command-detected") {
    return "user";
  }
  if (awake && !activeTasks && !pendingPerms) {
    return "awake";
  }
  if (listening || voice === "listening" || voice === "sleep" ||
      voice === "standby" || voice === "stopped") {
    return listening ? "idle" : "sleep";
  }
  if (exec === "completed") {
    return "idle";
  }
  return "idle";
}

const damp = (current, target, lambda, dt) =>
  current + (target - current) * (1 - Math.exp(-lambda * dt));

function updateAnimationState(dt) {
  const next = resolveVoiceState();
  if (next !== state.current) {
    state.current = next;
  }
  const target = STATES[state.current];
  const p = state.params;
  const k = 2.4; // transition stiffness; all states crossfade smoothly
  p.speed = damp(p.speed, target.speed, k, dt);
  p.size = damp(p.size, target.size, k, dt);
  p.brightness = damp(p.brightness, target.brightness, k, dt);
  p.bloom = damp(p.bloom, target.bloom, k, dt);
  p.gold = damp(p.gold, target.gold, k, dt);
  p.wave = damp(p.wave, target.wave, k, dt);
  p.pulse = damp(p.pulse, target.pulse, k * 0.7, dt);
  p.spread = damp(p.spread, target.spread, k, dt);
  for (let i = 0; i < 3; i += 1) {
    p.tint[i] = damp(p.tint[i], target.tint[i], k, dt);
  }
}

/* ============================== shaders ============================== */

const NOISE_GLSL = /* glsl */ `
float hash13(vec3 p) {
  p = fract(p * 0.1031);
  p += dot(p, p.zyx + 31.32);
  return fract((p.x + p.y) * p.z);
}
float vnoise(vec3 x) {
  vec3 i = floor(x);
  vec3 f = fract(x);
  f = f * f * (3.0 - 2.0 * f);
  return mix(
    mix(mix(hash13(i), hash13(i + vec3(1,0,0)), f.x),
        mix(hash13(i + vec3(0,1,0)), hash13(i + vec3(1,1,0)), f.x), f.y),
    mix(mix(hash13(i + vec3(0,0,1)), hash13(i + vec3(1,0,1)), f.x),
        mix(hash13(i + vec3(0,1,1)), hash13(i + vec3(1,1,1)), f.x), f.y),
    f.z);
}
float fbm(vec3 p) {
  float v = 0.0;
  float a = 0.5;
  for (int i = 0; i < 3; i++) {
    v += a * vnoise(p);
    p *= 2.03;
    a *= 0.5;
  }
  return v;
}
`;

const PARTICLE_VERT = /* glsl */ `
attribute float aSeed;
attribute float aMix;
uniform float uTime;
uniform float uPixelRatio;
uniform float uSize;
uniform float uSpeed;
uniform float uSpread;
uniform float uPulse;
uniform float uAudioLevel;
uniform float uBass;
varying float vAlpha;
varying float vEnergy;
varying vec3 vColor;
varying float vMix;
${NOISE_GLSL}
void main() {
  vec3 pos = position;
  float t = uTime * uSpeed;
  float seed = aSeed * 6.2831853;

  // Organic drift via procedural noise.
  float n1 = fbm(pos * 1.7 + vec3(t * 0.11, seed, t * 0.07));
  float n2 = fbm(pos * 2.6 - vec3(t * 0.09, seed * 1.7, t * 0.12));
  vec3 drift = vec3(n1 - 0.5, n2 - 0.5, n1 * n2 - 0.25) * (0.34 * uSpread);

  // Breathing radius + audio-driven expansion.
  float breath = 0.5 + 0.5 * sin(t * 0.9 + seed * 3.0);
  float swell = uAudioLevel * (0.55 + uBass * 1.4) + uPulse * 0.22 * (0.5 + 0.5 * sin(t * 5.0 + seed));
  pos = (pos + drift) * (1.0 + breath * 0.055 + swell * 0.16);

  vec4 mv = modelViewMatrix * vec4(pos, 1.0);
  float dist = max(0.1, -mv.z);
  float sizeMul = (0.45 + aSeed * 1.15) * uSize *
                  (1.0 + uAudioLevel * 1.9 + uBass * 0.9 + uPulse * 0.7);
  gl_PointSize = uPixelRatio * sizeMul * (160.0 / dist);
  gl_Position = projectionMatrix * mv;

  vEnergy = 0.35 + 0.65 * (n1 + n2) * 0.5 + uAudioLevel * 0.8;
  vAlpha = 0.28 + 0.72 * vnoise(pos * 3.1 + t * 0.2 + seed);
  vMix = aMix;
  vColor = vec3(0.0);
}
`;

const PARTICLE_FRAG = /* glsl */ `
uniform vec3 uCyan;
uniform vec3 uBlue;
uniform vec3 uGold;
uniform vec3 uWhite;
uniform vec3 uTint;
uniform float uBrightness;
uniform float uGoldMix;
varying float vAlpha;
varying float vEnergy;
varying vec3 vColor;
varying float vMix;
void main() {
  vec2 uv = gl_PointCoord - 0.5;
  float d = length(uv) * 2.0;
  if (d > 1.0) discard;
  float falloff = pow(1.0 - d, 2.4);
  float core = pow(max(0.0, 1.0 - d * 3.2), 2.0);

  // Per-particle palette: cyan -> electric blue -> gold -> white.
  vec3 cyan = uCyan;
  vec3 blue = uBlue;
  vec3 gold = uGold;
  vec3 white = uWhite;
  vec3 base = mix(cyan, blue, smoothstep(0.0, 0.38, vMix));
  base = mix(base, gold, smoothstep(0.38, 0.72, vMix));
  base = mix(base, white, smoothstep(0.72, 1.0, vMix));

  // State tint: lerp toward the active state's tint colour.
  base = mix(base, uTint * 1.4, 0.38);
  // Gold state accent pulls warm particles brighter.
  base += gold * uGoldMix * smoothstep(0.3, 0.9, vMix) * 0.55;

  vec3 col = base * (vEnergy * uBrightness) + white * core * vEnergy * 0.5;
  float alpha = falloff * vAlpha;
  gl_FragColor = vec4(col * alpha, alpha);
}
`;

const STAR_VERT = /* glsl */ `
attribute float aSeed;
uniform float uTime;
varying float vTwinkle;
void main() {
  vec4 mv = modelViewMatrix * vec4(position, 1.0);
  gl_Position = projectionMatrix * mv;
  gl_PointSize = (1.0 + aSeed * 2.2) * (140.0 / max(1.0, -mv.z));
  vTwinkle = 0.55 + 0.45 * sin(uTime * (0.4 + aSeed * 1.4) + aSeed * 40.0);
}
`;

const STAR_FRAG = /* glsl */ `
uniform vec3 uTint;
varying float vTwinkle;
void main() {
  vec2 uv = gl_PointCoord - 0.5;
  float d = length(uv) * 2.0;
  if (d > 1.0) discard;
  float a = pow(1.0 - d, 2.0) * vTwinkle * 0.75;
  vec3 col = mix(vec3(0.65, 0.8, 1.0), uTint, 0.35);
  gl_FragColor = vec4(col * a, a);
}
`;

const RING_VERT = /* glsl */ `
varying vec2 vUv;
varying vec3 vPos;
void main() {
  vUv = uv;
  vPos = position;
  gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
}
`;

const RING_FRAG = /* glsl */ `
uniform float uTime;
uniform vec3 uGold;
uniform vec3 uCyan;
uniform float uIntensity;
uniform float uGoldMix;
varying vec2 vUv;
varying vec3 vPos;
void main() {
  vec2 c = vUv - 0.5;
  float r = length(c) * 2.0;
  float band = smoothstep(0.86, 0.97, r) * (1.0 - smoothstep(0.97, 1.0, r));
  float angle = atan(c.y, c.x);
  float flow = pow(0.5 + 0.5 * sin(angle * 42.0 - uTime * 1.6 + r * 6.0), 3.0);
  float shimmer = 0.6 + 0.4 * sin(uTime * 0.7 + r * 20.0);
  vec3 col = mix(uCyan * 0.8, uGold, uGoldMix);
  float a = band * (0.10 + 0.55 * flow) * shimmer * uIntensity;
  gl_FragColor = vec4(col * a * 1.6, a);
}
`;

const CORE_VERT = /* glsl */ `
varying vec3 vNormal;
varying vec3 vView;
void main() {
  vNormal = normalize(normalMatrix * normal);
  vec4 mv = modelViewMatrix * vec4(position, 1.0);
  vView = normalize(-mv.xyz);
  gl_Position = projectionMatrix * mv;
}
`;

const CORE_FRAG = /* glsl */ `
uniform vec3 uGold;
uniform vec3 uWhite;
uniform float uTime;
uniform float uPulse;
uniform float uIntensity;
varying vec3 vNormal;
varying vec3 vView;
void main() {
  float fres = pow(1.0 - abs(dot(normalize(vNormal), normalize(vView))), 2.2);
  float breathe = 0.8 + 0.2 * sin(uTime * 2.2) + uPulse * 0.35;
  vec3 col = mix(uGold * 1.2, uWhite, fres * 0.8);
  float a = fres * breathe * uIntensity;
  gl_FragColor = vec4(col * a, a);
}
`;

const WAVE_VERT = /* glsl */ `
varying vec2 vUv;
void main() {
  vUv = uv;
  gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
}
`;

const WAVE_FRAG = /* glsl */ `
uniform float uTime;
uniform float uIntensity;
uniform vec3 uCyan;
uniform vec3 uBlue;
varying vec2 vUv;
${NOISE_GLSL}
void main() {
  vec2 p = vUv * vec2(2.4, 1.4);
  float t = uTime * 0.05;
  float w = fbm(vec3(p.x * 2.0 + t, p.y * 3.0 - t * 0.7, t * 0.5));
  float ridge = 1.0 - abs(w * 2.0 - 1.0);
  ridge = pow(ridge, 3.0);
  float edge = smoothstep(0.0, 0.25, vUv.x) * smoothstep(1.0, 0.75, vUv.x) *
               smoothstep(0.0, 0.3, vUv.y) * smoothstep(1.0, 0.7, vUv.y);
  float a = ridge * edge * uIntensity;
  vec3 col = mix(uBlue, uCyan, w);
  gl_FragColor = vec4(col * a * 0.8, a);
}
`;

const BRIGHT_FRAG = /* glsl */ `
uniform sampler2D tDiffuse;
uniform float uThreshold;
varying vec2 vUv;
void main() {
  vec3 c = texture2D(tDiffuse, vUv).rgb;
  float lum = dot(c, vec3(0.2126, 0.7152, 0.0722));
  float k = smoothstep(uThreshold, uThreshold + 0.55, lum);
  gl_FragColor = vec4(c * k, 1.0);
}
`;

const BLUR_FRAG = /* glsl */ `
uniform sampler2D tDiffuse;
uniform vec2 uDirection;
uniform vec2 uTexel;
varying vec2 vUv;
void main() {
  vec3 sum = texture2D(tDiffuse, vUv).rgb * 0.227027;
  vec2 o1 = uDirection * uTexel * 1.3846153846;
  vec2 o2 = uDirection * uTexel * 3.2307692308;
  sum += texture2D(tDiffuse, vUv + o1).rgb * 0.3162162162;
  sum += texture2D(tDiffuse, vUv - o1).rgb * 0.3162162162;
  sum += texture2D(tDiffuse, vUv + o2).rgb * 0.0702702703;
  sum += texture2D(tDiffuse, vUv - o2).rgb * 0.0702702703;
  gl_FragColor = vec4(sum, 1.0);
}
`;

const COMPOSITE_FRAG = /* glsl */ `
uniform sampler2D tScene;
uniform sampler2D tBloom;
uniform float uBloomStrength;
uniform float uVignette;
uniform vec3 uDeep;
varying vec2 vUv;
void main() {
  vec3 scene = texture2D(tScene, vUv).rgb;
  vec3 bloom = texture2D(tBloom, vUv).rgb;
  vec2 c = vUv - 0.5;
  float vig = 1.0 - dot(c, c) * uVignette;
  vec3 col = (scene + bloom * uBloomStrength) * vig + uDeep * (1.0 - vig) * 0.4;
  // Gentle filmic-ish shoulder to keep highlights cinematic.
  col = col / (col + vec3(0.55));
  col = pow(max(col, vec3(0.0)), vec3(0.92));
  gl_FragColor = vec4(col, 1.0);
}
`;

const QUAD_VERT = /* glsl */ `
varying vec2 vUv;
void main() {
  vUv = uv;
  gl_Position = vec4(position.xy, 0.0, 1.0);
}
`;

/* ============================== renderer ============================== */

const QUALITY_TIERS = [
  { name: "high", pixelRatio: 1.6, particles: 30000, waves: true, blurPasses: 2 },
  { name: "medium", pixelRatio: 1.25, particles: 20000, waves: true, blurPasses: 2 },
  { name: "low", pixelRatio: 0.95, particles: 12000, waves: false, blurPasses: 1 },
  { name: "minimal", pixelRatio: 0.7, particles: 6000, waves: false, blurPasses: 1 },
];

let renderer;
let scene;
let camera;
let nebulaPoints;
let starPoints;
let ringMeshes = [];
let coreMesh;
let waveMesh;
let canvas;
let disposed = false;

let rtScene;
let rtBloomA;
let rtBloomB;
let postScene;
let postCamera;
let quadMesh;
let brightMat;
let blurMat;
let compositeMat;

let width = 1;
let height = 1;
let qualityIndex = 0;
let fpsEma = 60;
let qualityCooldown = 0;
let frameCount = 0;
let lastFrameAt = 0;
let rafId = 0;
let running = false;
let resumeTimer = 0;
let audioLevelSm = 0;
let audioBassSm = 0;
let audioMidSm = 0;
let audioTrebleSm = 0;

const PALETTE = {
  cyan: new THREE.Color("#38e1ff"),
  blue: new THREE.Color("#3b82f6"),
  gold: new THREE.Color("#f5a524"),
  white: new THREE.Color("#f4f8ff"),
  deep: new THREE.Color("#04070f"),
};

function makeParticleGeometry(count) {
  const positions = new Float32Array(count * 3);
  const seeds = new Float32Array(count);
  const mixes = new Float32Array(count);
  // Fibonacci-ish sphere distribution for an even energy shell.
  const golden = Math.PI * (3 - Math.sqrt(5));
  for (let i = 0; i < count; i += 1) {
    const y = 1 - (i / Math.max(1, count - 1)) * 2;
    const radius = Math.sqrt(Math.max(0, 1 - y * y));
    const theta = golden * i;
    const r = 0.52 + Math.pow(Math.random(), 0.6) * 0.55;
    positions[i * 3] = Math.cos(theta) * radius * r;
    positions[i * 3 + 1] = y * r;
    positions[i * 3 + 2] = Math.sin(theta) * radius * r;
    seeds[i] = Math.random();
    mixes[i] = Math.random();
  }
  const geo = new THREE.BufferGeometry();
  geo.setAttribute("position", new THREE.BufferAttribute(positions, 3));
  geo.setAttribute("aSeed", new THREE.BufferAttribute(seeds, 1));
  geo.setAttribute("aMix", new THREE.BufferAttribute(mixes, 1));
  geo.boundingSphere = new THREE.Sphere(new THREE.Vector3(0, 0, 0), 2.2);
  return geo;
}

function makeStarGeometry(count) {
  const positions = new Float32Array(count * 3);
  const seeds = new Float32Array(count);
  for (let i = 0; i < count; i += 1) {
    const v = new THREE.Vector3().randomDirection();
    const r = 6 + Math.random() * 14;
    positions[i * 3] = v.x * r;
    positions[i * 3 + 1] = v.y * r;
    positions[i * 3 + 2] = v.z * r;
    seeds[i] = Math.random();
  }
  const geo = new THREE.BufferGeometry();
  geo.setAttribute("position", new THREE.BufferAttribute(positions, 3));
  geo.setAttribute("aSeed", new THREE.BufferAttribute(seeds, 1));
  return geo;
}

function makeRing(radius, tiltX, tiltZ, intensity) {
  const geo = new THREE.RingGeometry(radius - 0.035, radius + 0.035, 256);
  const mat = new THREE.ShaderMaterial({
    vertexShader: RING_VERT,
    fragmentShader: RING_FRAG,
    uniforms: {
      uTime: { value: 0 },
      uGold: { value: PALETTE.gold.clone() },
      uCyan: { value: PALETTE.cyan.clone() },
      uIntensity: { value: intensity },
      uGoldMix: { value: 0 },
    },
    transparent: true,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
    side: THREE.DoubleSide,
  });
  const mesh = new THREE.Mesh(geo, mat);
  mesh.rotation.x = tiltX;
  mesh.rotation.z = tiltZ;
  return mesh;
}

function makeRenderTargets() {
  const w = Math.max(2, Math.floor(width * renderer.getPixelRatio()));
  const h = Math.max(2, Math.floor(height * renderer.getPixelRatio()));
  const halfW = Math.max(2, Math.floor(w / 2));
  const halfH = Math.max(2, Math.floor(h / 2));
  const opts = {
    minFilter: THREE.LinearFilter,
    magFilter: THREE.LinearFilter,
    format: THREE.RGBAFormat,
    type: THREE.HalfFloatType,
    depthBuffer: true,
  };
  rtScene?.dispose();
  rtBloomA?.dispose();
  rtBloomB?.dispose();
  rtScene = new THREE.WebGLRenderTarget(w, h, opts);
  const bloomOpts = { ...opts, depthBuffer: false };
  rtBloomA = new THREE.WebGLRenderTarget(halfW, halfH, bloomOpts);
  rtBloomB = new THREE.WebGLRenderTarget(halfW, halfH, bloomOpts);
}

function makePostPipeline() {
  brightMat = new THREE.ShaderMaterial({
    vertexShader: QUAD_VERT,
    fragmentShader: BRIGHT_FRAG,
    uniforms: {
      tDiffuse: { value: null },
      uThreshold: { value: 0.32 },
    },
    depthTest: false,
    depthWrite: false,
  });
  blurMat = new THREE.ShaderMaterial({
    vertexShader: QUAD_VERT,
    fragmentShader: BLUR_FRAG,
    uniforms: {
      tDiffuse: { value: null },
      uDirection: { value: new THREE.Vector2(1, 0) },
      uTexel: { value: new THREE.Vector2(1 / width, 1 / height) },
    },
    depthTest: false,
    depthWrite: false,
  });
  compositeMat = new THREE.ShaderMaterial({
    vertexShader: QUAD_VERT,
    fragmentShader: COMPOSITE_FRAG,
    uniforms: {
      tScene: { value: rtScene.texture },
      tBloom: { value: rtBloomA.texture },
      uBloomStrength: { value: 1.0 },
      uVignette: { value: 1.15 },
      uDeep: { value: PALETTE.deep.clone() },
    },
    depthTest: false,
    depthWrite: false,
  });
  const quadGeo = new THREE.PlaneGeometry(2, 2);
  quadMesh = new THREE.Mesh(quadGeo, brightMat);
  postScene = new THREE.Scene();
  postCamera = new THREE.OrthographicCamera(-1, 1, 1, -1, 0, 1);
  postScene.add(quadMesh);
}

function setMaterial(mat) {
  quadMesh.material = mat;
}

function renderBloom() {
  const q = QUALITY_TIERS[qualityIndex];
  const texelX = 1 / rtBloomA.width;
  const texelY = 1 / rtBloomA.height;
  blurMat.uniforms.uTexel.value.set(texelX, texelY);

  setMaterial(brightMat);
  brightMat.uniforms.tDiffuse.value = rtScene.texture;
  renderer.setRenderTarget(rtBloomA);
  renderer.render(postScene, postCamera);

  setMaterial(blurMat);
  for (let i = 0; i < q.blurPasses; i += 1) {
    blurMat.uniforms.uDirection.value.set(1, 0);
    blurMat.uniforms.tDiffuse.value = rtBloomA.texture;
    renderer.setRenderTarget(rtBloomB);
    renderer.render(postScene, postCamera);
    blurMat.uniforms.uDirection.value.set(0, 1);
    blurMat.uniforms.tDiffuse.value = rtBloomB.texture;
    renderer.setRenderTarget(rtBloomA);
    renderer.render(postScene, postCamera);
  }

  compositeMat.uniforms.tBloom.value = rtBloomA.texture;
  compositeMat.uniforms.uBloomStrength.value = state.params.bloom * 1.15;
  setMaterial(compositeMat);
  renderer.setRenderTarget(null);
  renderer.render(postScene, postCamera);
}

function applyQuality(index) {
  qualityIndex = Math.max(0, Math.min(QUALITY_TIERS.length - 1, index));
  const q = QUALITY_TIERS[qualityIndex];
  const pr = Math.min(window.devicePixelRatio || 1, q.pixelRatio);
  renderer.setPixelRatio(pr);
  if (nebulaPoints) {
    nebulaPoints.geometry.setDrawRange(0, Math.min(q.particles, nebulaPoints.geometry.attributes.position.count));
  }
  if (waveMesh) {
    waveMesh.visible = q.waves;
  }
  // onResize rebuilds the render targets at the new pixel ratio.
  onResize();
}

function onResize() {
  width = canvas.clientWidth || window.innerWidth;
  height = canvas.clientHeight || window.innerHeight;
  camera.aspect = width / height;
  camera.updateProjectionMatrix();
  renderer.setSize(width, height, false);
  makeRenderTargets();
  if (blurMat) {
    blurMat.uniforms.uTexel.value.set(1 / rtBloomA.width, 1 / rtBloomA.height);
  }
}

/* ============================== frame loop ============================== */

function tick(now) {
  if (!running || disposed) {
    return;
  }
  rafId = requestAnimationFrame(tick);
  const dt = Math.min(0.1, lastFrameAt ? (now - lastFrameAt) / 1000 : 0.016);
  lastFrameAt = now;
  frameCount += 1;

  // FPS adaptive quality.
  const fps = 1 / Math.max(dt, 1e-4);
  fpsEma = fpsEma * 0.95 + fps * 0.05;
  qualityCooldown -= dt;
  if (qualityCooldown <= 0 && frameCount % 90 === 0) {
    qualityCooldown = 2.5;
    if (fpsEma < 46 && qualityIndex < QUALITY_TIERS.length - 1) {
      applyQuality(qualityIndex + 1);
    } else if (fpsEma > 57 && qualityIndex > 0) {
      applyQuality(qualityIndex - 1);
    }
  }

  const audio = sampleAudioTap();
  const a = 1 - Math.exp(-10 * dt);
  audioLevelSm += (audio.level - audioLevelSm) * a;
  audioBassSm += (audio.bass - audioBassSm) * a;
  audioMidSm += (audio.mid - audioMidSm) * a;
  audioTrebleSm += (audio.treble - audioTrebleSm) * a;

  updateAnimationState(dt);
  const p = state.params;
  const t = now / 1000;

  const uniforms = nebulaPoints.material.uniforms;
  uniforms.uTime.value = t;
  uniforms.uSpeed.value = p.speed * (0.8 + audioMidSm * 0.9);
  uniforms.uSize.value = p.size * (0.75 + audioLevelSm * 0.8);
  uniforms.uSpread.value = p.spread;
  uniforms.uPulse.value = p.pulse;
  uniforms.uAudioLevel.value = audioLevelSm;
  uniforms.uBass.value = audioBassSm;
  uniforms.uBrightness.value = p.brightness * (0.85 + audioLevelSm * 0.6);
  uniforms.uGoldMix.value = p.gold;
  uniforms.uTint.value.set(p.tint[0], p.tint[1], p.tint[2]);
  uniforms.uPixelRatio.value = renderer.getPixelRatio();

  starPoints.material.uniforms.uTime.value = t;
  starPoints.material.uniforms.uTint.value.copy(PALETTE.gold).lerp(PALETTE.cyan, 0.4 + p.gold * 0.3);

  for (const ring of ringMeshes) {
    ring.material.uniforms.uTime.value = t;
    ring.material.uniforms.uIntensity.value = 0.35 + p.brightness * 0.5 + audioLevelSm * 0.8;
    ring.material.uniforms.uGoldMix.value = p.gold;
    ring.rotation.z += dt * 0.05 * p.speed;
  }
  ringMeshes[0].rotation.x += dt * 0.03;
  ringMeshes[1].rotation.y += dt * 0.04;

  coreMesh.material.uniforms.uTime.value = t;
  coreMesh.material.uniforms.uPulse.value = p.pulse + audioBassSm * 0.6;
  coreMesh.material.uniforms.uIntensity.value = 0.5 + p.brightness * 0.6 + audioLevelSm;
  const corePulse = 1 + audioBassSm * 0.25 + p.pulse * 0.15 * Math.sin(t * 5);
  coreMesh.scale.setScalar(corePulse);

  waveMesh.material.uniforms.uTime.value = t;
  waveMesh.material.uniforms.uIntensity.value = p.wave * (0.7 + audioTrebleSm * 0.9);

  starPoints.rotation.y += dt * 0.006 * p.speed;
  nebulaPoints.rotation.y += dt * 0.02 * p.speed;

  renderer.setRenderTarget(rtScene);
  renderer.render(scene, camera);
  renderBloom();
}

function startLoop() {
  if (running || disposed) {
    return;
  }
  running = true;
  lastFrameAt = 0;
  rafId = requestAnimationFrame(tick);
}

function pauseLoop() {
  running = false;
  if (rafId) {
    cancelAnimationFrame(rafId);
    rafId = 0;
  }
}

function onVisibility() {
  if (document.hidden) {
    pauseLoop();
  } else {
    startLoop();
  }
}

function onBlur() {
  // Minimized or fully occluded windows stop burning GPU; resume on focus.
  window.clearTimeout(resumeTimer);
  resumeTimer = window.setTimeout(() => {
    if (!document.hidden) {
      pauseLoop();
    }
  }, 1500);
}

function onFocus() {
  window.clearTimeout(resumeTimer);
  if (!document.hidden && !running) {
    startLoop();
  }
}

/* ============================== boot ============================== */

function init() {
  try {
    canvas = document.createElement("canvas");
    canvas.id = "fx-nebula";
    canvas.className = "fx-nebula-layer";
    canvas.setAttribute("aria-hidden", "true");
    document.body.prepend(canvas);

    renderer = new THREE.WebGLRenderer({
      canvas,
      antialias: false,
      alpha: false,
      powerPreference: "high-performance",
      stencil: false,
    });
    renderer.autoClear = true;
    renderer.outputColorSpace = THREE.SRGBColorSpace;

    scene = new THREE.Scene();
    scene.background = PALETTE.deep.clone();
    camera = new THREE.PerspectiveCamera(42, 1, 0.1, 60);
    camera.position.set(0, 0, 3.8);

    // Nebula particle core.
    const particleUniforms = {
      uTime: { value: 0 },
      uPixelRatio: { value: 1 },
      uSize: { value: 1 },
      uSpeed: { value: 1 },
      uSpread: { value: 1 },
      uPulse: { value: 0 },
      uAudioLevel: { value: 0 },
      uBass: { value: 0 },
      uBrightness: { value: 1 },
      uGoldMix: { value: 0 },
      uTint: { value: new THREE.Vector3(0.25, 0.6, 1) },
      uCyan: { value: PALETTE.cyan.clone() },
      uBlue: { value: PALETTE.blue.clone() },
      uGold: { value: PALETTE.gold.clone() },
      uWhite: { value: PALETTE.white.clone() },
    };
    const particleMat = new THREE.ShaderMaterial({
      vertexShader: PARTICLE_VERT,
      fragmentShader: PARTICLE_FRAG,
      uniforms: particleUniforms,
      transparent: true,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
    });
    const maxParticles = QUALITY_TIERS[0].particles;
    nebulaPoints = new THREE.Points(makeParticleGeometry(maxParticles), particleMat);
    scene.add(nebulaPoints);

    // Background starfield.
    const starMat = new THREE.ShaderMaterial({
      vertexShader: STAR_VERT,
      fragmentShader: STAR_FRAG,
      uniforms: {
        uTime: { value: 0 },
        uTint: { value: PALETTE.cyan.clone() },
      },
      transparent: true,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
    });
    starPoints = new THREE.Points(makeStarGeometry(1400), starMat);
    scene.add(starPoints);

    // Golden orbital boundary rings.
    ringMeshes.push(makeRing(1.62, Math.PI / 2.25, 0.15, 0.8));
    ringMeshes.push(makeRing(2.05, Math.PI / 1.9, -0.5, 0.5));
    ringMeshes.push(makeRing(1.35, Math.PI / 3.1, 0.9, 0.35));
    for (const ring of ringMeshes) {
      scene.add(ring);
    }

    // Energy core.
    const coreMat = new THREE.ShaderMaterial({
      vertexShader: CORE_VERT,
      fragmentShader: CORE_FRAG,
      uniforms: {
        uTime: { value: 0 },
        uPulse: { value: 0 },
        uIntensity: { value: 1 },
        uGold: { value: PALETTE.gold.clone() },
        uWhite: { value: PALETTE.white.clone() },
      },
      transparent: true,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
      side: THREE.DoubleSide,
    });
    coreMesh = new THREE.Mesh(new THREE.SphereGeometry(0.3, 48, 32), coreMat);
    scene.add(coreMesh);

    // Flowing energy waves behind the orb.
    const waveMat = new THREE.ShaderMaterial({
      vertexShader: WAVE_VERT,
      fragmentShader: WAVE_FRAG,
      uniforms: {
        uTime: { value: 0 },
        uIntensity: { value: 0.05 },
        uCyan: { value: PALETTE.cyan.clone() },
        uBlue: { value: PALETTE.blue.clone() },
      },
      transparent: true,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
      side: THREE.DoubleSide,
    });
    waveMesh = new THREE.Mesh(new THREE.PlaneGeometry(9, 5), waveMat);
    waveMesh.position.z = -3.4;
    scene.add(waveMesh);

    // Render targets must exist before the composite material samples them.
    applyQuality(0);
    makePostPipeline();
    blurMat.uniforms.uTexel.value.set(1 / rtBloomA.width, 1 / rtBloomA.height);
    document.body.classList.add("fx-nebula");

    window.addEventListener("resize", onResize);
    document.addEventListener("visibilitychange", onVisibility);
    window.addEventListener("blur", onBlur);
    window.addEventListener("focus", onFocus);
    window.addEventListener("pagehide", dispose);

    startLoop();
    initHudDrawer();
  } catch (error) {
    console.warn("[nebula] WebGL init failed:", error);
    document.body.classList.add("fx-unavailable");
    dispose();
  }
}

function dispose() {
  if (disposed) {
    return;
  }
  disposed = true;
  pauseLoop();
  window.clearTimeout(resumeTimer);
  window.removeEventListener("resize", onResize);
  document.removeEventListener("visibilitychange", onVisibility);
  window.removeEventListener("blur", onBlur);
  window.removeEventListener("focus", onFocus);
  window.removeEventListener("pagehide", dispose);
  try {
    scene?.traverse((object) => {
      object.geometry?.dispose?.();
      const materials = Array.isArray(object.material) ? object.material : [object.material];
      for (const mat of materials) {
        if (!mat) continue;
        for (const key of Object.keys(mat.uniforms || {})) {
          const value = mat.uniforms[key]?.value;
          if (value?.isTexture) value.dispose();
        }
        mat.dispose?.();
      }
    });
    rtScene?.dispose();
    rtBloomA?.dispose();
    rtBloomB?.dispose();
    renderer?.dispose();
    renderer?.forceContextLoss?.();
    canvas?.remove();
  } catch (error) {
    console.warn("[nebula] dispose failed:", error);
  }
}

/* ============================== HUD drawer ============================== */

function initHudDrawer() {
  const drawer = document.getElementById("hud-drawer");
  const closeBtn = document.getElementById("hud-drawer-close");
  const integrationsBtn = document.getElementById("integrations-button");
  if (!drawer) {
    return;
  }

  function openDrawerTab(tabName) {
    drawer.hidden = false;
    document.querySelectorAll("[data-drawer-tab]").forEach((btn) => {
      btn.classList.toggle("is-active", btn.dataset.drawerTab === tabName);
    });
    document.querySelectorAll("[data-drawer-pane]").forEach((pane) => {
      const match = pane.dataset.drawerPane === tabName;
      pane.hidden = !match;
      pane.classList.toggle("is-active", match);
    });
  }

  document.querySelectorAll("[data-open-drawer]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const target = btn.dataset.openDrawer;
      if (!drawer.hidden) {
        const activeBtn = document.querySelector("[data-drawer-tab].is-active");
        if (activeBtn && activeBtn.dataset.drawerTab === target) {
          drawer.hidden = true;
          return;
        }
      }
      openDrawerTab(target);
    });
  });

  document.querySelectorAll("[data-drawer-tab]").forEach((btn) => {
    btn.addEventListener("click", () => openDrawerTab(btn.dataset.drawerTab));
  });

  if (closeBtn) {
    closeBtn.addEventListener("click", () => {
      drawer.hidden = true;
    });
  }

  // The topbar "Connections" button opens the Apps & Tasks tab directly.
  integrationsBtn?.addEventListener("click", () => openDrawerTab("apps"));
}

if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", init);
} else {
  init();
}
