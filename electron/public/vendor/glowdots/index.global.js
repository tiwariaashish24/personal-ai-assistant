/* glowdots index.cjs (vendored, MIT) */
(function (exports) {
'use strict';var Y={palette:"ember",count:24e3,size:1.5,intensity:1.2,softness:.3,dust:.12,scale:1,speed:1,rotationSpeed:.1,tilt:.2,pointerTilt:.3,interaction:"repel",interactionRadius:.35,interactionStrength:.6,idleMotion:true,toneSpread:1,blend:"additive",maxDpr:2,adaptive:true,pauseOffscreen:true,respectReducedMotion:true,seed:1337,pointerTarget:"window",bloom:0,bloomRadius:8,depthOfField:0,vignette:0,grain:0,entranceDuration:0,clickBurst:false,holdCharge:false,orbit:false,orbitZoom:false,orbitDamping:.92,trailMemory:0,scrollSync:false,offset:[0,0],colorDrift:false,colorDriftSpeed:1},S=(r,t,e)=>Math.min(e,Math.max(t,r)),M=(r,t)=>typeof r=="number"&&Number.isFinite(r)?r:t;function I(r,t){let e={};for(let o of Object.keys(t))t[o]!==void 0&&(e[o]=t[o]);let i={...Y,...r.defaults},s={...i,...e};return s.count=S(Math.floor(M(s.count,i.count)),100,5e5),s.dust=S(M(s.dust,i.dust),0,1),s.size=S(M(s.size,i.size),.1,24),s.intensity=S(M(s.intensity,i.intensity),0,10),s.softness=S(M(s.softness,i.softness),0,1),s.scale=S(M(s.scale,i.scale),.1,10),s.speed=S(M(s.speed,i.speed),0,10),s.maxDpr=S(M(s.maxDpr,i.maxDpr),1,3),s.toneSpread=S(M(s.toneSpread,i.toneSpread),0,1),s.seed=Math.floor(M(s.seed,i.seed)),s.bloom=S(M(s.bloom,i.bloom),0,3),s.bloomRadius=S(M(s.bloomRadius,i.bloomRadius),1,32),s.depthOfField=S(M(s.depthOfField,i.depthOfField),0,2),s.vignette=S(M(s.vignette,i.vignette),0,1),s.grain=S(M(s.grain,i.grain),0,1),s.entranceDuration=S(M(s.entranceDuration,i.entranceDuration),0,10),s.trailMemory=S(M(s.trailMemory,i.trailMemory),0,5),s.orbitDamping=S(M(s.orbitDamping,i.orbitDamping),.75,.99),s.colorDriftSpeed=S(M(s.colorDriftSpeed,i.colorDriftSpeed),0,5),typeof s.scrollProgress=="number"&&(s.scrollProgress=S(s.scrollProgress,0,1)),!Array.isArray(s.offset)||s.offset.length<2?s.offset=[0,0]:s.offset=[S(M(s.offset[0],0),-1.5,1.5),S(M(s.offset[1],0),-1.5,1.5)],["none","repel","attract","swirl","ripple"].includes(s.interaction)||(s.interaction="repel"),s.blend!=="normal"&&(s.blend="additive"),s}var X={ember:["#fff6d6","#ffd36b","#ff9a3c","#d9531e"],aurora:["#d8fff0","#5dffc0","#33b5ff","#7a5cff"],mono:["#ffffff","#cfd6e0","#8b94a3","#4a5262"],ocean:["#e6fbff","#7fe3ff","#2f8cff","#1b3cc4"],sunset:["#ffe9d1","#ff9fa8","#ff5d8f","#7a3cff"],neon:["#f4ffb0","#7dff6b","#00e0ff","#ff3df2"],daylight:["#1a1a2e","#16213e","#0f3460","#533483"],frost:["#2d3436","#636e72","#74b9ff","#0984e3"],earth:["#2d1b00","#6b4226","#a0522d","#228b22"]},W=8;function Pt(r){let t=r.trim().replace(/^#/,"");if(t.length===3&&(t=t.split("").map(i=>i+i).join("")),!/^[0-9a-fA-F]{6}$/.test(t))return [1,1,1];let e=parseInt(t,16);return [(e>>16&255)/255,(e>>8&255)/255,(e&255)/255]}function k(r){let t;Array.isArray(r)&&r.length>0?t=r:typeof r=="string"&&X[r]?t=X[r]:typeof r=="string"&&r.trim().startsWith("#")?t=[r,r]:t=X.ember,t=t.slice(0,W),t.length===1&&(t=[t[0],t[0]]);let e=new Float32Array(W*3);return t.forEach((i,s)=>e.set(Pt(i),s*3)),{data:e,count:t.length}}function N(r){let t=r>>>0;return ()=>{t=t+1831565813>>>0;let e=t;return e=Math.imul(e^e>>>15,e|1),e^=e+Math.imul(e^e>>>7,e|61),((e^e>>>14)>>>0)/4294967296}}function O(r){return (r()+r()+r()+r()-2)*1.732}var Dt=`#version 300 es
precision highp float;
in vec3 a_pos;
in vec4 a_rand;   // x seed, y size rand, z kind, w layer (1 = dust)
in vec3 a_color;  // custom RGB (-1 if unused)
in vec3 a_target; // morph target position

uniform float u_time;
uniform vec2 u_res;
uniform float u_dpr;
uniform vec4 u_e;
uniform vec4 u_e2;
uniform vec3 u_rot;        // pitch, yaw, unused
uniform vec3 u_pointer;    // x, y (half-height units), strength
uniform vec3 u_pointer2;   // secondary touch pointer x, y, strength
uniform vec3 u_pointerVel; // vx, vy, speed
uniform vec4 u_burst;      // x, y (half-height units), elapsed, active
uniform float u_burstStrength;
uniform vec4 u_charge;     // x, y (half-height units), chargeLevel (0..1), active
uniform vec3 u_trail[6];   // x, y (half-height units), weight
uniform float u_trailMem;
uniform int u_mode;
uniform float u_radius;
uniform float u_strength;
uniform float u_size;
uniform float u_intensity;
uniform float u_rim;
uniform float u_scale;
uniform float u_extent;
uniform float u_toneSpread;
uniform vec3 u_pal[8];
uniform int u_n;
uniform float u_entrance;
uniform float u_colorShift;
uniform float u_soft;
uniform float u_dof;
uniform float u_morph;          // 0..1 morph progress for morphTo()
uniform float u_preserveColor;  // 0..1 blend between palette and a_color
uniform float u_scroll;         // 0..1 global scroll dispersion/parallax
uniform vec2 u_offset;          // NDC screen-space choreography offset
uniform float u_scrollVel;      // 0..1+ scroll-velocity liquid momentum

out vec3 v_color;
out float v_alpha;
out float v_soft;

const float CAM_Z = ${3.2.toFixed(2)};
const float FOCAL = 2.7475; // 1 / tan(20deg)

float gEnergy = 0.5;
float gTone = 0.5;
vec3 gNormal = vec3(0.0);

vec3 rotY(vec3 p, float a) { float c = cos(a); float s = sin(a); return vec3(c * p.x + s * p.z, p.y, -s * p.x + c * p.z); }
vec3 rotX(vec3 p, float a) { float c = cos(a); float s = sin(a); return vec3(p.x, c * p.y - s * p.z, s * p.y + c * p.z); }
vec3 viewRot(vec3 p) { return rotX(rotY(p, u_rot.y), u_rot.x); }

// Smooth trig-based flow noise, range about [-1, 1]. Cheap and artifact-free.
float flow(vec3 p, float t) {
  return sin(p.x * 1.7 + t * 0.6 + sin(p.y * 2.3 - t * 0.4)) * 0.5
       + sin(p.y * 2.1 - t * 0.5 + sin(p.z * 1.9 + t * 0.3)) * 0.3
       + sin(p.z * 2.6 + t * 0.45 + sin(p.x * 1.3 - t * 0.35)) * 0.2;
}

// Rotation about Y with a bounded radial ripple, so shapes never wind up over time.
vec3 swirlY(vec3 p, float speed, float t) {
  float r = length(p.xz);
  float a = t * speed + 0.45 * sin(t * 0.35 - r * 4.0);
  float c = cos(a); float s = sin(a);
  return vec3(c * p.x + s * p.z, p.y, -s * p.x + c * p.z);
}

vec3 samplePalette(float t) {
  float shifted = fract(clamp(t, 0.0, 1.0) + u_colorShift);
  float f = shifted * float(u_n - 1);
  int i = int(floor(f));
  int j = min(i + 1, u_n - 1);
  return mix(u_pal[i], u_pal[j], fract(f));
}

`,At=`

void main() {
  bool isDust = a_rand.w > 0.5;
  vec3 p;
  if (isDust) {
    vec3 q = a_pos * u_extent;
    float tt = u_time * 0.35;
    q += vec3(flow(q + 1.0, tt), flow(q + 7.0, tt), flow(q + 13.0, tt)) * 0.14 * u_extent;
    p = q;
    gEnergy = 0.3;
    gTone = 0.5;
  } else {
    if (u_morph > 0.001) {
      vec3 pFrom = effectPosition(a_pos, a_rand, u_time);
      float eFrom = gEnergy;
      float tFrom = gTone;
      vec3 nFrom = gNormal;

      gEnergy = 0.5;
      gTone = 0.5;
      gNormal = vec3(0.0);
      vec3 pTo = effectTarget(a_target, a_rand, u_time);

      float m = u_morph * u_morph * (3.0 - 2.0 * u_morph);
      float arc = sin(m * 3.14159265);
      vec3 midOffset = vec3(
        flow(pFrom * 1.5 + a_rand.x * 4.0, u_time * 0.7),
        flow(pFrom.yzx * 1.5 + a_rand.y * 4.0, u_time * 0.7),
        flow(pFrom.zxy * 1.5 + a_rand.x * 2.0, u_time * 0.7)
      ) * 0.24 * arc;
      p = mix(pFrom, pTo, m) + midOffset;
      gEnergy = mix(eFrom, gEnergy, m);
      gTone = mix(tFrom, gTone, m);
      gNormal = mix(nFrom, gNormal, m);
    } else {
      p = effectPosition(a_pos, a_rand, u_time);
    }
  }

  // Global scroll dispersion when scrollSync is enabled
  if (u_scroll > 0.001) {
    vec3 disp = vec3(
      sin(a_rand.x * 41.0 + u_time * 0.2),
      cos(a_rand.y * 37.0 - u_time * 0.2),
      sin(a_rand.x * 29.0 + a_rand.y * 19.0)
    );
    p += disp * u_scroll * 0.45;
  }

  // Liquid scroll-velocity turbulence during fast scrolling
  if (u_scrollVel > 0.001) {
    vec3 velFlow = vec3(
      flow(p * 1.4 + a_rand.x * 3.1, u_time * 1.15),
      flow(p.yzx * 1.4 + a_rand.y * 3.1, u_time * 1.15),
      flow(p.zxy * 1.4 + a_rand.z * 2.3, u_time * 1.15)
    );
    p += velFlow * u_scrollVel * 0.18;
  }

  p *= u_scale;

  // Entrance animation: scatter from chaos with smooth cubic ease
  if (u_entrance < 1.0) {
    float t_e = 1.0 - u_entrance;
    float chaos = t_e * t_e * t_e;
    vec3 scatter = vec3(
      sin(a_rand.x * 123.4 + a_rand.y * 567.8) * 3.0,
      cos(a_rand.y * 234.5 + a_rand.x * 890.1) * 3.0,
      sin(a_rand.x * 345.6 - a_rand.y * 123.0) * 3.0
    );
    p = mix(p, scatter, chaos);
  }

  vec3 pv = viewRot(p);
  float ext = u_extent * u_scale;
  float dist = max(0.35, CAM_Z - pv.z);
  vec2 s = pv.xy * FOCAL / dist;

  // Cursor interaction in screen space (units: half canvas height)
  vec2 dv = s - u_pointer.xy;
  float dd = length(dv);
  float falloff = 1.0 - smoothstep(0.0, u_radius, dd);
  float infl = falloff * falloff * (3.0 - 2.0 * falloff) * u_pointer.z;
  vec2 dir = dd > 0.0001 ? dv / dd : vec2(0.0, 1.0);
  float vary = 0.65 + 0.7 * a_rand.x;
  float velBoost = 1.0 + min(u_pointerVel.z * 0.35, 1.2);
  float amt = infl * u_strength * 0.26 * vary * velBoost;

  if (u_mode == 1) {
    s += dir * amt + u_pointerVel.xy * infl * 0.045 * u_strength * vary;
  } else if (u_mode == 2) {
    float pull = min(dd * 0.85, amt);
    s -= dir * pull;
    s += vec2(-dir.y, dir.x) * infl * u_strength * 0.05 * vary;
  } else if (u_mode == 3) {
    s += vec2(-dir.y, dir.x) * amt * 1.15 - dir * amt * 0.18;
  } else if (u_mode == 4) {
    s += dir * sin(dd * 18.0 - u_time * 4.5) * infl * u_strength * 0.09 * vary;
  }

  // Trail memory: lingering spring-like wake along recent cursor path
  float trailGlow = 0.0;
  if (u_trailMem > 0.001 && u_mode != 0) {
    for (int i = 0; i < 6; i++) {
      float w = u_trail[i].z;
      if (w <= 0.001) continue;
      vec2 tdv = s - u_trail[i].xy;
      float tdd = length(tdv);
      float tFalloff = (1.0 - smoothstep(0.0, u_radius * 0.9, tdd)) * w;
      if (tFalloff > 0.001) {
        vec2 tdir = tdd > 0.0001 ? tdv / tdd : vec2(0.0, 1.0);
        float tAmt = tFalloff * u_strength * 0.11 * vary;
        if (u_mode == 1) s += tdir * tAmt;
        else if (u_mode == 2) s -= tdir * min(tdd * 0.6, tAmt);
        else if (u_mode == 3) s += vec2(-tdir.y, tdir.x) * tAmt;
        else if (u_mode == 4) s += tdir * sin(tdd * 16.0 - u_time * 4.0) * tAmt * 0.5;
        trailGlow += tFalloff;
      }
    }
  }

  // Secondary touch pointer well (multi-touch)
  float infl2 = 0.0;
  if (u_pointer2.z > 0.001 && u_mode != 0) {
    vec2 dv2 = s - u_pointer2.xy;
    float dd2 = length(dv2);
    float f2 = 1.0 - smoothstep(0.0, u_radius, dd2);
    infl2 = f2 * f2 * (3.0 - 2.0 * f2) * u_pointer2.z;
    vec2 dir2 = dd2 > 0.0001 ? dv2 / dd2 : vec2(0.0, 1.0);
    float amt2 = infl2 * u_strength * 0.24 * vary;
    if (u_mode == 1) s += dir2 * amt2;
    else if (u_mode == 2) s -= dir2 * min(dd2 * 0.85, amt2);
    else if (u_mode == 3) s += vec2(-dir2.y, dir2.x) * amt2 * 1.1;
    else if (u_mode == 4) s += dir2 * sin(dd2 * 18.0 - u_time * 4.5) * infl2 * u_strength * 0.09 * vary;
  }

  // Charge-on-hold: spiraling implosion core while holding down
  float chargeGlow = 0.0;
  if (u_charge.w > 0.5 && u_charge.z > 0.001) {
    vec2 cdv = s - u_charge.xy;
    float cdd = length(cdv);
    float cRad = max(u_radius * (1.2 + u_charge.z * 0.9), 0.15);
    float cf = 1.0 - smoothstep(0.0, cRad, cdd);
    if (cf > 0.001) {
      vec2 cdir = cdd > 0.0001 ? cdv / cdd : vec2(0.0, 1.0);
      float pull = min(cdd * 0.9, cf * u_charge.z * 0.42 * vary);
      vec2 tang = vec2(-cdir.y, cdir.x);
      s -= cdir * pull;
      s += tang * cf * u_charge.z * 0.18 * sin(u_time * 6.0 + a_rand.x * 6.283);
      chargeGlow = cf * u_charge.z;
    }
  }

  // Click / charge-release burst shockwave
  float burstGlow = 0.0;
  if (u_burst.w > 0.5) {
    float bt = u_burst.z;
    if (bt >= 0.0 && bt < 1.6) {
      vec2 bdv = s - u_burst.xy;
      float bdd = length(bdv);
      vec2 bdir = bdd > 0.0001 ? bdv / bdd : vec2(0.0, 1.0);
      float waveR = bt * (1.85 + (u_burstStrength - 1.0) * 0.4);
      float ringDist = bdd - waveR;
      float ringWidth = 0.18 + bt * 0.12;
      float ring = exp(-(ringDist * ringDist) / (ringWidth * ringWidth));
      float decay = exp(-bt * 2.4);
      float push = ring * decay * 0.24 * u_burstStrength * (0.7 + 0.6 * a_rand.x);
      s += bdir * push;
      burstGlow = ring * decay * u_burstStrength;
    }
  }

  // Shading: rim light, depth fade, gradient tone
  float shade = 1.0;
  if (dot(gNormal, gNormal) > 0.0) {
    vec3 nv = normalize(viewRot(gNormal));
    shade = 0.14 + 1.15 * pow(1.0 - abs(nv.z), 2.8);
  }
  float bright = gEnergy * mix(1.0, shade, u_rim);
  float depthFade = mix(0.42, 1.0, smoothstep(-1.0, 1.0, pv.z / ext));
  float lat = clamp(pv.x / ext, -1.0, 1.0);
  float tone = clamp(gTone + lat * 0.5 * u_toneSpread + (a_rand.y - 0.5) * 0.14, 0.0, 1.0);

  vec3 palColor = samplePalette(tone);
  if (a_color.r >= 0.0 && !isDust) {
    v_color = mix(palColor, a_color, u_preserveColor);
  } else {
    v_color = palColor;
  }

  float interactBoost = 1.0 + infl * 0.65 + infl2 * 0.65 + min(trailGlow, 1.0) * 0.35 + chargeGlow * 1.1 + burstGlow * 1.15 + u_scrollVel * 0.25;
  v_alpha = bright * depthFade * u_intensity * (isDust ? 0.5 : 1.0) * interactBoost;

  if (u_entrance < 1.0) {
    v_alpha *= smoothstep(0.0, 0.6, u_entrance);
  }

  // Optical Depth of Field
  float coc = abs(dist - CAM_Z) * u_dof * 0.55;
  v_soft = clamp(u_soft + coc * 0.45, 0.0, 1.0);
  v_alpha /= (1.0 + coc * 1.4);

  float vs = clamp(u_res.y / u_dpr / 800.0, 0.65, 1.5);
  float sz = u_size * u_dpr * vs * (0.6 + 0.9 * a_rand.y * a_rand.y) * (CAM_Z / dist)
           * (isDust ? 0.6 : 1.0) * (0.85 + 0.3 * gEnergy) * (1.0 + coc * 1.6 + burstGlow * 0.35);
  if (sz < 1.0) { v_alpha *= sz; sz = 1.0; }
  gl_PointSize = sz;
  gl_Position = vec4(s.x * u_res.y / u_res.x + u_offset.x, s.y + u_offset.y, 0.0, 1.0);
}
`;function j(r,t){let e=(t??"vec3 effectPosition(vec3 b, vec4 r, float t) { return b; }").replace(/\beffectPosition\b/g,"effectTarget").replace(/\bu_e\b/g,"u_e2");return Dt+r+`
`+e+`
`+At}var Z=`#version 300 es
precision mediump float;
in vec3 v_color;
in float v_alpha;
in float v_soft;
out vec4 outColor;
void main() {
  float d = length(gl_PointCoord - 0.5) * 2.0;
  if (d > 1.0) discard;
  float edge = 1.0 - smoothstep(0.72 - v_soft * 0.45, 1.0, d);
  float core = pow(max(0.0, 1.0 - d), mix(0.35, 2.2, v_soft));
  float a = mix(edge, core, 0.65);
  outColor = vec4(v_color, a * v_alpha);
}
`,H=`#version 300 es
precision highp float;
out vec2 v_uv;
void main() {
  int id = gl_VertexID;
  v_uv = vec2(float((id << 1) & 2), float(id & 2));
  gl_Position = vec4(v_uv * 2.0 - 1.0, 0.0, 1.0);
}
`,vt=`#version 300 es
precision mediump float;
in vec2 v_uv;
uniform sampler2D u_tex;
uniform float u_threshold;
out vec4 outColor;
void main() {
  vec4 c = texture(u_tex, v_uv);
  float lum = dot(c.rgb, vec3(0.2126, 0.7152, 0.0722));
  outColor = lum > u_threshold ? c : vec4(0.0);
}
`,xt=`#version 300 es
precision mediump float;
in vec2 v_uv;
uniform sampler2D u_tex;
uniform vec2 u_dir;
out vec4 outColor;
void main() {
  vec4 sum = vec4(0.0);
  float weights[5] = float[](0.227027, 0.1945946, 0.1216216, 0.054054, 0.016216);
  sum += texture(u_tex, v_uv) * weights[0];
  for (int i = 1; i < 5; i++) {
    vec2 off = u_dir * float(i);
    sum += texture(u_tex, v_uv + off) * weights[i];
    sum += texture(u_tex, v_uv - off) * weights[i];
  }
  outColor = sum;
}
`,yt=`#version 300 es
precision mediump float;
in vec2 v_uv;
uniform sampler2D u_scene;
uniform sampler2D u_bloom;
uniform float u_bloomIntensity;
uniform float u_vignette;
uniform float u_grain;
uniform float u_time;
out vec4 outColor;

float rand(vec2 co) {
  return fract(sin(dot(co, vec2(12.9898, 78.233))) * 43758.5453);
}

void main() {
  vec4 scene = texture(u_scene, v_uv);
  vec4 bloom = texture(u_bloom, v_uv);
  vec3 color = scene.rgb + bloom.rgb * u_bloomIntensity;

  if (u_vignette > 0.0) {
    float d = length(v_uv - 0.5) * 1.4;
    color *= mix(1.0, 1.0 - d * d, u_vignette);
  }

  if (u_grain > 0.0) {
    float noise = rand(v_uv + fract(u_time * 0.1)) * 2.0 - 1.0;
    color += noise * u_grain * 0.08;
  }

  outColor = vec4(max(color, 0.0), scene.a);
}
`;function bt(r,t,e){let i=r.createShader(t);if(!i)throw new Error("[glowdots] Could not create shader");if(r.shaderSource(i,e),r.compileShader(i),!r.getShaderParameter(i,r.COMPILE_STATUS)){let s=r.getShaderInfoLog(i);throw r.deleteShader(i),new Error("[glowdots] Shader compile error: "+s)}return i}function U(r,t,e){let i=bt(r,r.VERTEX_SHADER,t),s=bt(r,r.FRAGMENT_SHADER,e),o=r.createProgram();if(!o)throw new Error("[glowdots] Could not create program");if(r.attachShader(o,i),r.attachShader(o,s),r.bindAttribLocation(o,0,"a_pos"),r.bindAttribLocation(o,1,"a_rand"),r.bindAttribLocation(o,2,"a_color"),r.bindAttribLocation(o,3,"a_target"),r.linkProgram(o),r.deleteShader(i),r.deleteShader(s),!r.getProgramParameter(o,r.LINK_STATUS)){let n=r.getProgramInfoLog(o);throw r.deleteProgram(o),new Error("[glowdots] Program link error: "+n)}return o}var Ft={none:0,repel:1,attract:2,swirl:3,ripple:4},$=[1,.75,.5,.35],Rt=[1,1,.85,.7],_t=6,wt=Math.PI*2,R=13,J=6,St=["u_time","u_res","u_dpr","u_e","u_e2","u_rot","u_pointer","u_pointer2","u_pointerVel","u_burst","u_burstStrength","u_charge","u_trail","u_trailMem","u_mode","u_radius","u_strength","u_size","u_intensity","u_rim","u_scale","u_extent","u_toneSpread","u_pal","u_n","u_soft","u_dof","u_entrance","u_colorShift","u_morph","u_preserveColor","u_scroll","u_offset","u_scrollVel"];function Lt(){return {canvas:null,fps:0,update(){},morphTo:()=>Promise.resolve(),scrubMorph(){},warmMorph(){},pause(){},resume(){},destroy(){},on:()=>()=>{}}}function D(r,t,e={}){if(typeof window>"u"||typeof document>"u")return Lt();let i=typeof t=="string"?document.querySelector(t):t;if(!i)throw new Error(`[glowdots] Target not found: ${String(t)}`);return new rt(r,i,e)}var V={};function Mt(r){V=r;}function Q(r,t,e){let i=r.createTexture();r.bindTexture(r.TEXTURE_2D,i),r.texImage2D(r.TEXTURE_2D,0,r.RGBA8,t,e,0,r.RGBA,r.UNSIGNED_BYTE,null),r.texParameteri(r.TEXTURE_2D,r.TEXTURE_MIN_FILTER,r.LINEAR),r.texParameteri(r.TEXTURE_2D,r.TEXTURE_MAG_FILTER,r.LINEAR),r.texParameteri(r.TEXTURE_2D,r.TEXTURE_WRAP_S,r.CLAMP_TO_EDGE),r.texParameteri(r.TEXTURE_2D,r.TEXTURE_WRAP_T,r.CLAMP_TO_EDGE);let s=r.createFramebuffer();return r.bindFramebuffer(r.FRAMEBUFFER,s),r.framebufferTexture2D(r.FRAMEBUFFER,r.COLOR_ATTACHMENT0,r.TEXTURE_2D,i,0),r.bindFramebuffer(r.FRAMEBUFFER,null),{fb:s,tex:i,w:t,h:e}}function tt(r,t,e,i){return t.w===e&&t.h===i||(r.bindTexture(r.TEXTURE_2D,t.tex),r.texImage2D(r.TEXTURE_2D,0,r.RGBA8,e,i,0,r.RGBA,r.UNSIGNED_BYTE,null),t.w=e,t.h=i),t}function et(r,t){r.deleteFramebuffer(t.fb),r.deleteTexture(t.tex);}var rt=class{constructor(t,e,i){this.def=t;this.host=e;this.gl=null;this.program=null;this.vao=null;this.vbo=null;this.loc={};this.data=new Float32Array(0);this.total=0;this.drawCount=0;this.palCurrent=new Float32Array(W*3);this.handlers=new Map;this.level=0;this.dpr=1;this.time=_t;this.last=0;this.raf=0;this.running=false;this.userPaused=false;this.visible=true;this.tabHidden=false;this.reduced=false;this.lost=false;this.destroyed=false;this.supported=false;this.pointerActive=false;this.lastMove=-1e9;this.tx=0;this.ty=0;this.ux=0;this.uy=0;this.px=0;this.py=0;this.ps=0;this.pvx=0;this.pvy=0;this.pSpeed=0;this.sx=0;this.sy=0;this.frames=0;this.acc=0;this.warm=0;this.slow=0;this._fps=60;this.warnedSize=false;this.cleanups=[];this.restore={};this.sScale=1;this.sIntensity=1.2;this.sTilt=.2;this.sBloom=0;this.sVignette=0;this.trailBuf=new Float32Array(J*3);this.trailTimer=0;this.postEnabled=false;this.sceneFBO=null;this.bloomFBO1=null;this.bloomFBO2=null;this.thresholdProg=null;this.blurProg=null;this.compositeProg=null;this.postVAO=null;this.entranceProgress=1;this.entranceStart=0;this.burstTime=-100;this.burstX=0;this.burstY=0;this.burstActive=false;this.burstStrength=1;this.touches=new Map;this.p2x=0;this.p2y=0;this.p2s=0;this.charging=false;this.chargeLevel=0;this.chargeX=0;this.chargeY=0;this.orbitDragging=false;this.orbitPointerId=-1;this.orbitLastX=0;this.orbitLastY=0;this.orbitYaw=0;this.orbitPitch=0;this.orbitYawVel=0;this.orbitPitchVel=0;this.orbitZoomTarget=1;this.orbitZoomScale=1;this.colorShift=0;this.sOffsetX=0;this.sOffsetY=0;this.sScrollVel=0;this.sRotSpeed=.1;this.programCache=new Map;this.morphState=null;this.scrubState=null;this.tick=t=>{if(!this.running)return;let e=Math.max((t-this.last)/1e3,1e-4);this.last=t;let i=Math.min(e,.05);this.time+=i*this.opts.speed,this.stepPointer(i,t),this.stepOrbitAndCharge(i),this.stepSmoothOptions(i),this.stepMorph(i),this.stepEntrance(i),this.stepColorDrift(i),this.draw(t),this.measure(e),this.raf=requestAnimationFrame(this.tick);};this.raw={...i},this.opts=I(t,this.raw),this.pal=k(this.opts.palette),this.palCurrent.set(this.pal.data),this.sScale=this.opts.scale,this.sIntensity=this.opts.intensity,this.sTilt=this.opts.tilt,this.sBloom=this.opts.bloom,this.sVignette=this.opts.vignette,this.sOffsetX=this.opts.offset[0],this.sOffsetY=this.opts.offset[1],this.sRotSpeed=this.opts.rotationSpeed,getComputedStyle(e).position==="static"&&(this.restore.position=e.style.position,e.style.position="relative"),this.restore.isolation=e.style.isolation,e.style.isolation="isolate";let o=document.createElement("canvas");if(o.setAttribute("aria-hidden","true"),o.setAttribute("data-glowdots",t.name),o.style.cssText="position:absolute;inset:0;width:100%;height:100%;display:block;pointer-events:none;z-index:-1;",e.insertBefore(o,e.firstChild),this.canvas=o,this.opts.on)for(let[n,a]of Object.entries(this.opts.on))a&&this.on(n,a);this.opts.entranceDuration>0&&(this.entranceProgress=0,this.entranceStart=-1),this.initGL(),this.bindEnvironment(),this.resize(),this.sync(),queueMicrotask(()=>{this.destroyed||this.emit(this.supported?"ready":"unsupported");});}get fps(){return this._fps}on(t,e){let i=this.handlers.get(t);return i||this.handlers.set(t,i=new Set),i.add(e),()=>i.delete(e)}update(t){if(this.destroyed)return;let e=this.opts;this.raw={...this.raw,...t},this.opts=I(this.def,this.raw),this.pal=k(this.opts.palette),["count","dust","seed",...this.def.geometryKeys].some(n=>e[n]!==this.opts[n])&&this.gl&&this.supported&&!this.lost&&(this.buildGeometry(),this.upload()),e.maxDpr!==this.opts.maxDpr&&this.resize();let o=this.opts.bloom>0||this.opts.vignette>0||this.opts.grain>0;o!==this.postEnabled&&this.gl&&this.supported&&!this.lost&&(o?this.initPost():this.cleanupPost()),this.sync(),this.refreshStatic();}morphTo(t,e={}){if(this.destroyed||!this.gl||!this.supported||this.lost)return Promise.resolve();let i=typeof t=="string"?V[t]:t;if(!i)throw new Error(`[glowdots] Unknown morph target "${String(t)}"`);this.morphState?.active&&this.morphState.resolve(),this.scrubState=null;let s=Math.max(.1,e.duration??1.2),o={...this.raw,...e.options||{}},n=I(i,o),a=this.opts.count,c=()=>{let h=N(n.seed),f=new Float32Array(a*3),l=new Float32Array(a*3).fill(-1),m=0,u=(b,p,g,y=0,E=-1,T=-1,A=-1)=>{if(m>=a)return;let v=m*3;f[v]=b,f[v+1]=p,f[v+2]=g,E>=0&&(l[v]=E,l[v+1]=T,l[v+2]=A),m++;};i.generate(a,n,h,u,{refresh:()=>{this.destroyed||this.lost||!this.gl||this.morphState?.active&&this.morphState.targetDef===i&&(c(),this.upload());},emit:(b,p)=>this.emit(b,p)});let d=0;for(let b=0;b<this.total;b++){let p=b*R;if(this.data[p+6]<.5){let g=d%Math.max(1,m)*3;this.data[p+10]=f[g],this.data[p+11]=f[g+1],this.data[p+12]=f[g+2],l[g]>=0&&(this.data[p+7]=l[g],this.data[p+8]=l[g+1],this.data[p+9]=l[g+2]),d++;}else this.data[p+10]=this.data[p],this.data[p+11]=this.data[p+1],this.data[p+12]=this.data[p+2];}};return c(),this.upload(),this.compileEffectProgram(i.glsl),new Promise(h=>{this.morphState={active:true,progress:0,duration:s,targetDef:i,targetOpts:n,resolve:h};})}scrubMorph(t,e,i,s={}){if(this.destroyed||!this.gl||!this.supported||this.lost)return;let o=typeof t=="string"?V[t]:t;if(!o)throw new Error(`[glowdots] Unknown scrub source "${String(t)}"`);let n=typeof e=="string"?V[e]:e;if(!n)throw new Error(`[glowdots] Unknown scrub target "${String(e)}"`);this.morphState?.active&&(this.morphState.resolve(),this.morphState=null);let a=Math.max(0,Math.min(1,Number.isFinite(i)?i:0)),c=s.fromOptions?JSON.stringify(s.fromOptions):"",h=s.toOptions?JSON.stringify(s.toOptions):"";if(this.scrubState?.active&&this.scrubState.fromDef===o&&this.scrubState.toDef===n&&this.scrubState.fromOptSig===c&&this.scrubState.toOptSig===h)this.scrubState&&(this.scrubState.progress=a,typeof s.scrollVelocity=="number"&&(this.scrubState.scrollVelocity=Math.min(2,Math.max(0,s.scrollVelocity))));else {let l=I(o,{...this.raw,...s.fromOptions||{}}),m=I(n,{...this.raw,...s.toOptions||{}}),u=k(l.palette),d=k(m.palette);this.def=o,this.opts=l,this.buildGeometry();let b=this.opts.count,p=N(m.seed),g=new Float32Array(b*3),y=new Float32Array(b*3).fill(-1),E=0,T=(v,x,_,w=0,F=-1,P=-1,z=-1)=>{if(E>=b)return;let L=E*3;g[L]=v,g[L+1]=x,g[L+2]=_,F>=0&&(y[L]=F,y[L+1]=P,y[L+2]=z),E++;};n.generate(b,m,p,T,{refresh:()=>{},emit:(v,x)=>this.emit(v,x)});let A=0;for(let v=0;v<this.total;v++){let x=v*R;if(this.data[x+6]<.5){let _=A%Math.max(1,E)*3;this.data[x+10]=g[_],this.data[x+11]=g[_+1],this.data[x+12]=g[_+2],y[_]>=0&&(this.data[x+7]=y[_],this.data[x+8]=y[_+1],this.data[x+9]=y[_+2]),A++;}else this.data[x+10]=this.data[x],this.data[x+11]=this.data[x+1],this.data[x+12]=this.data[x+2];}this.upload(),this.compileEffectProgram(n.glsl),this.scrubState={active:true,progress:a,fromDef:o,toDef:n,fromOpts:l,toOpts:m,fromOptSig:c,toOptSig:h,fromPal:u,toPal:d,scrollVelocity:Math.min(2,Math.max(0,s.scrollVelocity??0))};}if(this.scrubState){let{fromPal:l,toPal:m}=this.scrubState,u=new Float32Array(l.data.length);for(let d=0;d<u.length;d++)u[d]=l.data[d]*(1-a)+m.data[d]*a;this.pal={data:u,count:a<.5?l.count:m.count};}this.running||this.refreshStatic();}warmMorph(t,e){if(this.destroyed||!this.gl||!this.supported||this.lost)return;let i=typeof t=="string"?V[t]:t,s=typeof e=="string"?V[e]:e;if(!i||!s)return;let o=`${i.glsl}::${s.glsl}`;if(this.programCache.has(o))return;let n=this.gl,a=U(n,j(i.glsl,s.glsl),Z),c={};for(let h of St)c[h]=n.getUniformLocation(a,h);this.programCache.set(o,{program:a,loc:c});}pause(){this.userPaused=true,this.sync();}resume(){this.userPaused=false,this.sync();}destroy(){if(this.destroyed)return;this.destroyed=true,this.running=false,cancelAnimationFrame(this.raf),this.morphState?.active&&(this.morphState.resolve(),this.morphState=null),this.cleanups.forEach(e=>e()),this.cleanups=[];let t=this.gl;if(t){this.cleanupPost(),this.vbo&&t.deleteBuffer(this.vbo),this.vao&&t.deleteVertexArray(this.vao);let e=new Set;for(let i of this.programCache.values())e.has(i.program)||(t.deleteProgram(i.program),e.add(i.program));this.programCache.clear(),this.program&&!e.has(this.program)&&t.deleteProgram(this.program),t.getExtension("WEBGL_lose_context")?.loseContext();}this.canvas.remove(),this.restore.position!==void 0&&(this.host.style.position=this.restore.position),this.host.style.isolation=this.restore.isolation??"",this.handlers.clear(),this.gl=null,this.data=new Float32Array(0);}emit(t,e){this.handlers.get(t)?.forEach(i=>{try{i(e);}catch(s){console.error("[glowdots] handler error",s);}});}initGL(){let t=this.canvas.getContext("webgl2",{alpha:true,antialias:false,premultipliedAlpha:true,powerPreference:"high-performance",preserveDrawingBuffer:false});if(!t){this.canvas.style.display="none";return}this.gl=t;try{this.buildGeometry(),this.buildGL(),this.supported=!0,(this.opts.bloom>0||this.opts.vignette>0||this.opts.grain>0)&&this.initPost();}catch(e){console.error(e),this.canvas.style.display="none";}}compileEffectProgram(t){let e=this.gl,i=`${this.def.glsl}::${t??""}`,s=this.programCache.get(i);if(s){this.program=s.program,this.loc=s.loc;return}let o=U(e,j(this.def.glsl,t),Z),n={};for(let a of St)n[a]=e.getUniformLocation(o,a);this.programCache.set(i,{program:o,loc:n}),this.program=o,this.loc=n;}buildGL(){let t=this.gl;this.programCache.clear(),this.compileEffectProgram(),this.vao=t.createVertexArray(),this.vbo=t.createBuffer(),t.bindVertexArray(this.vao),t.bindBuffer(t.ARRAY_BUFFER,this.vbo),t.enableVertexAttribArray(0),t.vertexAttribPointer(0,3,t.FLOAT,false,R*4,0),t.enableVertexAttribArray(1),t.vertexAttribPointer(1,4,t.FLOAT,false,R*4,12),t.enableVertexAttribArray(2),t.vertexAttribPointer(2,3,t.FLOAT,false,R*4,28),t.enableVertexAttribArray(3),t.vertexAttribPointer(3,3,t.FLOAT,false,R*4,40),this.upload(),t.enable(t.BLEND);}initPost(){let t=this.gl;if(!t||this.postEnabled)return;let e=this.canvas.width||1,i=this.canvas.height||1,s=Math.max(1,e>>1),o=Math.max(1,i>>1);this.sceneFBO=Q(t,e,i),this.bloomFBO1=Q(t,s,o),this.bloomFBO2=Q(t,s,o),this.thresholdProg=U(t,H,vt),this.blurProg=U(t,H,xt),this.compositeProg=U(t,H,yt),this.postVAO=t.createVertexArray(),this.postEnabled=true;}cleanupPost(){let t=this.gl;!t||!this.postEnabled||(this.sceneFBO&&et(t,this.sceneFBO),this.bloomFBO1&&et(t,this.bloomFBO1),this.bloomFBO2&&et(t,this.bloomFBO2),this.thresholdProg&&t.deleteProgram(this.thresholdProg),this.blurProg&&t.deleteProgram(this.blurProg),this.compositeProg&&t.deleteProgram(this.compositeProg),this.postVAO&&t.deleteVertexArray(this.postVAO),this.sceneFBO=this.bloomFBO1=this.bloomFBO2=null,this.thresholdProg=this.blurProg=this.compositeProg=null,this.postVAO=null,this.postEnabled=false);}upload(){let t=this.gl;!t||!this.vbo||(t.bindBuffer(t.ARRAY_BUFFER,this.vbo),t.bufferData(t.ARRAY_BUFFER,this.data,t.STATIC_DRAW));}buildGeometry(){let t=this.opts,e=N(t.seed),i=t.count,s=Math.floor(i*t.dust),o=i+s,n=new Float32Array(o*R),a=0,c=(f,l,m,u=0,d=-1,b=-1,p=-1)=>{if(a>=i)return;let g=a*R;n[g]=f,n[g+1]=l,n[g+2]=m,n[g+3]=e(),n[g+4]=e(),n[g+5]=u,n[g+6]=0,n[g+7]=d,n[g+8]=b,n[g+9]=p,n[g+10]=f,n[g+11]=l,n[g+12]=m,a++;};for(this.def.generate(i,t,e,c,{refresh:()=>{this.destroyed||!this.gl||!this.supported||this.lost||(this.buildGeometry(),this.upload(),this.refreshStatic());},emit:(f,l)=>this.emit(f,l)});a<i;)c(0,0,0,0);for(let f=0;f<s;f++){let l=(i+f)*R,m=e()*2-1,u=e()*wt,d=Math.sqrt(1-m*m),b=.95+Math.pow(e(),1.4)*1.5,p=Math.cos(u)*d*b,g=m*b,y=Math.sin(u)*d*b;n[l]=p,n[l+1]=g,n[l+2]=y,n[l+3]=e(),n[l+4]=e(),n[l+5]=0,n[l+6]=1,n[l+7]=-1,n[l+8]=-1,n[l+9]=-1,n[l+10]=p,n[l+11]=g,n[l+12]=y;}let h=new Float32Array(R);for(let f=o-1;f>0;f--){let l=Math.floor(e()*(f+1));if(f===l)continue;let m=f*R,u=l*R;h.set(n.subarray(m,m+R)),n.copyWithin(m,u,u+R),n.set(h,u);}this.data=n,this.total=o,this.drawCount=Math.max(1,Math.floor(o*$[this.level]));}bindEnvironment(){let t=(o,n,a,c)=>{o.addEventListener(n,a,c),this.cleanups.push(()=>o.removeEventListener(n,a,c));};if(t(document,"visibilitychange",()=>{this.tabHidden=document.hidden,this.sync();}),typeof ResizeObserver<"u"){let o=new ResizeObserver(()=>this.resize());o.observe(this.host),this.cleanups.push(()=>o.disconnect());}else t(window,"resize",()=>this.resize());if(this.opts.pauseOffscreen&&typeof IntersectionObserver<"u"){let o=new IntersectionObserver(n=>{this.visible=n[n.length-1].isIntersecting,this.sync();});o.observe(this.host),this.cleanups.push(()=>o.disconnect());}if(typeof matchMedia<"u"){let o=matchMedia("(prefers-reduced-motion: reduce)");this.reduced=o.matches,t(o,"change",()=>{this.reduced=o.matches,this.sync(),this.refreshStatic();});}t(this.canvas,"webglcontextlost",o=>{o.preventDefault(),this.lost=true,this.sync(),this.emit("contextlost");}),t(this.canvas,"webglcontextrestored",()=>{try{this.buildGL(),(this.opts.bloom>0||this.opts.vignette>0||this.opts.grain>0)&&this.initPost(),this.lost=!1,this.sync(),this.refreshStatic(),this.emit("contextrestored");}catch(o){console.error(o);}});let e=this.opts.pointerTarget==="container"?this.host:window;t(e,"pointermove",o=>{let n=this.canvas.getBoundingClientRect();if(n.width===0||n.height===0)return;let a=(o.clientX-n.left)/n.width*2-1,c=-((o.clientY-n.top)/n.height*2-1),h=n.width/n.height,f=a>=-1.25&&a<=1.25&&c>=-1.25&&c<=1.25;if(this.pointerActive=f,f){let l=a*h;this.tx=l,this.ty=c,this.ux=a,this.uy=c,this.lastMove=performance.now(),this.touches.has(o.pointerId)&&this.touches.set(o.pointerId,{tx:l,ty:c}),this.charging&&(this.chargeX=l,this.chargeY=c);}if(this.opts.orbit&&this.orbitDragging&&o.pointerId===this.orbitPointerId){let l=o.clientX-this.orbitLastX,m=o.clientY-this.orbitLastY;this.orbitLastX=o.clientX,this.orbitLastY=o.clientY;let u=.0065,d=l*u,b=m*u;this.orbitYaw+=d,this.orbitPitch=Math.max(-1.4,Math.min(1.4,this.orbitPitch+b)),this.orbitYawVel=d*45,this.orbitPitchVel=b*45;}});let i=o=>{if(this.touches.delete(o.pointerId),o.pointerType==="touch"&&this.touches.size===0&&(this.pointerActive=false),o.pointerId===this.orbitPointerId&&(this.orbitDragging=false,this.orbitPointerId=-1),this.charging){let n=this.chargeLevel;this.charging=false,this.chargeLevel=0,n>.08&&(this.burstX=this.chargeX,this.burstY=this.chargeY,this.burstTime=performance.now()/1e3,this.burstStrength=1+n*2.2,this.burstActive=true,this.emit("charge:release",{charge:n}));}};t(e,"pointerup",i),t(e,"pointercancel",i),t(this.opts.pointerTarget==="container"?this.host:document.documentElement,"pointerleave",()=>{this.pointerActive=false;});let s=this.opts.pointerTarget==="container"?this.host:window;t(s,"pointerdown",o=>{let n=this.canvas.getBoundingClientRect();if(n.width===0||n.height===0)return;let a=(o.clientX-n.left)/n.width*2-1,c=-((o.clientY-n.top)/n.height*2-1);if(a<-1.05||a>1.05||c<-1.05||c>1.05)return;let h=a*(n.width/n.height);this.tx=h,this.ty=c,this.ux=a,this.uy=c,this.pointerActive=true,this.lastMove=performance.now(),this.touches.set(o.pointerId,{tx:h,ty:c}),this.opts.orbit&&o.button===0&&!this.orbitDragging&&(this.orbitDragging=true,this.orbitPointerId=o.pointerId,this.orbitLastX=o.clientX,this.orbitLastY=o.clientY,this.orbitYawVel=0,this.orbitPitchVel=0),this.opts.holdCharge?(this.charging=true,this.chargeLevel=.05,this.chargeX=h,this.chargeY=c):this.opts.clickBurst&&(this.burstX=h,this.burstY=c,this.burstTime=performance.now()/1e3,this.burstStrength=1,this.burstActive=true);}),t(this.host,"wheel",o=>{!this.opts.orbit||!this.opts.orbitZoom||(o.preventDefault(),this.orbitZoomTarget=Math.max(.45,Math.min(2.5,this.orbitZoomTarget*(1-o.deltaY*.0012))));},{passive:false}),typeof DeviceOrientationEvent<"u"&&t(window,"deviceorientation",o=>{if(o.gamma==null||o.beta==null)return;let n=Math.max(-1,Math.min(1,o.gamma/45)),a=Math.max(-1,Math.min(1,(o.beta-45)/45));this.tx=n*(this.canvas.width/Math.max(1,this.canvas.height)),this.ty=a,this.ux=n,this.uy=a,this.pointerActive=true,this.lastMove=performance.now();});}isStatic(){return this.reduced&&this.opts.respectReducedMotion}sync(){let t=this.supported&&!this.lost&&!this.destroyed&&!this.userPaused&&this.visible&&!this.tabHidden&&!this.isStatic();t&&!this.running?(this.running=true,this.last=performance.now(),this.acc=0,this.frames=0,this.raf=requestAnimationFrame(this.tick)):!t&&this.running&&(this.running=false,cancelAnimationFrame(this.raf));}refreshStatic(){this.supported&&!this.lost&&!this.destroyed&&this.isStatic()&&this.renderStatic();}renderStatic(){this.time=_t,this.px=this.py=this.ps=this.pvx=this.pvy=this.pSpeed=this.sx=this.sy=0,this.sScale=this.opts.scale,this.sIntensity=this.opts.intensity,this.sTilt=this.opts.tilt,this.sBloom=this.opts.bloom,this.sVignette=this.opts.vignette,this.palCurrent.set(this.pal.data),this.entranceProgress=1,this.draw();}stepMorph(t){let e=this.morphState;if(!(!e||!e.active)&&(e.progress=Math.min(1,e.progress+t/e.duration),e.progress>=1)){this.def=e.targetDef,this.opts=e.targetOpts,this.raw={...e.targetOpts},this.canvas.setAttribute("data-glowdots",this.def.name);for(let s=0;s<this.total;s++){let o=s*R;this.data[o]=this.data[o+10],this.data[o+1]=this.data[o+11],this.data[o+2]=this.data[o+12];}this.upload(),this.compileEffectProgram(),e.active=false;let i=e.resolve;this.morphState=null,this.emit("morph:done",{effect:this.def.name}),i();}}stepOrbitAndCharge(t){this.charging&&(this.chargeLevel=Math.min(1,this.chargeLevel+t*.9));let e=false,i=this.p2x,s=this.p2y;if(this.touches.size>=2){let n=0;for(let a of this.touches.values()){if(n===1){i=a.tx,s=a.ty,e=true;break}n++;}}let o=1-Math.exp(-t*12);if(this.p2x+=(i-this.p2x)*o,this.p2y+=(s-this.p2y)*o,this.p2s+=((e?1:0)-this.p2s)*o,this.opts.orbit){if(!this.orbitDragging){this.orbitYaw+=this.orbitYawVel*t,this.orbitPitch=Math.max(-1.4,Math.min(1.4,this.orbitPitch+this.orbitPitchVel*t));let a=Math.pow(this.opts.orbitDamping,t*60);this.orbitYawVel*=a,this.orbitPitchVel*=a;}let n=1-Math.exp(-t*10);this.orbitZoomScale+=(this.orbitZoomTarget-this.orbitZoomScale)*n;}else {let n=1-Math.exp(-t*6);this.orbitYaw+=(0-this.orbitYaw)*n,this.orbitPitch+=(0-this.orbitPitch)*n,this.orbitZoomScale+=(1-this.orbitZoomScale)*n,this.orbitZoomTarget=1;}}stepSmoothOptions(t){let e=this.opts.scale,i=this.opts.intensity,s=this.opts.tilt,o=this.opts.bloom,n=this.opts.vignette,a=this.opts.offset[0],c=this.opts.offset[1],h=this.opts.rotationSpeed,f=0;if(this.morphState?.active){let p=this.morphState.targetOpts;e=p.scale,i=p.intensity,s=p.tilt,o=p.bloom,n=p.vignette,a=p.offset[0],c=p.offset[1],h=p.rotationSpeed;}else if(this.scrubState?.active){let{fromOpts:p,toOpts:g,progress:y,scrollVelocity:E}=this.scrubState;e=p.scale+(g.scale-p.scale)*y,i=p.intensity+(g.intensity-p.intensity)*y,s=p.tilt+(g.tilt-p.tilt)*y,o=p.bloom+(g.bloom-p.bloom)*y,n=p.vignette+(g.vignette-p.vignette)*y,a=p.offset[0]+(g.offset[0]-p.offset[0])*y,c=p.offset[1]+(g.offset[1]-p.offset[1])*y,h=p.rotationSpeed+(g.rotationSpeed-p.rotationSpeed)*y,f=E,this.scrubState.scrollVelocity*=Math.exp(-t*8);}let l=1-Math.exp(-t*10);this.sScale+=(e-this.sScale)*l,this.sIntensity+=(i-this.sIntensity)*l,this.sTilt+=(s-this.sTilt)*l,this.sBloom+=(o-this.sBloom)*l,this.sVignette+=(n-this.sVignette)*l,this.sOffsetX+=(a-this.sOffsetX)*l,this.sOffsetY+=(c-this.sOffsetY)*l,this.sRotSpeed+=(h-this.sRotSpeed)*l;let m=1-Math.exp(-t*12);this.sScrollVel+=(f-this.sScrollVel)*m;let u=1-Math.exp(-t*8),d=this.pal.data,b=this.palCurrent;for(let p=0;p<b.length;p++)b[p]+=(d[p]-b[p])*u;}stepEntrance(t){if(this.entranceProgress>=1)return;this.entranceStart<0&&(this.entranceStart=this.time);let e=Math.max(.1,this.opts.entranceDuration);this.entranceProgress=Math.min(1,(this.time-this.entranceStart)/e),this.entranceProgress>=1&&(this.entranceProgress=1,this.emit("entrance:done"));}stepColorDrift(t){this.opts.colorDrift&&(this.colorShift=(this.colorShift+t*.02*this.opts.colorDriftSpeed)%1);}stepPointer(t,e){let i=this.opts,s=this.canvas.width/Math.max(1,this.canvas.height),o=!this.pointerActive||e-this.lastMove>3e3,n=this.tx,a=this.ty,c=this.pointerActive?1:0,h=this.ux,f=this.uy;if(o)if(i.idleMotion){let v=this.time;n=Math.sin(v*.37)*.55*s,a=Math.cos(v*.29)*.4,c=.7,h=Math.sin(v*.21)*.5,f=Math.cos(v*.17)*.35;}else c=0,h=0,f=0;let l=this.px,m=this.py,u=1-Math.exp(-t*9),d=1-Math.exp(-t*4.5),b=1-Math.exp(-t*3);this.px+=(n-this.px)*u,this.py+=(a-this.py)*u,this.ps+=(c-this.ps)*d,this.sx+=(h-this.sx)*b,this.sy+=(f-this.sy)*b;let p=1/Math.max(t,.004),g=(this.px-l)*p,y=(this.py-m)*p,E=1-Math.exp(-t*12);this.pvx+=(g-this.pvx)*E,this.pvy+=(y-this.pvy)*E;let T=Math.hypot(this.pvx,this.pvy);this.pSpeed+=(T-this.pSpeed)*E;let A=i.trailMemory;if(A>0){let v=Math.exp(-t/Math.max(.08,A*.45));for(let x=0;x<J;x++)this.trailBuf[x*3+2]*=v;if(this.trailTimer+=t,this.trailTimer>=.032){this.trailTimer=0;for(let x=J-1;x>0;x--){let _=x*3,w=(x-1)*3;this.trailBuf[_]=this.trailBuf[w],this.trailBuf[_+1]=this.trailBuf[w+1],this.trailBuf[_+2]=this.trailBuf[w+2];}this.trailBuf[0]=this.px,this.trailBuf[1]=this.py,this.trailBuf[2]=this.ps*Math.min(1,.35+this.pSpeed*.25);}}}measure(t){if(this.acc+=t,this.frames++,!(this.acc<1.5)){if(this._fps=this.frames/this.acc,this.acc=0,this.frames=0,this.warm<1){this.warm++;return}this.opts.adaptive&&this._fps<42?(this.slow++,this.emit("fpsdrop",{fps:this._fps}),this.slow>=2&&this.level<$.length-1&&(this.level++,this.slow=0,this.drawCount=Math.max(1,Math.floor(this.total*$[this.level])),this.resize(),this.emit("qualitychange",{level:this.level}))):this.slow=0;}}resize(){if(this.destroyed||!this.supported)return;let t=this.host.clientWidth,e=this.host.clientHeight;if(t===0||e===0){!this.warnedSize&&e===0&&(this.warnedSize=true,console.warn("[glowdots] The container has no height. Give it a height (e.g. min-height: 100vh)."));return}let i=Math.min(window.devicePixelRatio||1,this.opts.maxDpr)*Rt[this.level],s=Math.max(1,Math.round(t*i)),o=Math.max(1,Math.round(e*i));if((this.canvas.width!==s||this.canvas.height!==o)&&(this.canvas.width=s,this.canvas.height=o),this.dpr=i,this.postEnabled&&this.gl){let n=this.gl;this.sceneFBO&&tt(n,this.sceneFBO,s,o),this.bloomFBO1&&tt(n,this.bloomFBO1,Math.max(1,s>>1),Math.max(1,o>>1)),this.bloomFBO2&&tt(n,this.bloomFBO2,Math.max(1,s>>1),Math.max(1,o>>1));}this.refreshStatic();}draw(t=performance.now()){let e=this.gl;!e||!this.program||this.lost||e.isContextLost()||(this.postEnabled&&this.sceneFBO?(this.drawToFBO(e,t),this.postProcess(e)):this.drawScene(e,t));}drawToFBO(t,e){t.bindFramebuffer(t.FRAMEBUFFER,this.sceneFBO.fb),this.drawScene(t,e),t.bindFramebuffer(t.FRAMEBUFFER,null);}drawScene(t,e){let i=this.opts,s=this.loc,o=this.canvas.width,n=this.canvas.height;t.viewport(0,0,o,n),t.clearColor(0,0,0,0),t.clear(t.COLOR_BUFFER_BIT),i.blend==="normal"?t.blendFuncSeparate(t.SRC_ALPHA,t.ONE_MINUS_SRC_ALPHA,t.ONE,t.ONE_MINUS_SRC_ALPHA):t.blendFuncSeparate(t.SRC_ALPHA,t.ONE,t.ONE,t.ONE),t.useProgram(this.program);let a=typeof i.scrollProgress=="number"?i.scrollProgress:0,c=i.scrollSync?(a-.5)*.45:0,h=(this.time*this.sRotSpeed+this.sx*i.pointerTilt+this.orbitYaw)%wt,f=this.sTilt+c-this.sy*i.pointerTilt*.6+this.orbitPitch,l=typeof i.scrollProgress=="number"&&this.def.name==="morph"?{...i,morph:i.scrollProgress}:i,m=this.def.uniforms(l),u=!this.morphState?.active&&this.scrubState?.active?this.scrubState:null,d=this.morphState?.active?this.morphState.targetDef.uniforms(this.morphState.targetOpts):u?u.toDef.uniforms(u.toOpts):m,b=this.morphState?.active?this.morphState.progress:u?u.progress:0,p=this.morphState?.active?(i.rim??0)*(1-b)+(this.morphState.targetOpts.rim??0)*b:u?(u.fromOpts.rim??0)*(1-b)+(u.toOpts.rim??0)*b:i.rim??0,g=this.morphState?.active?this.def.extent*(1-b)+this.morphState.targetDef.extent*b:u?u.fromDef.extent*(1-b)+u.toDef.extent*b:this.def.extent,y=this.burstActive?e/1e3-this.burstTime:-1;this.burstActive&&y>1.6&&(this.burstActive=false),t.uniform1f(s.u_time,this.time),t.uniform2f(s.u_res,o,n),t.uniform1f(s.u_dpr,this.dpr),t.uniform4f(s.u_e,m[0],m[1],m[2],m[3]),t.uniform4f(s.u_e2,d[0],d[1],d[2],d[3]),t.uniform3f(s.u_rot,f,h,0),t.uniform3f(s.u_pointer,this.px,this.py,this.ps),t.uniform3f(s.u_pointer2,this.p2x,this.p2y,this.p2s),t.uniform3f(s.u_pointerVel,this.pvx,this.pvy,this.pSpeed),t.uniform4f(s.u_burst,this.burstX,this.burstY,y,this.burstActive?1:0),t.uniform1f(s.u_burstStrength,this.burstStrength),t.uniform4f(s.u_charge,this.chargeX,this.chargeY,this.chargeLevel,this.charging?1:0),t.uniform3fv(s.u_trail,this.trailBuf),t.uniform1f(s.u_trailMem,i.trailMemory),t.uniform1i(s.u_mode,Ft[i.interaction]??0),t.uniform1f(s.u_radius,Math.max(.01,i.interactionRadius)),t.uniform1f(s.u_strength,i.interactionStrength),t.uniform1f(s.u_size,i.size),t.uniform1f(s.u_intensity,this.sIntensity),t.uniform1f(s.u_rim,p),t.uniform1f(s.u_scale,this.sScale*this.orbitZoomScale),t.uniform1f(s.u_extent,g),t.uniform1f(s.u_toneSpread,i.toneSpread),t.uniform3fv(s.u_pal,this.palCurrent),t.uniform1i(s.u_n,this.pal.count),t.uniform1f(s.u_soft,i.softness),t.uniform1f(s.u_dof,i.depthOfField),t.uniform1f(s.u_entrance,this.entranceProgress),t.uniform1f(s.u_colorShift,this.colorShift),t.uniform1f(s.u_morph,b),t.uniform1f(s.u_preserveColor,i.preserveColors===false?0:1),t.uniform1f(s.u_scroll,i.scrollSync?a:0),t.uniform2f(s.u_offset,this.sOffsetX,this.sOffsetY),t.uniform1f(s.u_scrollVel,this.sScrollVel),t.bindVertexArray(this.vao),t.drawArrays(t.POINTS,0,this.drawCount);}postProcess(t){let e=this.opts,i=this.canvas.width,s=this.canvas.height,o=Math.max(1,i>>1),n=Math.max(1,s>>1);t.disable(t.BLEND),this.sBloom>.001&&this.thresholdProg&&this.blurProg&&this.bloomFBO1&&this.bloomFBO2&&(t.bindFramebuffer(t.FRAMEBUFFER,this.bloomFBO1.fb),t.viewport(0,0,o,n),t.useProgram(this.thresholdProg),t.uniform1i(t.getUniformLocation(this.thresholdProg,"u_tex"),0),t.uniform1f(t.getUniformLocation(this.thresholdProg,"u_threshold"),.35),t.activeTexture(t.TEXTURE0),t.bindTexture(t.TEXTURE_2D,this.sceneFBO.tex),t.bindVertexArray(this.postVAO),t.drawArrays(t.TRIANGLES,0,3),t.bindFramebuffer(t.FRAMEBUFFER,this.bloomFBO2.fb),t.useProgram(this.blurProg),t.uniform1i(t.getUniformLocation(this.blurProg,"u_tex"),0),t.uniform2f(t.getUniformLocation(this.blurProg,"u_dir"),e.bloomRadius/o,0),t.bindTexture(t.TEXTURE_2D,this.bloomFBO1.tex),t.drawArrays(t.TRIANGLES,0,3),t.bindFramebuffer(t.FRAMEBUFFER,this.bloomFBO1.fb),t.uniform2f(t.getUniformLocation(this.blurProg,"u_dir"),0,e.bloomRadius/n),t.bindTexture(t.TEXTURE_2D,this.bloomFBO2.tex),t.drawArrays(t.TRIANGLES,0,3)),t.bindFramebuffer(t.FRAMEBUFFER,null),t.viewport(0,0,i,s),t.useProgram(this.compositeProg),t.uniform1i(t.getUniformLocation(this.compositeProg,"u_scene"),0),t.uniform1i(t.getUniformLocation(this.compositeProg,"u_bloom"),1),t.uniform1f(t.getUniformLocation(this.compositeProg,"u_bloomIntensity"),this.sBloom),t.uniform1f(t.getUniformLocation(this.compositeProg,"u_vignette"),this.sVignette),t.uniform1f(t.getUniformLocation(this.compositeProg,"u_grain"),e.grain),t.uniform1f(t.getUniformLocation(this.compositeProg,"u_time"),this.time),t.activeTexture(t.TEXTURE0),t.bindTexture(t.TEXTURE_2D,this.sceneFBO.tex),t.activeTexture(t.TEXTURE1),t.bindTexture(t.TEXTURE_2D,this.bloomFBO1?.tex??this.sceneFBO.tex),t.bindVertexArray(this.postVAO),t.drawArrays(t.TRIANGLES,0,3),t.enable(t.BLEND);}};function zt(r,t){if(typeof window>"u"||typeof document>"u"||!r.canvas||t.stages.length<2)return {progress:0,stageIndex:0,refresh(){},destroy(){}};let e=t.stages,i=Math.min(.5,Math.max(.05,t.smoothing??.14)),s=Math.min(.75,Math.max(0,t.dwell??.36)),o=Math.min(3,Math.max(0,t.velocityStrength??1)),n=0,a=0,c=0,h=-1,f=-1,l=0,m=0,u=false,d=0,b=false,p=v=>v?typeof v=="string"?document.querySelector(v):v:null,g=()=>{let v=e.map(_=>p(_.trigger));if(v.every(Boolean)){let _=window.innerHeight*.5,w=v.map(P=>{let z=P.getBoundingClientRect();return z.top+z.height*.5});if(_<=w[0]){n=0;return}let F=w.length-1;if(_>=w[F]){n=F;return}for(let P=0;P<F;P++)if(_>=w[P]&&_<=w[P+1]){let z=Math.max(1,w[P+1]-w[P]);n=P+(_-w[P])/z;return}}else {let _=Math.max(1,document.documentElement.scrollHeight-window.innerHeight);n=Math.min(1,Math.max(0,window.scrollY/_))*(e.length-1);}},y=()=>{if(b)return;let v=a;a+=(n-a)*i,Math.abs(n-a)<5e-4&&(a=n);let x=Math.min(1.5,Math.abs(a-v)*28*o);c+=(x-c)*.25,c<.001&&(c=0);let _=e.length-1,w=Math.min(_,Math.max(0,a)),F=Math.min(_-1,Math.floor(w)),P=w-F,z=Math.min(.75,Math.max(0,e[F].hold??s)),L=z*.5,B;if(P<=L)B=0;else if(P>=1-L)B=1;else {let G=(P-L)/Math.max(1e-4,1-z);B=G*G*G*(G*(G*6-15)+10);}r.scrubMorph(e[F].effect,e[F+1].effect,B,{fromOptions:e[F].options,toOptions:e[F+1].options,scrollVelocity:c});let C=_>0?w/_:0,K=Math.round(w);K!==h&&(h=K,t.onStageChange?.(K)),Math.abs(C-f)>5e-4&&(f=C,t.onProgress?.(C)),l=requestAnimationFrame(y);},E=()=>g(),T=()=>g();window.addEventListener("scroll",E,{passive:true}),window.addEventListener("resize",T,{passive:true}),g(),a=n,l=requestAnimationFrame(y);let A=()=>{if(b||t.prewarm===false||d>=e.length-1)return;let v=()=>{b||d<e.length-1&&(r.warmMorph(e[d].effect,e[d+1].effect),d++,A());},x=window.requestIdleCallback;typeof x=="function"?(u=false,m=x(v,{timeout:600})):(u=true,m=window.setTimeout(v,60));};return A(),{get progress(){let v=Math.max(1,e.length-1);return Math.min(1,Math.max(0,a/v))},get stageIndex(){return Math.round(Math.min(e.length-1,Math.max(0,a)))},refresh:g,destroy(){b||(b=true,cancelAnimationFrame(l),m&&(u?clearTimeout(m):window.cancelIdleCallback?.(m),m=0),window.removeEventListener("scroll",E),window.removeEventListener("resize",T));}}}var Bt={float:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  vec3 p = b * u_e.x;
  p += vec3(
    flow(b * 2.0 + r.x * 4.0, t * 0.55),
    flow(b.yzx * 2.0 + r.y * 4.0, t * 0.5),
    flow(b.zxy * 2.0 + r.x * 6.0, t * 0.45)
  ) * 0.028;
  float rr = length(b);
  gEnergy = 0.58 + 0.42 * (1.0 - clamp(rr * 0.6, 0.0, 1.0));
  gTone = clamp(r.z > 0.0 ? r.z : (b.y * 0.4 + 0.5 + (r.x - 0.5) * 0.15), 0.0, 1.0);
  return p;
}`,swirl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  vec3 p = swirlY(b, 0.28, t) * u_e.x;
  p += vec3(
    flow(b * 2.2 + r.x * 3.0, t * 0.5),
    flow(b.yzx * 2.2 + r.y * 5.0, t * 0.45),
    flow(b.zxy * 2.2 + r.x * 7.0, t * 0.4)
  ) * 0.022;
  float rr = length(b.xz);
  gEnergy = 0.62 + 0.38 * (1.0 - clamp(rr * 0.65, 0.0, 1.0));
  gTone = clamp(r.z > 0.0 ? r.z : (rr * 0.75 + (r.x - 0.5) * 0.12), 0.0, 1.0);
  return p;
}`,pulse:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  float rr = length(b);
  float beat = 1.0 + 0.055 * sin(t * 1.8 - rr * 4.0);
  vec3 p = b * u_e.x * beat;
  p += normalize(b + 0.0001) * flow(b * 2.4, t * 0.7) * 0.025;
  gEnergy = 0.55 + 0.45 * sin(t * 1.8 - rr * 4.0) * 0.5 + 0.25;
  gTone = clamp(r.z > 0.0 ? r.z : (rr * 0.8 + (r.y - 0.5) * 0.12), 0.0, 1.0);
  return p;
}`,wave:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  vec3 p = b * u_e.x;
  p.y += sin(b.x * 3.5 + t * 1.1) * 0.04 + cos(b.z * 3.0 - t * 0.9) * 0.04;
  p += flow(b * 2.0 + r.x * 2.0, t * 0.5) * 0.02;
  gEnergy = 0.55 + 0.45 * clamp(b.y * 0.5 + 0.5, 0.0, 1.0);
  gTone = clamp(r.z > 0.0 ? r.z : (b.x * 0.4 + 0.5 + (r.y - 0.5) * 0.12), 0.0, 1.0);
  return p;
}`,none:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  gEnergy = 0.75 + 0.25 * r.x;
  gTone = clamp(r.z > 0.0 ? r.z : (b.y * 0.45 + 0.5), 0.0, 1.0);
  return b * u_e.x;
}`};function Ct(r){return {name:r.name,extent:r.extent??1.1,defaults:r.defaults??{},geometryKeys:r.geometryKeys??[],generate:r.generate,uniforms:r.uniforms??(()=>[1,0,0,0]),glsl:r.glsl??Bt[r.motion??"float"]}}var st={name:"sphere",extent:1,defaults:{count:26e3,size:1.5,intensity:1.3,softness:.3,dust:.14,rotationSpeed:.12,tilt:.28,pointerTilt:.35,rim:.85,band:.07,turbulence:.6},geometryKeys:["band"],generate(r,t,e,i){let s=Math.round(r*Math.min(.4,Math.max(0,t.band))),o=r-s,n=Math.PI*(3-Math.sqrt(5));for(let a=0;a<o;a++){let c=1-2*(a+.5)/o,h=Math.sqrt(Math.max(0,1-c*c)),f=a*n;i(Math.cos(f)*h,c,Math.sin(f)*h,0);}for(let a=0;a<s;a++){let c=O(e)*.42,h=O(e)*.06,f=O(e)*.34,l=Math.hypot(c,h,f);if(l>.92){let m=.92/l;c*=m,h*=m,f*=m;}i(c,h,f,1);}},uniforms:r=>[1,r.turbulence,0,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  float R = u_e.x;
  float turb = u_e.y;
  vec3 p;
  if (r.z > 0.5) {
    p = swirlY(b, 0.3, t);
    p.y += flow(vec3(b.x, b.z, r.x * 9.0) * 2.2, t * 1.1) * 0.05 * (0.4 + turb);
    p.xz *= 1.0 + 0.05 * flow(vec3(b.z, r.x * 7.0, b.x) * 2.0, t);
    p *= R;
    gEnergy = 0.85;
    gTone = 0.28;
  } else {
    vec3 n = normalize(b);
    float w = flow(n * 2.2, t * 0.8);
    p = n * R * (1.0 + w * 0.035 * turb + 0.01 * sin(t * 0.9));
    gNormal = n;
    gEnergy = 0.55;
    gTone = 0.5;
  }
  return p;
}
`};var ot={name:"galaxy",extent:1.1,defaults:{count:36e3,size:1.3,intensity:1.2,dust:.1,scale:1.15,tilt:1,rotationSpeed:0,pointerTilt:.3,arms:3,twist:3.4,thickness:1},geometryKeys:["arms","twist","thickness"],generate(r,t,e,i){let s=Math.max(1,Math.round(t.arms)),o=Math.round(r*.1);for(let n=0;n<r-o;n++){let a=Math.pow(e(),.65),h=Math.floor(e()*s)/s*Math.PI*2+a*t.twist+O(e)*.3*(1.1-a*.6),f=a+O(e)*.015;i(Math.cos(h)*f,O(e)*.05*t.thickness*(1.2-a),Math.sin(h)*f,0);}for(let n=0;n<o;n++)i(O(e)*.14,O(e)*.08*t.thickness,O(e)*.14,1);},uniforms:()=>[1,0,0,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  float rr = length(b.xz);
  vec3 p = swirlY(b, 0.45, t) * u_e.x;
  p.y += flow(vec3(b.x * 2.0, 0.0, b.z * 2.0) + r.x * 3.0, t * 0.5) * 0.03 * u_e.x;
  gEnergy = 1.0 - rr * 0.65;
  gTone = clamp(rr * 0.9, 0.0, 1.0) - 0.25;
  return p;
}
`};var it={name:"ring",extent:1,defaults:{count:24e3,size:1.4,intensity:1.3,dust:.1,scale:1.05,tilt:1.15,rotationSpeed:0,pointerTilt:.35,rings:5,spread:1},geometryKeys:["rings","spread"],generate(r,t,e,i){let s=Math.max(1,Math.round(t.rings));for(let o=0;o<r;o++){let n=Math.min(s-1,Math.floor(Math.sqrt(e())*s)),a=s===1?1:.3+.7*n/(s-1),c=e()*Math.PI*2,h=O(e)*.014*t.spread;i(Math.cos(c)*(a+h),O(e)*.012*t.spread,Math.sin(c)*(a+h),0);}},uniforms:()=>[1,0,0,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  float rr = length(b.xz);
  vec3 p = swirlY(b, 0.35, t);
  p.xz *= 1.0 + 0.03 * sin(t * 1.4 - rr * 6.0);
  p.y += flow(vec3(b.x, b.z, rr) * 2.4, t * 0.9) * 0.025;
  p *= u_e.x;
  gEnergy = 0.8;
  gTone = clamp(rr, 0.0, 1.0) - 0.2;
  return p;
}
`};var nt={name:"wave",extent:1.3,defaults:{count:3e4,size:1.3,intensity:1.2,dust:.08,scale:1.25,tilt:1.05,rotationSpeed:0,pointerTilt:.25,amplitude:.28,frequency:2.4},geometryKeys:[],generate(r,t,e,i){let s=Math.ceil(Math.sqrt(r)),o=1/Math.max(1,s-1);for(let n=0;n<r;n++){let a=n%s*o+(e()-.5)*o*.6,c=Math.floor(n/s)*o+(e()-.5)*o*.6;i((a*2-1)*1,0,(c*2-1)*.9,0);}},uniforms:r=>[1,r.amplitude,r.frequency,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  float amp = u_e.y;
  float f = u_e.z;
  float h = sin(b.x * f + t * 0.9) * 0.5
          + sin(b.z * f * 0.8 - t * 0.7) * 0.5
          + flow(vec3(b.x * 1.3, 0.0, b.z * 1.3), t) * 0.4;
  vec3 p = vec3(b.x, h * amp, b.z) * u_e.x;
  float k = clamp(h * 0.4 + 0.5, 0.0, 1.0);
  gEnergy = 0.35 + 0.65 * k;
  gTone = k * 0.7;
  return p;
}
`};var at={name:"torusKnot",extent:1,defaults:{count:28e3,size:1.4,intensity:1.3,softness:.3,dust:.12,scale:1.1,tilt:.3,rotationSpeed:.08,pointerTilt:.35,rim:.7,p:2,q:3,tube:1},geometryKeys:["p","q","tube"],generate(r,t,e,i){let s=Math.max(1,Math.round(t.p)),o=Math.max(1,Math.round(t.q)),n=Math.PI*2,a=.55,c=.22*t.tube;for(let h=0;h<r;h++){let f=h/r*n*s+e()*.04,l=e()*n,m=(a+c*Math.cos(l))*Math.cos(f),u=(a+c*Math.cos(l))*Math.sin(o/s*f),d=(a+c*Math.cos(l))*Math.sin(f);i(m+(e()-.5)*.015,u+(e()-.5)*.015,d+(e()-.5)*.015,0);}},uniforms:()=>[1,0,0,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  vec3 p = swirlY(b, 0.25, t) * u_e.x;
  p += vec3(
    flow(b * 2.5 + r.x * 3.0, t * 0.6),
    flow(b.yzx * 2.5 + r.x * 5.0, t * 0.5),
    flow(b.zxy * 2.5 + r.x * 7.0, t * 0.4)
  ) * 0.025;
  float rr = length(b.xz);
  gEnergy = 0.6 + 0.4 * (1.0 - rr);
  gTone = fract(atan(b.z, b.x) / 6.283 + 0.5);
  gNormal = normalize(b);
  return p;
}
`};var ct={name:"aurora",extent:1.4,defaults:{count:32e3,size:1.6,intensity:1.1,softness:.55,dust:.15,scale:1.2,tilt:.15,rotationSpeed:0,pointerTilt:.2,palette:"aurora",blend:"additive",ribbons:5,flowSpeed:1},geometryKeys:["ribbons"],generate(r,t,e,i){let s=Math.max(1,Math.round(t.ribbons)),o=Math.floor(r/s);for(let a=0;a<s;a++){let c=-0.6+a/Math.max(1,s-1)*1.2,h=a*1.7;for(let f=0;f<o;f++){let l=f/o*2-1,m=l*1.2,u=c+Math.sin(l*3.5+h)*.15+(e()-.5)*.08,d=Math.sin(l*2.1+h*.7)*.3+(e()-.5)*.15;i(m,u,d,a/s);}}let n=o*s;for(;n<r;)i((e()-.5)*2.4,(e()-.5)*1.2,(e()-.5)*.6,e()),n++;},uniforms:r=>[1,r.flowSpeed,0,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  float spd = u_e.y;
  vec3 p = b * u_e.x;
  // Flow field: particles drift horizontally with gentle vertical waves
  float phase = r.x * 6.283 + b.x * 2.0;
  p.x += sin(t * 0.3 * spd + phase) * 0.12;
  p.y += sin(t * 0.4 * spd + b.x * 3.0 + r.x * 4.0) * 0.08
       + flow(vec3(b.x * 1.5, b.y * 2.0, r.x * 3.0), t * 0.5 * spd) * 0.1;
  p.z += flow(vec3(b.x * 1.2, r.x * 5.0, b.z * 1.8), t * 0.35 * spd) * 0.08;
  gEnergy = 0.5 + 0.5 * sin(t * 0.2 + b.x * 2.0 + r.x * 3.0);
  gTone = clamp(r.z + sin(t * 0.15 + b.x * 1.5) * 0.3, 0.0, 1.0);
  return p;
}
`};var lt={name:"vortex",extent:1.2,defaults:{count:3e4,size:1.3,intensity:1.2,softness:.35,dust:.1,scale:1,tilt:0,rotationSpeed:0,pointerTilt:.4,depth:1,spin:1},geometryKeys:["depth"],generate(r,t,e,i){let s=Math.PI*2;for(let o=0;o<r;o++){let n=(e()*2-1)*t.depth,a=e()*s,c=.15+Math.abs(n)*.6+e()*.08;i(Math.cos(a)*c,Math.sin(a)*c,n,0);}},uniforms:r=>[1,r.spin,r.depth,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  float spin = u_e.y;
  float depth = u_e.z;
  vec3 p = b * u_e.x;
  // Particles spiral through the tunnel
  float zNorm = p.z / max(depth * u_e.x, 0.01);
  float angle = t * spin * (0.5 + abs(zNorm) * 0.5) + r.x * 6.283;
  float rr = length(p.xy);
  float c = cos(angle * 0.4); float s = sin(angle * 0.4);
  p.xy = vec2(c * p.x - s * p.y, s * p.x + c * p.y);
  // Breathing
  p.xy *= 1.0 + 0.06 * sin(t * 0.8 + zNorm * 4.0);
  p.z += sin(t * 0.3) * 0.15;
  p += vec3(
    flow(b * 2.0 + r.x * 3.0, t * 0.4),
    flow(b.yzx * 2.0 + r.x * 5.0, t * 0.35),
    0.0
  ) * 0.03;
  gEnergy = 0.4 + 0.6 * (1.0 - abs(zNorm));
  gTone = clamp(zNorm * 0.5 + 0.5 + r.x * 0.2, 0.0, 1.0);
  return p;
}
`};var ft={name:"terrain",extent:1.4,defaults:{count:36e3,size:1.2,intensity:1.1,softness:.3,dust:.06,scale:1.3,tilt:1.1,rotationSpeed:.03,pointerTilt:.3,roughness:1,ridges:3},geometryKeys:["ridges"],generate(r,t,e,i){let s=Math.ceil(Math.sqrt(r)),o=1/Math.max(1,s-1);for(let n=0;n<r;n++){let a=n%s*o+(e()-.5)*o*.5,c=Math.floor(n/s)*o+(e()-.5)*o*.5;i((a*2-1)*1.1,0,(c*2-1)*.95,0);}},uniforms:r=>[1,r.roughness,r.ridges,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  float rough = u_e.y;
  float ridges = u_e.z;
  vec3 p = vec3(b.x, 0.0, b.z) * u_e.x;
  // Multi-octave height with ridges
  float h = 0.0;
  h += sin(b.x * ridges * 2.0 + t * 0.3) * 0.3;
  h += sin(b.z * ridges * 1.6 - t * 0.25) * 0.25;
  h += flow(vec3(b.x * 2.0, 0.0, b.z * 2.0), t * 0.4) * 0.35 * rough;
  h += flow(vec3(b.x * 4.0, 0.0, b.z * 4.0), t * 0.3) * 0.15 * rough;
  // Ridge sharpening
  float ridge = abs(sin(b.x * ridges * 3.14 + b.z * ridges * 2.1 + t * 0.2));
  h += pow(ridge, 2.0) * 0.2 * rough;
  p.y = h * 0.25;
  float k = clamp(h * 0.5 + 0.5, 0.0, 1.0);
  gEnergy = 0.3 + 0.7 * k;
  gTone = k * 0.8;
  return p;
}
`};function Et(r,t,e,i,s){let a=Math.abs(Math.cos(t*r/4)/1),c=Math.abs(Math.sin(t*r/4)/1);return Math.pow(Math.pow(a,i)+Math.pow(c,s),-1/e)}var ht={name:"supershape",extent:1,defaults:{count:28e3,size:1.4,intensity:1.3,softness:.3,dust:.12,scale:1.05,tilt:.25,rotationSpeed:.1,pointerTilt:.35,rim:.8,m:6,n1:1,n2:1,n3:1},geometryKeys:["m","n1","n2","n3"],generate(r,t,e,i){let{m:s,n1:o,n2:n,n3:a}=t,c=Math.PI*2;for(let h=0;h<r;h++){let f=e()*c-Math.PI,l=e()*Math.PI-Math.PI/2,m=Et(f,s,o,n,a),u=Et(l,s,o,n,a),d=m*Math.cos(l)*u,b=d*Math.cos(f)*Math.cos(l)*.7,p=d*Math.sin(l)*.7,g=d*Math.sin(f)*Math.cos(l)*.7;i(b,p,g,0);}},uniforms:()=>[1,0,0,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  vec3 n = normalize(b);
  float w = flow(n * 2.2, t * 0.6);
  vec3 p = b * u_e.x * (1.0 + w * 0.03);
  p = swirlY(p, 0.15, t);
  gNormal = n;
  gEnergy = 0.5 + 0.5 * (1.0 - length(b) * 0.7);
  gTone = clamp(n.y * 0.5 + 0.5 + (r.x - 0.5) * 0.15, 0.0, 1.0);
  return p;
}
`};var pt={name:"smoke",extent:1.3,defaults:{count:3e4,size:2,intensity:.9,softness:.65,dust:.08,scale:1.1,tilt:.1,rotationSpeed:0,pointerTilt:.2,blend:"additive",curl:1,spread:1},geometryKeys:["spread"],generate(r,t,e,i){for(let s=0;s<r;s++){let o=O(e)*.4*t.spread,n=O(e)*.4*t.spread,a=O(e)*.3*t.spread;i(o,n,a,0);}},uniforms:r=>[1,r.curl,0,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  float curl = u_e.y;
  vec3 p = b * u_e.x;
  // Curl noise approximation using flow
  float fx = flow(p * 1.8 + vec3(0.0, 0.0, r.x * 5.0), t * 0.5);
  float fy = flow(p.yzx * 1.8 + vec3(r.x * 7.0, 0.0, 0.0), t * 0.45);
  float fz = flow(p.zxy * 1.8 + vec3(0.0, r.x * 3.0, 0.0), t * 0.4);
  p += vec3(fy - fz, fz - fx, fx - fy) * 0.12 * curl;
  // Slow inward/outward breathing
  float rr = length(p);
  p *= 1.0 + 0.08 * sin(t * 0.3 + rr * 2.0);
  gEnergy = 0.3 + 0.5 * exp(-rr * rr * 2.0);
  gTone = clamp(rr * 0.7 + sin(t * 0.2 + r.x * 4.0) * 0.2, 0.0, 1.0);
  return p;
}
`};function It(r,t,e,i){if(typeof document>"u"){let u=[];for(let d=0;d<e;d++)u.push([i()*2-1,i()*2-1]);return u}let s=document.createElement("canvas"),o=Math.min(t,256);s.width=512,s.height=256;let n=s.getContext("2d");n.fillStyle="#000",n.fillRect(0,0,512,256),n.fillStyle="#fff",n.font=`bold ${o}px system-ui, sans-serif`,n.textAlign="center",n.textBaseline="middle",n.fillText(r,256,128);let a=n.getImageData(0,0,512,256),{data:c,width:h,height:f}=a,l=[];for(let u=0;u<f;u+=2)for(let d=0;d<h;d+=2)c[(u*h+d)*4]>128&&l.push([d/h*2-1,-(u/f*2-1)]);if(l.length===0){let u=[];for(let d=0;d<e;d++)u.push([i()*2-1,i()*2-1]);return u}let m=[];for(let u=0;u<e;u++){let d=l[Math.floor(i()*l.length)];m.push([d[0]+(i()-.5)*.006,d[1]+(i()-.5)*.006]);}return m}var ut={name:"text",extent:1.1,defaults:{count:24e3,size:1.3,intensity:1.3,softness:.25,dust:.1,scale:1,tilt:0,rotationSpeed:0,pointerTilt:.15,text:"FX",fontSize:180},geometryKeys:["text","fontSize"],generate(r,t,e,i){let s=It(t.text||"FX",t.fontSize||180,r,e);for(let o=0;o<r;o++){let[n,a]=s[o]||[e()*2-1,e()*2-1];i(n*.8,a*.4,(e()-.5)*.08,0);}},uniforms:()=>[1,0,0,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  vec3 p = b * u_e.x;
  // Subtle float
  p.y += sin(t * 0.5 + b.x * 3.0 + r.x * 6.0) * 0.012;
  p.x += sin(t * 0.3 + b.y * 4.0 + r.x * 5.0) * 0.008;
  p.z += flow(vec3(b.x * 2.0, b.y * 2.0, r.x * 3.0), t * 0.4) * 0.015;
  gEnergy = 0.7 + 0.3 * r.x;
  gTone = clamp(b.x * 0.4 + 0.5 + r.y * 0.1, 0.0, 1.0);
  return p;
}
`};var mt={name:"morph",extent:1,defaults:{count:26e3,size:1.4,intensity:1.3,softness:.3,dust:.12,scale:1.05,tilt:.25,rotationSpeed:.08,pointerTilt:.35,rim:.7,morph:0},geometryKeys:[],generate(r,t,e,i){let s=Math.PI*(3-Math.sqrt(5));for(let o=0;o<r;o++){let n=1-2*(o+.5)/r,a=Math.sqrt(Math.max(0,1-n*n)),c=o*s;i(Math.cos(c)*a,n,Math.sin(c)*a,0);}},uniforms:r=>[1,Math.max(0,Math.min(1,r.morph??0)),0,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  float morph = u_e.y;
  vec3 n = normalize(b);
  // Shape A: sphere
  vec3 pA = n * u_e.x;
  // Shape B: disc (galaxy-like)
  float angle = atan(b.z, b.x);
  float rad = length(b.xz);
  vec3 pB = vec3(n.x * rad * 1.3, n.y * 0.08, n.z * rad * 1.3) * u_e.x;
  // Smooth morph
  vec3 p = mix(pA, pB, smoothstep(0.0, 1.0, morph));
  p = swirlY(p, 0.2 * (1.0 + morph), t);
  float w = flow(n * 2.2, t * 0.7);
  p += n * w * 0.025;
  gNormal = n;
  gEnergy = 0.5 + 0.4 * (1.0 - morph * abs(n.y));
  gTone = clamp(mix(n.y * 0.5 + 0.5, rad * 0.9, morph), 0.0, 1.0);
  return p;
}
`};var Ot=`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 200">
  <defs>
    <linearGradient id="g" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#67e8f9"/>
      <stop offset="50%" stop-color="#38bdf8"/>
      <stop offset="100%" stop-color="#a855f7"/>
    </linearGradient>
  </defs>
  <polygon points="100,16 178,60 178,140 100,184 22,140 22,60" fill="none" stroke="url(#g)" stroke-width="12" stroke-linejoin="round"/>
  <polygon points="100,46 148,74 148,126 100,154 52,126 52,74" fill="url(#g)" opacity="0.9"/>
  <circle cx="100" cy="100" r="18" fill="#ffffff"/>
</svg>`,Tt=new Map;function dt(r,t){let i=r instanceof HTMLImageElement?r.naturalWidth||r.width||240:r.width,s=r instanceof HTMLImageElement?r.naturalHeight||r.height||240:r.height;if(i<=0||s<=0)return [];let o=Math.min(1,240/Math.max(i,s)),n=Math.max(2,Math.round(i*o)),a=Math.max(2,Math.round(s*o)),c=document.createElement("canvas");c.width=n,c.height=a;let h=c.getContext("2d",{willReadFrequently:true});if(!h)return [];h.clearRect(0,0,n,a),h.drawImage(r,0,0,n,a);let{data:f}=h.getImageData(0,0,n,a),l=255;for(let T=3;T<f.length&&!(f[T]<l&&(l=f[T],l<200));T+=16);let m=l<200,u=f[0],d=f[1],b=f[2],p=Math.max(10,Math.round(t*255)),g=Math.max(24,Math.round(t*255)),y=1/Math.max(n,a),E=[];for(let T=0;T<a;T++)for(let A=0;A<n;A++){let v=(T*n+A)*4,x=f[v],_=f[v+1],w=f[v+2],F=f[v+3];if(m){if(F<p)continue}else {let L=x-u,B=_-d,C=w-b;if(Math.sqrt(L*L+B*B+C*C)<g)continue}let P=(A-n*.5)*y*1.9,z=-((T-a*.5)*y)*1.9;E.push({x:P,y:z,r:x/255,g:_/255,b:w/255});}return E}function kt(r,t){return typeof r=="string"?`${r}::${t.toFixed(2)}`:null}function Ut(r,t,e){let i=kt(r,t),s=Tt.get(i);if(s)return s.status==="ready"?s.points:(s.status==="loading"&&e&&(s.callbacks.add(e.refresh),s.errorCallbacks.add(f=>e.emit("asset:error",f))),[]);let o={status:"loading",points:[],callbacks:new Set(e?[e.refresh]:[]),errorCallbacks:new Set(e?[f=>e.emit("asset:error",f)]:[])};Tt.set(i,o);let n=r.trim(),a=n.startsWith("<svg")||n.startsWith("<?xml"),c=null,h=new Image;if(h.crossOrigin="anonymous",h.onload=()=>{try{o.points=dt(h,t),o.status="ready",c&&URL.revokeObjectURL(c),o.callbacks.forEach(f=>f()),o.callbacks.clear(),e?.emit("asset:loaded",{count:o.points.length});}catch(f){o.status="error",c&&URL.revokeObjectURL(c),o.errorCallbacks.forEach(l=>l(f)),o.errorCallbacks.clear();}},h.onerror=f=>{o.status="error",c&&URL.revokeObjectURL(c),o.errorCallbacks.forEach(l=>l(f)),o.errorCallbacks.clear();},a){let f=new Blob([n],{type:"image/svg+xml;charset=utf-8"});c=URL.createObjectURL(f),h.src=c;}else h.src=n;return []}var gt={name:"logo",extent:1.1,defaults:{count:28e3,size:1.4,intensity:1.25,softness:.25,dust:.08,scale:1,tilt:0,rotationSpeed:0,pointerTilt:.2,source:Ot,threshold:.18,preserveColors:true,depth:.06},geometryKeys:["source","threshold","depth"],generate(r,t,e,i,s){let o=t.source||Ot,n=typeof t.threshold=="number"?t.threshold:.18,a=typeof t.depth=="number"?t.depth:.06,c=[];if(typeof document<"u"&&(typeof o=="string"?c=Ut(o,n,s):o instanceof HTMLCanvasElement?c=dt(o,n):o instanceof HTMLImageElement&&(o.complete&&o.naturalWidth>0?c=dt(o,n):s&&o.addEventListener("load",()=>{s.refresh(),s.emit("asset:loaded");},{once:true}))),c.length===0){let h=Math.PI*2;for(let f=0;f<r;f++){let l=f/r*h,m=.45+(e()-.5)*.04;i(Math.cos(l)*m,Math.sin(l)*m,(e()-.5)*a,0);}return}for(let h=0;h<r;h++){let f=c[Math.floor(e()*c.length)],l=(e()-.5)*.009,m=(e()-.5)*.009,u=(e()-.5)*a;i(f.x+l,f.y+m,u,0,f.r,f.g,f.b);}},uniforms:r=>[1,r.preserveColors===false?0:1,0,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  vec3 p = b * u_e.x;
  p.z += flow(vec3(b.x * 2.5, b.y * 2.5, r.x * 4.0), t * 0.5) * 0.015;
  p.y += sin(t * 0.6 + b.x * 2.5 + r.x * 6.0) * 0.006;
  gEnergy = 0.78 + 0.22 * r.x;
  gTone = clamp(b.x * 0.45 + 0.5 + (r.y - 0.5) * 0.1, 0.0, 1.0);
  return p;
}
`};var De=(r,t={})=>D(st,r,t),Ae=(r,t={})=>D(ot,r,t),Fe=(r,t={})=>D(it,r,t),Re=(r,t={})=>D(nt,r,t),Le=(r,t={})=>D(at,r,t),ze=(r,t={})=>D(ct,r,t),Be=(r,t={})=>D(lt,r,t),Ce=(r,t={})=>D(ft,r,t),Ie=(r,t={})=>D(ht,r,t),ke=(r,t={})=>D(pt,r,t),Ue=(r,t={})=>D(ut,r,t),Ve=(r,t={})=>D(mt,r,t),Ge=(r,t={})=>D(gt,r,t),q={sphere:st,galaxy:ot,ring:it,wave:nt,torusKnot:at,aurora:ct,vortex:lt,terrain:ft,supershape:ht,smoke:pt,text:ut,morph:mt,logo:gt};Mt(q);function Ne(r,t,e={}){let i=q[r];if(!i)throw new Error(`[glowdots] Unknown effect "${String(r)}". Available: ${Object.keys(q).join(", ")}`);return D(i,t,e)}function Ye(r){return {...Y,...q[r].defaults}}exports.COMMON_DEFAULTS=Y;exports.PALETTES=X;exports.aurora=ze;exports.auroraDef=ct;exports.createEffect=Ne;exports.defaultsFor=Ye;exports.defineShape=Ct;exports.effectDefs=q;exports.galaxy=Ae;exports.galaxyDef=ot;exports.gauss=O;exports.logo=Ge;exports.logoDef=gt;exports.morph=Ve;exports.morphDef=mt;exports.mountEffect=D;exports.mulberry32=N;exports.resolvePalette=k;exports.ring=Fe;exports.ringDef=it;exports.scrollStory=zt;exports.smoke=ke;exports.smokeDef=pt;exports.sphere=De;exports.sphereDef=st;exports.supershape=Ie;exports.supershapeDef=ht;exports.terrain=Ce;exports.terrainDef=ft;exports.text=Ue;exports.textDef=ut;exports.torusKnot=Le;exports.torusKnotDef=at;exports.vortex=Be;exports.vortexDef=lt;exports.wave=Re;exports.waveDef=nt;
})(window.GLOWDOTS = window.GLOWDOTS || {});
