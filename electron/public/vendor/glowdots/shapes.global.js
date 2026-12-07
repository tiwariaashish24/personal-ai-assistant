/* glowdots shapes.cjs (vendored, MIT) */
(function (exports) {
'use strict';var j={palette:"ember",count:24e3,size:1.5,intensity:1.2,softness:.3,dust:.12,scale:1,speed:1,rotationSpeed:.1,tilt:.2,pointerTilt:.3,interaction:"repel",interactionRadius:.35,interactionStrength:.6,idleMotion:true,toneSpread:1,blend:"additive",maxDpr:2,adaptive:true,pauseOffscreen:true,respectReducedMotion:true,seed:1337,pointerTarget:"window",bloom:0,bloomRadius:8,depthOfField:0,vignette:0,grain:0,entranceDuration:0,clickBurst:false,holdCharge:false,orbit:false,orbitZoom:false,orbitDamping:.92,trailMemory:0,scrollSync:false,offset:[0,0],colorDrift:false,colorDriftSpeed:1},S=(o,t,e)=>Math.min(e,Math.max(t,o)),E=(o,t)=>typeof o=="number"&&Number.isFinite(o)?o:t;function L(o,t){let e={};for(let r of Object.keys(t))t[r]!==void 0&&(e[r]=t[r]);let n={...j,...o.defaults},i={...n,...e};return i.count=S(Math.floor(E(i.count,n.count)),100,5e5),i.dust=S(E(i.dust,n.dust),0,1),i.size=S(E(i.size,n.size),.1,24),i.intensity=S(E(i.intensity,n.intensity),0,10),i.softness=S(E(i.softness,n.softness),0,1),i.scale=S(E(i.scale,n.scale),.1,10),i.speed=S(E(i.speed,n.speed),0,10),i.maxDpr=S(E(i.maxDpr,n.maxDpr),1,3),i.toneSpread=S(E(i.toneSpread,n.toneSpread),0,1),i.seed=Math.floor(E(i.seed,n.seed)),i.bloom=S(E(i.bloom,n.bloom),0,3),i.bloomRadius=S(E(i.bloomRadius,n.bloomRadius),1,32),i.depthOfField=S(E(i.depthOfField,n.depthOfField),0,2),i.vignette=S(E(i.vignette,n.vignette),0,1),i.grain=S(E(i.grain,n.grain),0,1),i.entranceDuration=S(E(i.entranceDuration,n.entranceDuration),0,10),i.trailMemory=S(E(i.trailMemory,n.trailMemory),0,5),i.orbitDamping=S(E(i.orbitDamping,n.orbitDamping),.75,.99),i.colorDriftSpeed=S(E(i.colorDriftSpeed,n.colorDriftSpeed),0,5),typeof i.scrollProgress=="number"&&(i.scrollProgress=S(i.scrollProgress,0,1)),!Array.isArray(i.offset)||i.offset.length<2?i.offset=[0,0]:i.offset=[S(E(i.offset[0],0),-1.5,1.5),S(E(i.offset[1],0),-1.5,1.5)],["none","repel","attract","swirl","ripple"].includes(i.interaction)||(i.interaction="repel"),i.blend!=="normal"&&(i.blend="additive"),i}var K={ember:["#fff6d6","#ffd36b","#ff9a3c","#d9531e"],aurora:["#d8fff0","#5dffc0","#33b5ff","#7a5cff"],mono:["#ffffff","#cfd6e0","#8b94a3","#4a5262"],ocean:["#e6fbff","#7fe3ff","#2f8cff","#1b3cc4"],sunset:["#ffe9d1","#ff9fa8","#ff5d8f","#7a3cff"],neon:["#f4ffb0","#7dff6b","#00e0ff","#ff3df2"],daylight:["#1a1a2e","#16213e","#0f3460","#533483"],frost:["#2d3436","#636e72","#74b9ff","#0984e3"],earth:["#2d1b00","#6b4226","#a0522d","#228b22"]},V=8;function fe(o){let t=o.trim().replace(/^#/,"");if(t.length===3&&(t=t.split("").map(n=>n+n).join("")),!/^[0-9a-fA-F]{6}$/.test(t))return [1,1,1];let e=parseInt(t,16);return [(e>>16&255)/255,(e>>8&255)/255,(e&255)/255]}function U(o){let t;Array.isArray(o)&&o.length>0?t=o:typeof o=="string"&&K[o]?t=K[o]:typeof o=="string"&&o.trim().startsWith("#")?t=[o,o]:t=K.ember,t=t.slice(0,V),t.length===1&&(t=[t[0],t[0]]);let e=new Float32Array(V*3);return t.forEach((n,i)=>e.set(fe(n),i*3)),{data:e,count:t.length}}function X(o){let t=o>>>0;return ()=>{t=t+1831565813>>>0;let e=t;return e=Math.imul(e^e>>>15,e|1),e^=e+Math.imul(e^e>>>7,e|61),((e^e>>>14)>>>0)/4294967296}}function v(o){return (o()+o()+o()+o()-2)*1.732}var le=`#version 300 es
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

`,he=`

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
`;function Z(o,t){let e=(t??"vec3 effectPosition(vec3 b, vec4 r, float t) { return b; }").replace(/\beffectPosition\b/g,"effectTarget").replace(/\bu_e\b/g,"u_e2");return le+o+`
`+e+`
`+he}var $=`#version 300 es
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
`,Y=`#version 300 es
precision highp float;
out vec2 v_uv;
void main() {
  int id = gl_VertexID;
  v_uv = vec2(float((id << 1) & 2), float(id & 2));
  gl_Position = vec4(v_uv * 2.0 - 1.0, 0.0, 1.0);
}
`,Nt=`#version 300 es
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
`,Vt=`#version 300 es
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
`,Xt=`#version 300 es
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
`;function Gt(o,t,e){let n=o.createShader(t);if(!n)throw new Error("[glowdots] Could not create shader");if(o.shaderSource(n,e),o.compileShader(n),!o.getShaderParameter(n,o.COMPILE_STATUS)){let i=o.getShaderInfoLog(n);throw o.deleteShader(n),new Error("[glowdots] Shader compile error: "+i)}return n}function I(o,t,e){let n=Gt(o,o.VERTEX_SHADER,t),i=Gt(o,o.FRAGMENT_SHADER,e),r=o.createProgram();if(!r)throw new Error("[glowdots] Could not create program");if(o.attachShader(r,n),o.attachShader(r,i),o.bindAttribLocation(r,0,"a_pos"),o.bindAttribLocation(r,1,"a_rand"),o.bindAttribLocation(r,2,"a_color"),o.bindAttribLocation(r,3,"a_target"),o.linkProgram(r),o.deleteShader(n),o.deleteShader(i),!o.getProgramParameter(r,o.LINK_STATUS)){let s=o.getProgramInfoLog(r);throw o.deleteProgram(r),new Error("[glowdots] Program link error: "+s)}return r}var pe={none:0,repel:1,attract:2,swirl:3,ripple:4},J=[1,.75,.5,.35],ue=[1,1,.85,.7],Yt=6,qt=Math.PI*2,P=13,Q=6,Wt=["u_time","u_res","u_dpr","u_e","u_e2","u_rot","u_pointer","u_pointer2","u_pointerVel","u_burst","u_burstStrength","u_charge","u_trail","u_trailMem","u_mode","u_radius","u_strength","u_size","u_intensity","u_rim","u_scale","u_extent","u_toneSpread","u_pal","u_n","u_soft","u_dof","u_entrance","u_colorShift","u_morph","u_preserveColor","u_scroll","u_offset","u_scrollVel"];function me(){return {canvas:null,fps:0,update(){},morphTo:()=>Promise.resolve(),scrubMorph(){},warmMorph(){},pause(){},resume(){},destroy(){},on:()=>()=>{}}}function y(o,t,e={}){if(typeof window>"u"||typeof document>"u")return me();let n=typeof t=="string"?document.querySelector(t):t;if(!n)throw new Error(`[glowdots] Target not found: ${String(t)}`);return new st(o,n,e)}var C={};function q(o){C=o;}function tt(o,t,e){let n=o.createTexture();o.bindTexture(o.TEXTURE_2D,n),o.texImage2D(o.TEXTURE_2D,0,o.RGBA8,t,e,0,o.RGBA,o.UNSIGNED_BYTE,null),o.texParameteri(o.TEXTURE_2D,o.TEXTURE_MIN_FILTER,o.LINEAR),o.texParameteri(o.TEXTURE_2D,o.TEXTURE_MAG_FILTER,o.LINEAR),o.texParameteri(o.TEXTURE_2D,o.TEXTURE_WRAP_S,o.CLAMP_TO_EDGE),o.texParameteri(o.TEXTURE_2D,o.TEXTURE_WRAP_T,o.CLAMP_TO_EDGE);let i=o.createFramebuffer();return o.bindFramebuffer(o.FRAMEBUFFER,i),o.framebufferTexture2D(o.FRAMEBUFFER,o.COLOR_ATTACHMENT0,o.TEXTURE_2D,n,0),o.bindFramebuffer(o.FRAMEBUFFER,null),{fb:i,tex:n,w:t,h:e}}function et(o,t,e,n){return t.w===e&&t.h===n||(o.bindTexture(o.TEXTURE_2D,t.tex),o.texImage2D(o.TEXTURE_2D,0,o.RGBA8,e,n,0,o.RGBA,o.UNSIGNED_BYTE,null),t.w=e,t.h=n),t}function ot(o,t){o.deleteFramebuffer(t.fb),o.deleteTexture(t.tex);}var st=class{constructor(t,e,n){this.def=t;this.host=e;this.gl=null;this.program=null;this.vao=null;this.vbo=null;this.loc={};this.data=new Float32Array(0);this.total=0;this.drawCount=0;this.palCurrent=new Float32Array(V*3);this.handlers=new Map;this.level=0;this.dpr=1;this.time=Yt;this.last=0;this.raf=0;this.running=false;this.userPaused=false;this.visible=true;this.tabHidden=false;this.reduced=false;this.lost=false;this.destroyed=false;this.supported=false;this.pointerActive=false;this.lastMove=-1e9;this.tx=0;this.ty=0;this.ux=0;this.uy=0;this.px=0;this.py=0;this.ps=0;this.pvx=0;this.pvy=0;this.pSpeed=0;this.sx=0;this.sy=0;this.frames=0;this.acc=0;this.warm=0;this.slow=0;this._fps=60;this.warnedSize=false;this.cleanups=[];this.restore={};this.sScale=1;this.sIntensity=1.2;this.sTilt=.2;this.sBloom=0;this.sVignette=0;this.trailBuf=new Float32Array(Q*3);this.trailTimer=0;this.postEnabled=false;this.sceneFBO=null;this.bloomFBO1=null;this.bloomFBO2=null;this.thresholdProg=null;this.blurProg=null;this.compositeProg=null;this.postVAO=null;this.entranceProgress=1;this.entranceStart=0;this.burstTime=-100;this.burstX=0;this.burstY=0;this.burstActive=false;this.burstStrength=1;this.touches=new Map;this.p2x=0;this.p2y=0;this.p2s=0;this.charging=false;this.chargeLevel=0;this.chargeX=0;this.chargeY=0;this.orbitDragging=false;this.orbitPointerId=-1;this.orbitLastX=0;this.orbitLastY=0;this.orbitYaw=0;this.orbitPitch=0;this.orbitYawVel=0;this.orbitPitchVel=0;this.orbitZoomTarget=1;this.orbitZoomScale=1;this.colorShift=0;this.sOffsetX=0;this.sOffsetY=0;this.sScrollVel=0;this.sRotSpeed=.1;this.programCache=new Map;this.morphState=null;this.scrubState=null;this.tick=t=>{if(!this.running)return;let e=Math.max((t-this.last)/1e3,1e-4);this.last=t;let n=Math.min(e,.05);this.time+=n*this.opts.speed,this.stepPointer(n,t),this.stepOrbitAndCharge(n),this.stepSmoothOptions(n),this.stepMorph(n),this.stepEntrance(n),this.stepColorDrift(n),this.draw(t),this.measure(e),this.raf=requestAnimationFrame(this.tick);};this.raw={...n},this.opts=L(t,this.raw),this.pal=U(this.opts.palette),this.palCurrent.set(this.pal.data),this.sScale=this.opts.scale,this.sIntensity=this.opts.intensity,this.sTilt=this.opts.tilt,this.sBloom=this.opts.bloom,this.sVignette=this.opts.vignette,this.sOffsetX=this.opts.offset[0],this.sOffsetY=this.opts.offset[1],this.sRotSpeed=this.opts.rotationSpeed,getComputedStyle(e).position==="static"&&(this.restore.position=e.style.position,e.style.position="relative"),this.restore.isolation=e.style.isolation,e.style.isolation="isolate";let r=document.createElement("canvas");if(r.setAttribute("aria-hidden","true"),r.setAttribute("data-glowdots",t.name),r.style.cssText="position:absolute;inset:0;width:100%;height:100%;display:block;pointer-events:none;z-index:-1;",e.insertBefore(r,e.firstChild),this.canvas=r,this.opts.on)for(let[s,a]of Object.entries(this.opts.on))a&&this.on(s,a);this.opts.entranceDuration>0&&(this.entranceProgress=0,this.entranceStart=-1),this.initGL(),this.bindEnvironment(),this.resize(),this.sync(),queueMicrotask(()=>{this.destroyed||this.emit(this.supported?"ready":"unsupported");});}get fps(){return this._fps}on(t,e){let n=this.handlers.get(t);return n||this.handlers.set(t,n=new Set),n.add(e),()=>n.delete(e)}update(t){if(this.destroyed)return;let e=this.opts;this.raw={...this.raw,...t},this.opts=L(this.def,this.raw),this.pal=U(this.opts.palette),["count","dust","seed",...this.def.geometryKeys].some(s=>e[s]!==this.opts[s])&&this.gl&&this.supported&&!this.lost&&(this.buildGeometry(),this.upload()),e.maxDpr!==this.opts.maxDpr&&this.resize();let r=this.opts.bloom>0||this.opts.vignette>0||this.opts.grain>0;r!==this.postEnabled&&this.gl&&this.supported&&!this.lost&&(r?this.initPost():this.cleanupPost()),this.sync(),this.refreshStatic();}morphTo(t,e={}){if(this.destroyed||!this.gl||!this.supported||this.lost)return Promise.resolve();let n=typeof t=="string"?C[t]:t;if(!n)throw new Error(`[glowdots] Unknown morph target "${String(t)}"`);this.morphState?.active&&this.morphState.resolve(),this.scrubState=null;let i=Math.max(.1,e.duration??1.2),r={...this.raw,...e.options||{}},s=L(n,r),a=this.opts.count,c=()=>{let l=X(s.seed),f=new Float32Array(a*3),h=new Float32Array(a*3).fill(-1),p=0,u=(b,m,g,M=0,O=-1,D=-1,A=-1)=>{if(p>=a)return;let w=p*3;f[w]=b,f[w+1]=m,f[w+2]=g,O>=0&&(h[w]=O,h[w+1]=D,h[w+2]=A),p++;};n.generate(a,s,l,u,{refresh:()=>{this.destroyed||this.lost||!this.gl||this.morphState?.active&&this.morphState.targetDef===n&&(c(),this.upload());},emit:(b,m)=>this.emit(b,m)});let d=0;for(let b=0;b<this.total;b++){let m=b*P;if(this.data[m+6]<.5){let g=d%Math.max(1,p)*3;this.data[m+10]=f[g],this.data[m+11]=f[g+1],this.data[m+12]=f[g+2],h[g]>=0&&(this.data[m+7]=h[g],this.data[m+8]=h[g+1],this.data[m+9]=h[g+2]),d++;}else this.data[m+10]=this.data[m],this.data[m+11]=this.data[m+1],this.data[m+12]=this.data[m+2];}};return c(),this.upload(),this.compileEffectProgram(n.glsl),new Promise(l=>{this.morphState={active:true,progress:0,duration:i,targetDef:n,targetOpts:s,resolve:l};})}scrubMorph(t,e,n,i={}){if(this.destroyed||!this.gl||!this.supported||this.lost)return;let r=typeof t=="string"?C[t]:t;if(!r)throw new Error(`[glowdots] Unknown scrub source "${String(t)}"`);let s=typeof e=="string"?C[e]:e;if(!s)throw new Error(`[glowdots] Unknown scrub target "${String(e)}"`);this.morphState?.active&&(this.morphState.resolve(),this.morphState=null);let a=Math.max(0,Math.min(1,Number.isFinite(n)?n:0)),c=i.fromOptions?JSON.stringify(i.fromOptions):"",l=i.toOptions?JSON.stringify(i.toOptions):"";if(this.scrubState?.active&&this.scrubState.fromDef===r&&this.scrubState.toDef===s&&this.scrubState.fromOptSig===c&&this.scrubState.toOptSig===l)this.scrubState&&(this.scrubState.progress=a,typeof i.scrollVelocity=="number"&&(this.scrubState.scrollVelocity=Math.min(2,Math.max(0,i.scrollVelocity))));else {let h=L(r,{...this.raw,...i.fromOptions||{}}),p=L(s,{...this.raw,...i.toOptions||{}}),u=U(h.palette),d=U(p.palette);this.def=r,this.opts=h,this.buildGeometry();let b=this.opts.count,m=X(p.seed),g=new Float32Array(b*3),M=new Float32Array(b*3).fill(-1),O=0,D=(w,_,T,R=0,N=-1,W=-1,H=-1)=>{if(O>=b)return;let z=O*3;g[z]=w,g[z+1]=_,g[z+2]=T,N>=0&&(M[z]=N,M[z+1]=W,M[z+2]=H),O++;};s.generate(b,p,m,D,{refresh:()=>{},emit:(w,_)=>this.emit(w,_)});let A=0;for(let w=0;w<this.total;w++){let _=w*P;if(this.data[_+6]<.5){let T=A%Math.max(1,O)*3;this.data[_+10]=g[T],this.data[_+11]=g[T+1],this.data[_+12]=g[T+2],M[T]>=0&&(this.data[_+7]=M[T],this.data[_+8]=M[T+1],this.data[_+9]=M[T+2]),A++;}else this.data[_+10]=this.data[_],this.data[_+11]=this.data[_+1],this.data[_+12]=this.data[_+2];}this.upload(),this.compileEffectProgram(s.glsl),this.scrubState={active:true,progress:a,fromDef:r,toDef:s,fromOpts:h,toOpts:p,fromOptSig:c,toOptSig:l,fromPal:u,toPal:d,scrollVelocity:Math.min(2,Math.max(0,i.scrollVelocity??0))};}if(this.scrubState){let{fromPal:h,toPal:p}=this.scrubState,u=new Float32Array(h.data.length);for(let d=0;d<u.length;d++)u[d]=h.data[d]*(1-a)+p.data[d]*a;this.pal={data:u,count:a<.5?h.count:p.count};}this.running||this.refreshStatic();}warmMorph(t,e){if(this.destroyed||!this.gl||!this.supported||this.lost)return;let n=typeof t=="string"?C[t]:t,i=typeof e=="string"?C[e]:e;if(!n||!i)return;let r=`${n.glsl}::${i.glsl}`;if(this.programCache.has(r))return;let s=this.gl,a=I(s,Z(n.glsl,i.glsl),$),c={};for(let l of Wt)c[l]=s.getUniformLocation(a,l);this.programCache.set(r,{program:a,loc:c});}pause(){this.userPaused=true,this.sync();}resume(){this.userPaused=false,this.sync();}destroy(){if(this.destroyed)return;this.destroyed=true,this.running=false,cancelAnimationFrame(this.raf),this.morphState?.active&&(this.morphState.resolve(),this.morphState=null),this.cleanups.forEach(e=>e()),this.cleanups=[];let t=this.gl;if(t){this.cleanupPost(),this.vbo&&t.deleteBuffer(this.vbo),this.vao&&t.deleteVertexArray(this.vao);let e=new Set;for(let n of this.programCache.values())e.has(n.program)||(t.deleteProgram(n.program),e.add(n.program));this.programCache.clear(),this.program&&!e.has(this.program)&&t.deleteProgram(this.program),t.getExtension("WEBGL_lose_context")?.loseContext();}this.canvas.remove(),this.restore.position!==void 0&&(this.host.style.position=this.restore.position),this.host.style.isolation=this.restore.isolation??"",this.handlers.clear(),this.gl=null,this.data=new Float32Array(0);}emit(t,e){this.handlers.get(t)?.forEach(n=>{try{n(e);}catch(i){console.error("[glowdots] handler error",i);}});}initGL(){let t=this.canvas.getContext("webgl2",{alpha:true,antialias:false,premultipliedAlpha:true,powerPreference:"high-performance",preserveDrawingBuffer:false});if(!t){this.canvas.style.display="none";return}this.gl=t;try{this.buildGeometry(),this.buildGL(),this.supported=!0,(this.opts.bloom>0||this.opts.vignette>0||this.opts.grain>0)&&this.initPost();}catch(e){console.error(e),this.canvas.style.display="none";}}compileEffectProgram(t){let e=this.gl,n=`${this.def.glsl}::${t??""}`,i=this.programCache.get(n);if(i){this.program=i.program,this.loc=i.loc;return}let r=I(e,Z(this.def.glsl,t),$),s={};for(let a of Wt)s[a]=e.getUniformLocation(r,a);this.programCache.set(n,{program:r,loc:s}),this.program=r,this.loc=s;}buildGL(){let t=this.gl;this.programCache.clear(),this.compileEffectProgram(),this.vao=t.createVertexArray(),this.vbo=t.createBuffer(),t.bindVertexArray(this.vao),t.bindBuffer(t.ARRAY_BUFFER,this.vbo),t.enableVertexAttribArray(0),t.vertexAttribPointer(0,3,t.FLOAT,false,P*4,0),t.enableVertexAttribArray(1),t.vertexAttribPointer(1,4,t.FLOAT,false,P*4,12),t.enableVertexAttribArray(2),t.vertexAttribPointer(2,3,t.FLOAT,false,P*4,28),t.enableVertexAttribArray(3),t.vertexAttribPointer(3,3,t.FLOAT,false,P*4,40),this.upload(),t.enable(t.BLEND);}initPost(){let t=this.gl;if(!t||this.postEnabled)return;let e=this.canvas.width||1,n=this.canvas.height||1,i=Math.max(1,e>>1),r=Math.max(1,n>>1);this.sceneFBO=tt(t,e,n),this.bloomFBO1=tt(t,i,r),this.bloomFBO2=tt(t,i,r),this.thresholdProg=I(t,Y,Nt),this.blurProg=I(t,Y,Vt),this.compositeProg=I(t,Y,Xt),this.postVAO=t.createVertexArray(),this.postEnabled=true;}cleanupPost(){let t=this.gl;!t||!this.postEnabled||(this.sceneFBO&&ot(t,this.sceneFBO),this.bloomFBO1&&ot(t,this.bloomFBO1),this.bloomFBO2&&ot(t,this.bloomFBO2),this.thresholdProg&&t.deleteProgram(this.thresholdProg),this.blurProg&&t.deleteProgram(this.blurProg),this.compositeProg&&t.deleteProgram(this.compositeProg),this.postVAO&&t.deleteVertexArray(this.postVAO),this.sceneFBO=this.bloomFBO1=this.bloomFBO2=null,this.thresholdProg=this.blurProg=this.compositeProg=null,this.postVAO=null,this.postEnabled=false);}upload(){let t=this.gl;!t||!this.vbo||(t.bindBuffer(t.ARRAY_BUFFER,this.vbo),t.bufferData(t.ARRAY_BUFFER,this.data,t.STATIC_DRAW));}buildGeometry(){let t=this.opts,e=X(t.seed),n=t.count,i=Math.floor(n*t.dust),r=n+i,s=new Float32Array(r*P),a=0,c=(f,h,p,u=0,d=-1,b=-1,m=-1)=>{if(a>=n)return;let g=a*P;s[g]=f,s[g+1]=h,s[g+2]=p,s[g+3]=e(),s[g+4]=e(),s[g+5]=u,s[g+6]=0,s[g+7]=d,s[g+8]=b,s[g+9]=m,s[g+10]=f,s[g+11]=h,s[g+12]=p,a++;};for(this.def.generate(n,t,e,c,{refresh:()=>{this.destroyed||!this.gl||!this.supported||this.lost||(this.buildGeometry(),this.upload(),this.refreshStatic());},emit:(f,h)=>this.emit(f,h)});a<n;)c(0,0,0,0);for(let f=0;f<i;f++){let h=(n+f)*P,p=e()*2-1,u=e()*qt,d=Math.sqrt(1-p*p),b=.95+Math.pow(e(),1.4)*1.5,m=Math.cos(u)*d*b,g=p*b,M=Math.sin(u)*d*b;s[h]=m,s[h+1]=g,s[h+2]=M,s[h+3]=e(),s[h+4]=e(),s[h+5]=0,s[h+6]=1,s[h+7]=-1,s[h+8]=-1,s[h+9]=-1,s[h+10]=m,s[h+11]=g,s[h+12]=M;}let l=new Float32Array(P);for(let f=r-1;f>0;f--){let h=Math.floor(e()*(f+1));if(f===h)continue;let p=f*P,u=h*P;l.set(s.subarray(p,p+P)),s.copyWithin(p,u,u+P),s.set(l,u);}this.data=s,this.total=r,this.drawCount=Math.max(1,Math.floor(r*J[this.level]));}bindEnvironment(){let t=(r,s,a,c)=>{r.addEventListener(s,a,c),this.cleanups.push(()=>r.removeEventListener(s,a,c));};if(t(document,"visibilitychange",()=>{this.tabHidden=document.hidden,this.sync();}),typeof ResizeObserver<"u"){let r=new ResizeObserver(()=>this.resize());r.observe(this.host),this.cleanups.push(()=>r.disconnect());}else t(window,"resize",()=>this.resize());if(this.opts.pauseOffscreen&&typeof IntersectionObserver<"u"){let r=new IntersectionObserver(s=>{this.visible=s[s.length-1].isIntersecting,this.sync();});r.observe(this.host),this.cleanups.push(()=>r.disconnect());}if(typeof matchMedia<"u"){let r=matchMedia("(prefers-reduced-motion: reduce)");this.reduced=r.matches,t(r,"change",()=>{this.reduced=r.matches,this.sync(),this.refreshStatic();});}t(this.canvas,"webglcontextlost",r=>{r.preventDefault(),this.lost=true,this.sync(),this.emit("contextlost");}),t(this.canvas,"webglcontextrestored",()=>{try{this.buildGL(),(this.opts.bloom>0||this.opts.vignette>0||this.opts.grain>0)&&this.initPost(),this.lost=!1,this.sync(),this.refreshStatic(),this.emit("contextrestored");}catch(r){console.error(r);}});let e=this.opts.pointerTarget==="container"?this.host:window;t(e,"pointermove",r=>{let s=this.canvas.getBoundingClientRect();if(s.width===0||s.height===0)return;let a=(r.clientX-s.left)/s.width*2-1,c=-((r.clientY-s.top)/s.height*2-1),l=s.width/s.height,f=a>=-1.25&&a<=1.25&&c>=-1.25&&c<=1.25;if(this.pointerActive=f,f){let h=a*l;this.tx=h,this.ty=c,this.ux=a,this.uy=c,this.lastMove=performance.now(),this.touches.has(r.pointerId)&&this.touches.set(r.pointerId,{tx:h,ty:c}),this.charging&&(this.chargeX=h,this.chargeY=c);}if(this.opts.orbit&&this.orbitDragging&&r.pointerId===this.orbitPointerId){let h=r.clientX-this.orbitLastX,p=r.clientY-this.orbitLastY;this.orbitLastX=r.clientX,this.orbitLastY=r.clientY;let u=.0065,d=h*u,b=p*u;this.orbitYaw+=d,this.orbitPitch=Math.max(-1.4,Math.min(1.4,this.orbitPitch+b)),this.orbitYawVel=d*45,this.orbitPitchVel=b*45;}});let n=r=>{if(this.touches.delete(r.pointerId),r.pointerType==="touch"&&this.touches.size===0&&(this.pointerActive=false),r.pointerId===this.orbitPointerId&&(this.orbitDragging=false,this.orbitPointerId=-1),this.charging){let s=this.chargeLevel;this.charging=false,this.chargeLevel=0,s>.08&&(this.burstX=this.chargeX,this.burstY=this.chargeY,this.burstTime=performance.now()/1e3,this.burstStrength=1+s*2.2,this.burstActive=true,this.emit("charge:release",{charge:s}));}};t(e,"pointerup",n),t(e,"pointercancel",n),t(this.opts.pointerTarget==="container"?this.host:document.documentElement,"pointerleave",()=>{this.pointerActive=false;});let i=this.opts.pointerTarget==="container"?this.host:window;t(i,"pointerdown",r=>{let s=this.canvas.getBoundingClientRect();if(s.width===0||s.height===0)return;let a=(r.clientX-s.left)/s.width*2-1,c=-((r.clientY-s.top)/s.height*2-1);if(a<-1.05||a>1.05||c<-1.05||c>1.05)return;let l=a*(s.width/s.height);this.tx=l,this.ty=c,this.ux=a,this.uy=c,this.pointerActive=true,this.lastMove=performance.now(),this.touches.set(r.pointerId,{tx:l,ty:c}),this.opts.orbit&&r.button===0&&!this.orbitDragging&&(this.orbitDragging=true,this.orbitPointerId=r.pointerId,this.orbitLastX=r.clientX,this.orbitLastY=r.clientY,this.orbitYawVel=0,this.orbitPitchVel=0),this.opts.holdCharge?(this.charging=true,this.chargeLevel=.05,this.chargeX=l,this.chargeY=c):this.opts.clickBurst&&(this.burstX=l,this.burstY=c,this.burstTime=performance.now()/1e3,this.burstStrength=1,this.burstActive=true);}),t(this.host,"wheel",r=>{!this.opts.orbit||!this.opts.orbitZoom||(r.preventDefault(),this.orbitZoomTarget=Math.max(.45,Math.min(2.5,this.orbitZoomTarget*(1-r.deltaY*.0012))));},{passive:false}),typeof DeviceOrientationEvent<"u"&&t(window,"deviceorientation",r=>{if(r.gamma==null||r.beta==null)return;let s=Math.max(-1,Math.min(1,r.gamma/45)),a=Math.max(-1,Math.min(1,(r.beta-45)/45));this.tx=s*(this.canvas.width/Math.max(1,this.canvas.height)),this.ty=a,this.ux=s,this.uy=a,this.pointerActive=true,this.lastMove=performance.now();});}isStatic(){return this.reduced&&this.opts.respectReducedMotion}sync(){let t=this.supported&&!this.lost&&!this.destroyed&&!this.userPaused&&this.visible&&!this.tabHidden&&!this.isStatic();t&&!this.running?(this.running=true,this.last=performance.now(),this.acc=0,this.frames=0,this.raf=requestAnimationFrame(this.tick)):!t&&this.running&&(this.running=false,cancelAnimationFrame(this.raf));}refreshStatic(){this.supported&&!this.lost&&!this.destroyed&&this.isStatic()&&this.renderStatic();}renderStatic(){this.time=Yt,this.px=this.py=this.ps=this.pvx=this.pvy=this.pSpeed=this.sx=this.sy=0,this.sScale=this.opts.scale,this.sIntensity=this.opts.intensity,this.sTilt=this.opts.tilt,this.sBloom=this.opts.bloom,this.sVignette=this.opts.vignette,this.palCurrent.set(this.pal.data),this.entranceProgress=1,this.draw();}stepMorph(t){let e=this.morphState;if(!(!e||!e.active)&&(e.progress=Math.min(1,e.progress+t/e.duration),e.progress>=1)){this.def=e.targetDef,this.opts=e.targetOpts,this.raw={...e.targetOpts},this.canvas.setAttribute("data-glowdots",this.def.name);for(let i=0;i<this.total;i++){let r=i*P;this.data[r]=this.data[r+10],this.data[r+1]=this.data[r+11],this.data[r+2]=this.data[r+12];}this.upload(),this.compileEffectProgram(),e.active=false;let n=e.resolve;this.morphState=null,this.emit("morph:done",{effect:this.def.name}),n();}}stepOrbitAndCharge(t){this.charging&&(this.chargeLevel=Math.min(1,this.chargeLevel+t*.9));let e=false,n=this.p2x,i=this.p2y;if(this.touches.size>=2){let s=0;for(let a of this.touches.values()){if(s===1){n=a.tx,i=a.ty,e=true;break}s++;}}let r=1-Math.exp(-t*12);if(this.p2x+=(n-this.p2x)*r,this.p2y+=(i-this.p2y)*r,this.p2s+=((e?1:0)-this.p2s)*r,this.opts.orbit){if(!this.orbitDragging){this.orbitYaw+=this.orbitYawVel*t,this.orbitPitch=Math.max(-1.4,Math.min(1.4,this.orbitPitch+this.orbitPitchVel*t));let a=Math.pow(this.opts.orbitDamping,t*60);this.orbitYawVel*=a,this.orbitPitchVel*=a;}let s=1-Math.exp(-t*10);this.orbitZoomScale+=(this.orbitZoomTarget-this.orbitZoomScale)*s;}else {let s=1-Math.exp(-t*6);this.orbitYaw+=(0-this.orbitYaw)*s,this.orbitPitch+=(0-this.orbitPitch)*s,this.orbitZoomScale+=(1-this.orbitZoomScale)*s,this.orbitZoomTarget=1;}}stepSmoothOptions(t){let e=this.opts.scale,n=this.opts.intensity,i=this.opts.tilt,r=this.opts.bloom,s=this.opts.vignette,a=this.opts.offset[0],c=this.opts.offset[1],l=this.opts.rotationSpeed,f=0;if(this.morphState?.active){let m=this.morphState.targetOpts;e=m.scale,n=m.intensity,i=m.tilt,r=m.bloom,s=m.vignette,a=m.offset[0],c=m.offset[1],l=m.rotationSpeed;}else if(this.scrubState?.active){let{fromOpts:m,toOpts:g,progress:M,scrollVelocity:O}=this.scrubState;e=m.scale+(g.scale-m.scale)*M,n=m.intensity+(g.intensity-m.intensity)*M,i=m.tilt+(g.tilt-m.tilt)*M,r=m.bloom+(g.bloom-m.bloom)*M,s=m.vignette+(g.vignette-m.vignette)*M,a=m.offset[0]+(g.offset[0]-m.offset[0])*M,c=m.offset[1]+(g.offset[1]-m.offset[1])*M,l=m.rotationSpeed+(g.rotationSpeed-m.rotationSpeed)*M,f=O,this.scrubState.scrollVelocity*=Math.exp(-t*8);}let h=1-Math.exp(-t*10);this.sScale+=(e-this.sScale)*h,this.sIntensity+=(n-this.sIntensity)*h,this.sTilt+=(i-this.sTilt)*h,this.sBloom+=(r-this.sBloom)*h,this.sVignette+=(s-this.sVignette)*h,this.sOffsetX+=(a-this.sOffsetX)*h,this.sOffsetY+=(c-this.sOffsetY)*h,this.sRotSpeed+=(l-this.sRotSpeed)*h;let p=1-Math.exp(-t*12);this.sScrollVel+=(f-this.sScrollVel)*p;let u=1-Math.exp(-t*8),d=this.pal.data,b=this.palCurrent;for(let m=0;m<b.length;m++)b[m]+=(d[m]-b[m])*u;}stepEntrance(t){if(this.entranceProgress>=1)return;this.entranceStart<0&&(this.entranceStart=this.time);let e=Math.max(.1,this.opts.entranceDuration);this.entranceProgress=Math.min(1,(this.time-this.entranceStart)/e),this.entranceProgress>=1&&(this.entranceProgress=1,this.emit("entrance:done"));}stepColorDrift(t){this.opts.colorDrift&&(this.colorShift=(this.colorShift+t*.02*this.opts.colorDriftSpeed)%1);}stepPointer(t,e){let n=this.opts,i=this.canvas.width/Math.max(1,this.canvas.height),r=!this.pointerActive||e-this.lastMove>3e3,s=this.tx,a=this.ty,c=this.pointerActive?1:0,l=this.ux,f=this.uy;if(r)if(n.idleMotion){let w=this.time;s=Math.sin(w*.37)*.55*i,a=Math.cos(w*.29)*.4,c=.7,l=Math.sin(w*.21)*.5,f=Math.cos(w*.17)*.35;}else c=0,l=0,f=0;let h=this.px,p=this.py,u=1-Math.exp(-t*9),d=1-Math.exp(-t*4.5),b=1-Math.exp(-t*3);this.px+=(s-this.px)*u,this.py+=(a-this.py)*u,this.ps+=(c-this.ps)*d,this.sx+=(l-this.sx)*b,this.sy+=(f-this.sy)*b;let m=1/Math.max(t,.004),g=(this.px-h)*m,M=(this.py-p)*m,O=1-Math.exp(-t*12);this.pvx+=(g-this.pvx)*O,this.pvy+=(M-this.pvy)*O;let D=Math.hypot(this.pvx,this.pvy);this.pSpeed+=(D-this.pSpeed)*O;let A=n.trailMemory;if(A>0){let w=Math.exp(-t/Math.max(.08,A*.45));for(let _=0;_<Q;_++)this.trailBuf[_*3+2]*=w;if(this.trailTimer+=t,this.trailTimer>=.032){this.trailTimer=0;for(let _=Q-1;_>0;_--){let T=_*3,R=(_-1)*3;this.trailBuf[T]=this.trailBuf[R],this.trailBuf[T+1]=this.trailBuf[R+1],this.trailBuf[T+2]=this.trailBuf[R+2];}this.trailBuf[0]=this.px,this.trailBuf[1]=this.py,this.trailBuf[2]=this.ps*Math.min(1,.35+this.pSpeed*.25);}}}measure(t){if(this.acc+=t,this.frames++,!(this.acc<1.5)){if(this._fps=this.frames/this.acc,this.acc=0,this.frames=0,this.warm<1){this.warm++;return}this.opts.adaptive&&this._fps<42?(this.slow++,this.emit("fpsdrop",{fps:this._fps}),this.slow>=2&&this.level<J.length-1&&(this.level++,this.slow=0,this.drawCount=Math.max(1,Math.floor(this.total*J[this.level])),this.resize(),this.emit("qualitychange",{level:this.level}))):this.slow=0;}}resize(){if(this.destroyed||!this.supported)return;let t=this.host.clientWidth,e=this.host.clientHeight;if(t===0||e===0){!this.warnedSize&&e===0&&(this.warnedSize=true,console.warn("[glowdots] The container has no height. Give it a height (e.g. min-height: 100vh)."));return}let n=Math.min(window.devicePixelRatio||1,this.opts.maxDpr)*ue[this.level],i=Math.max(1,Math.round(t*n)),r=Math.max(1,Math.round(e*n));if((this.canvas.width!==i||this.canvas.height!==r)&&(this.canvas.width=i,this.canvas.height=r),this.dpr=n,this.postEnabled&&this.gl){let s=this.gl;this.sceneFBO&&et(s,this.sceneFBO,i,r),this.bloomFBO1&&et(s,this.bloomFBO1,Math.max(1,i>>1),Math.max(1,r>>1)),this.bloomFBO2&&et(s,this.bloomFBO2,Math.max(1,i>>1),Math.max(1,r>>1));}this.refreshStatic();}draw(t=performance.now()){let e=this.gl;!e||!this.program||this.lost||e.isContextLost()||(this.postEnabled&&this.sceneFBO?(this.drawToFBO(e,t),this.postProcess(e)):this.drawScene(e,t));}drawToFBO(t,e){t.bindFramebuffer(t.FRAMEBUFFER,this.sceneFBO.fb),this.drawScene(t,e),t.bindFramebuffer(t.FRAMEBUFFER,null);}drawScene(t,e){let n=this.opts,i=this.loc,r=this.canvas.width,s=this.canvas.height;t.viewport(0,0,r,s),t.clearColor(0,0,0,0),t.clear(t.COLOR_BUFFER_BIT),n.blend==="normal"?t.blendFuncSeparate(t.SRC_ALPHA,t.ONE_MINUS_SRC_ALPHA,t.ONE,t.ONE_MINUS_SRC_ALPHA):t.blendFuncSeparate(t.SRC_ALPHA,t.ONE,t.ONE,t.ONE),t.useProgram(this.program);let a=typeof n.scrollProgress=="number"?n.scrollProgress:0,c=n.scrollSync?(a-.5)*.45:0,l=(this.time*this.sRotSpeed+this.sx*n.pointerTilt+this.orbitYaw)%qt,f=this.sTilt+c-this.sy*n.pointerTilt*.6+this.orbitPitch,h=typeof n.scrollProgress=="number"&&this.def.name==="morph"?{...n,morph:n.scrollProgress}:n,p=this.def.uniforms(h),u=!this.morphState?.active&&this.scrubState?.active?this.scrubState:null,d=this.morphState?.active?this.morphState.targetDef.uniforms(this.morphState.targetOpts):u?u.toDef.uniforms(u.toOpts):p,b=this.morphState?.active?this.morphState.progress:u?u.progress:0,m=this.morphState?.active?(n.rim??0)*(1-b)+(this.morphState.targetOpts.rim??0)*b:u?(u.fromOpts.rim??0)*(1-b)+(u.toOpts.rim??0)*b:n.rim??0,g=this.morphState?.active?this.def.extent*(1-b)+this.morphState.targetDef.extent*b:u?u.fromDef.extent*(1-b)+u.toDef.extent*b:this.def.extent,M=this.burstActive?e/1e3-this.burstTime:-1;this.burstActive&&M>1.6&&(this.burstActive=false),t.uniform1f(i.u_time,this.time),t.uniform2f(i.u_res,r,s),t.uniform1f(i.u_dpr,this.dpr),t.uniform4f(i.u_e,p[0],p[1],p[2],p[3]),t.uniform4f(i.u_e2,d[0],d[1],d[2],d[3]),t.uniform3f(i.u_rot,f,l,0),t.uniform3f(i.u_pointer,this.px,this.py,this.ps),t.uniform3f(i.u_pointer2,this.p2x,this.p2y,this.p2s),t.uniform3f(i.u_pointerVel,this.pvx,this.pvy,this.pSpeed),t.uniform4f(i.u_burst,this.burstX,this.burstY,M,this.burstActive?1:0),t.uniform1f(i.u_burstStrength,this.burstStrength),t.uniform4f(i.u_charge,this.chargeX,this.chargeY,this.chargeLevel,this.charging?1:0),t.uniform3fv(i.u_trail,this.trailBuf),t.uniform1f(i.u_trailMem,n.trailMemory),t.uniform1i(i.u_mode,pe[n.interaction]??0),t.uniform1f(i.u_radius,Math.max(.01,n.interactionRadius)),t.uniform1f(i.u_strength,n.interactionStrength),t.uniform1f(i.u_size,n.size),t.uniform1f(i.u_intensity,this.sIntensity),t.uniform1f(i.u_rim,m),t.uniform1f(i.u_scale,this.sScale*this.orbitZoomScale),t.uniform1f(i.u_extent,g),t.uniform1f(i.u_toneSpread,n.toneSpread),t.uniform3fv(i.u_pal,this.palCurrent),t.uniform1i(i.u_n,this.pal.count),t.uniform1f(i.u_soft,n.softness),t.uniform1f(i.u_dof,n.depthOfField),t.uniform1f(i.u_entrance,this.entranceProgress),t.uniform1f(i.u_colorShift,this.colorShift),t.uniform1f(i.u_morph,b),t.uniform1f(i.u_preserveColor,n.preserveColors===false?0:1),t.uniform1f(i.u_scroll,n.scrollSync?a:0),t.uniform2f(i.u_offset,this.sOffsetX,this.sOffsetY),t.uniform1f(i.u_scrollVel,this.sScrollVel),t.bindVertexArray(this.vao),t.drawArrays(t.POINTS,0,this.drawCount);}postProcess(t){let e=this.opts,n=this.canvas.width,i=this.canvas.height,r=Math.max(1,n>>1),s=Math.max(1,i>>1);t.disable(t.BLEND),this.sBloom>.001&&this.thresholdProg&&this.blurProg&&this.bloomFBO1&&this.bloomFBO2&&(t.bindFramebuffer(t.FRAMEBUFFER,this.bloomFBO1.fb),t.viewport(0,0,r,s),t.useProgram(this.thresholdProg),t.uniform1i(t.getUniformLocation(this.thresholdProg,"u_tex"),0),t.uniform1f(t.getUniformLocation(this.thresholdProg,"u_threshold"),.35),t.activeTexture(t.TEXTURE0),t.bindTexture(t.TEXTURE_2D,this.sceneFBO.tex),t.bindVertexArray(this.postVAO),t.drawArrays(t.TRIANGLES,0,3),t.bindFramebuffer(t.FRAMEBUFFER,this.bloomFBO2.fb),t.useProgram(this.blurProg),t.uniform1i(t.getUniformLocation(this.blurProg,"u_tex"),0),t.uniform2f(t.getUniformLocation(this.blurProg,"u_dir"),e.bloomRadius/r,0),t.bindTexture(t.TEXTURE_2D,this.bloomFBO1.tex),t.drawArrays(t.TRIANGLES,0,3),t.bindFramebuffer(t.FRAMEBUFFER,this.bloomFBO1.fb),t.uniform2f(t.getUniformLocation(this.blurProg,"u_dir"),0,e.bloomRadius/s),t.bindTexture(t.TEXTURE_2D,this.bloomFBO2.tex),t.drawArrays(t.TRIANGLES,0,3)),t.bindFramebuffer(t.FRAMEBUFFER,null),t.viewport(0,0,n,i),t.useProgram(this.compositeProg),t.uniform1i(t.getUniformLocation(this.compositeProg,"u_scene"),0),t.uniform1i(t.getUniformLocation(this.compositeProg,"u_bloom"),1),t.uniform1f(t.getUniformLocation(this.compositeProg,"u_bloomIntensity"),this.sBloom),t.uniform1f(t.getUniformLocation(this.compositeProg,"u_vignette"),this.sVignette),t.uniform1f(t.getUniformLocation(this.compositeProg,"u_grain"),e.grain),t.uniform1f(t.getUniformLocation(this.compositeProg,"u_time"),this.time),t.activeTexture(t.TEXTURE0),t.bindTexture(t.TEXTURE_2D,this.sceneFBO.tex),t.activeTexture(t.TEXTURE1),t.bindTexture(t.TEXTURE_2D,this.bloomFBO1?.tex??this.sceneFBO.tex),t.bindVertexArray(this.postVAO),t.drawArrays(t.TRIANGLES,0,3),t.enable(t.BLEND);}};var Ht={name:"sphere",extent:1,defaults:{count:26e3,size:1.5,intensity:1.3,softness:.3,dust:.14,rotationSpeed:.12,tilt:.28,pointerTilt:.35,rim:.85,band:.07,turbulence:.6},geometryKeys:["band"],generate(o,t,e,n){let i=Math.round(o*Math.min(.4,Math.max(0,t.band))),r=o-i,s=Math.PI*(3-Math.sqrt(5));for(let a=0;a<r;a++){let c=1-2*(a+.5)/r,l=Math.sqrt(Math.max(0,1-c*c)),f=a*s;n(Math.cos(f)*l,c,Math.sin(f)*l,0);}for(let a=0;a<i;a++){let c=v(e)*.42,l=v(e)*.06,f=v(e)*.34,h=Math.hypot(c,l,f);if(h>.92){let p=.92/h;c*=p,l*=p,f*=p;}n(c,l,f,1);}},uniforms:o=>[1,o.turbulence,0,0],glsl:`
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
`};var jt={name:"galaxy",extent:1.1,defaults:{count:36e3,size:1.3,intensity:1.2,dust:.1,scale:1.15,tilt:1,rotationSpeed:0,pointerTilt:.3,arms:3,twist:3.4,thickness:1},geometryKeys:["arms","twist","thickness"],generate(o,t,e,n){let i=Math.max(1,Math.round(t.arms)),r=Math.round(o*.1);for(let s=0;s<o-r;s++){let a=Math.pow(e(),.65),l=Math.floor(e()*i)/i*Math.PI*2+a*t.twist+v(e)*.3*(1.1-a*.6),f=a+v(e)*.015;n(Math.cos(l)*f,v(e)*.05*t.thickness*(1.2-a),Math.sin(l)*f,0);}for(let s=0;s<r;s++)n(v(e)*.14,v(e)*.08*t.thickness,v(e)*.14,1);},uniforms:()=>[1,0,0,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  float rr = length(b.xz);
  vec3 p = swirlY(b, 0.45, t) * u_e.x;
  p.y += flow(vec3(b.x * 2.0, 0.0, b.z * 2.0) + r.x * 3.0, t * 0.5) * 0.03 * u_e.x;
  gEnergy = 1.0 - rr * 0.65;
  gTone = clamp(rr * 0.9, 0.0, 1.0) - 0.25;
  return p;
}
`};var Kt={name:"ring",extent:1,defaults:{count:24e3,size:1.4,intensity:1.3,dust:.1,scale:1.05,tilt:1.15,rotationSpeed:0,pointerTilt:.35,rings:5,spread:1},geometryKeys:["rings","spread"],generate(o,t,e,n){let i=Math.max(1,Math.round(t.rings));for(let r=0;r<o;r++){let s=Math.min(i-1,Math.floor(Math.sqrt(e())*i)),a=i===1?1:.3+.7*s/(i-1),c=e()*Math.PI*2,l=v(e)*.014*t.spread;n(Math.cos(c)*(a+l),v(e)*.012*t.spread,Math.sin(c)*(a+l),0);}},uniforms:()=>[1,0,0,0],glsl:`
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
`};var Zt={name:"wave",extent:1.3,defaults:{count:3e4,size:1.3,intensity:1.2,dust:.08,scale:1.25,tilt:1.05,rotationSpeed:0,pointerTilt:.25,amplitude:.28,frequency:2.4},geometryKeys:[],generate(o,t,e,n){let i=Math.ceil(Math.sqrt(o)),r=1/Math.max(1,i-1);for(let s=0;s<o;s++){let a=s%i*r+(e()-.5)*r*.6,c=Math.floor(s/i)*r+(e()-.5)*r*.6;n((a*2-1)*1,0,(c*2-1)*.9,0);}},uniforms:o=>[1,o.amplitude,o.frequency,0],glsl:`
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
`};var $t={name:"torusKnot",extent:1,defaults:{count:28e3,size:1.4,intensity:1.3,softness:.3,dust:.12,scale:1.1,tilt:.3,rotationSpeed:.08,pointerTilt:.35,rim:.7,p:2,q:3,tube:1},geometryKeys:["p","q","tube"],generate(o,t,e,n){let i=Math.max(1,Math.round(t.p)),r=Math.max(1,Math.round(t.q)),s=Math.PI*2,a=.55,c=.22*t.tube;for(let l=0;l<o;l++){let f=l/o*s*i+e()*.04,h=e()*s,p=(a+c*Math.cos(h))*Math.cos(f),u=(a+c*Math.cos(h))*Math.sin(r/i*f),d=(a+c*Math.cos(h))*Math.sin(f);n(p+(e()-.5)*.015,u+(e()-.5)*.015,d+(e()-.5)*.015,0);}},uniforms:()=>[1,0,0,0],glsl:`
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
`};var Jt={name:"aurora",extent:1.4,defaults:{count:32e3,size:1.6,intensity:1.1,softness:.55,dust:.15,scale:1.2,tilt:.15,rotationSpeed:0,pointerTilt:.2,palette:"aurora",blend:"additive",ribbons:5,flowSpeed:1},geometryKeys:["ribbons"],generate(o,t,e,n){let i=Math.max(1,Math.round(t.ribbons)),r=Math.floor(o/i);for(let a=0;a<i;a++){let c=-0.6+a/Math.max(1,i-1)*1.2,l=a*1.7;for(let f=0;f<r;f++){let h=f/r*2-1,p=h*1.2,u=c+Math.sin(h*3.5+l)*.15+(e()-.5)*.08,d=Math.sin(h*2.1+l*.7)*.3+(e()-.5)*.15;n(p,u,d,a/i);}}let s=r*i;for(;s<o;)n((e()-.5)*2.4,(e()-.5)*1.2,(e()-.5)*.6,e()),s++;},uniforms:o=>[1,o.flowSpeed,0,0],glsl:`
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
`};var Qt={name:"vortex",extent:1.2,defaults:{count:3e4,size:1.3,intensity:1.2,softness:.35,dust:.1,scale:1,tilt:0,rotationSpeed:0,pointerTilt:.4,depth:1,spin:1},geometryKeys:["depth"],generate(o,t,e,n){let i=Math.PI*2;for(let r=0;r<o;r++){let s=(e()*2-1)*t.depth,a=e()*i,c=.15+Math.abs(s)*.6+e()*.08;n(Math.cos(a)*c,Math.sin(a)*c,s,0);}},uniforms:o=>[1,o.spin,o.depth,0],glsl:`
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
`};var te={name:"terrain",extent:1.4,defaults:{count:36e3,size:1.2,intensity:1.1,softness:.3,dust:.06,scale:1.3,tilt:1.1,rotationSpeed:.03,pointerTilt:.3,roughness:1,ridges:3},geometryKeys:["ridges"],generate(o,t,e,n){let i=Math.ceil(Math.sqrt(o)),r=1/Math.max(1,i-1);for(let s=0;s<o;s++){let a=s%i*r+(e()-.5)*r*.5,c=Math.floor(s/i)*r+(e()-.5)*r*.5;n((a*2-1)*1.1,0,(c*2-1)*.95,0);}},uniforms:o=>[1,o.roughness,o.ridges,0],glsl:`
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
`};function ee(o,t,e,n,i){let a=Math.abs(Math.cos(t*o/4)/1),c=Math.abs(Math.sin(t*o/4)/1);return Math.pow(Math.pow(a,n)+Math.pow(c,i),-1/e)}var oe={name:"supershape",extent:1,defaults:{count:28e3,size:1.4,intensity:1.3,softness:.3,dust:.12,scale:1.05,tilt:.25,rotationSpeed:.1,pointerTilt:.35,rim:.8,m:6,n1:1,n2:1,n3:1},geometryKeys:["m","n1","n2","n3"],generate(o,t,e,n){let{m:i,n1:r,n2:s,n3:a}=t,c=Math.PI*2;for(let l=0;l<o;l++){let f=e()*c-Math.PI,h=e()*Math.PI-Math.PI/2,p=ee(f,i,r,s,a),u=ee(h,i,r,s,a),d=p*Math.cos(h)*u,b=d*Math.cos(f)*Math.cos(h)*.7,m=d*Math.sin(h)*.7,g=d*Math.sin(f)*Math.cos(h)*.7;n(b,m,g,0);}},uniforms:()=>[1,0,0,0],glsl:`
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
`};var se={name:"smoke",extent:1.3,defaults:{count:3e4,size:2,intensity:.9,softness:.65,dust:.08,scale:1.1,tilt:.1,rotationSpeed:0,pointerTilt:.2,blend:"additive",curl:1,spread:1},geometryKeys:["spread"],generate(o,t,e,n){for(let i=0;i<o;i++){let r=v(e)*.4*t.spread,s=v(e)*.4*t.spread,a=v(e)*.3*t.spread;n(r,s,a,0);}},uniforms:o=>[1,o.curl,0,0],glsl:`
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
`};function de(o,t,e,n){if(typeof document>"u"){let u=[];for(let d=0;d<e;d++)u.push([n()*2-1,n()*2-1]);return u}let i=document.createElement("canvas"),r=Math.min(t,256);i.width=512,i.height=256;let s=i.getContext("2d");s.fillStyle="#000",s.fillRect(0,0,512,256),s.fillStyle="#fff",s.font=`bold ${r}px system-ui, sans-serif`,s.textAlign="center",s.textBaseline="middle",s.fillText(o,256,128);let a=s.getImageData(0,0,512,256),{data:c,width:l,height:f}=a,h=[];for(let u=0;u<f;u+=2)for(let d=0;d<l;d+=2)c[(u*l+d)*4]>128&&h.push([d/l*2-1,-(u/f*2-1)]);if(h.length===0){let u=[];for(let d=0;d<e;d++)u.push([n()*2-1,n()*2-1]);return u}let p=[];for(let u=0;u<e;u++){let d=h[Math.floor(n()*h.length)];p.push([d[0]+(n()-.5)*.006,d[1]+(n()-.5)*.006]);}return p}var re={name:"text",extent:1.1,defaults:{count:24e3,size:1.3,intensity:1.3,softness:.25,dust:.1,scale:1,tilt:0,rotationSpeed:0,pointerTilt:.15,text:"FX",fontSize:180},geometryKeys:["text","fontSize"],generate(o,t,e,n){let i=de(t.text||"FX",t.fontSize||180,o,e);for(let r=0;r<o;r++){let[s,a]=i[r]||[e()*2-1,e()*2-1];n(s*.8,a*.4,(e()-.5)*.08,0);}},uniforms:()=>[1,0,0,0],glsl:`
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
`};var ie={name:"morph",extent:1,defaults:{count:26e3,size:1.4,intensity:1.3,softness:.3,dust:.12,scale:1.05,tilt:.25,rotationSpeed:.08,pointerTilt:.35,rim:.7,morph:0},geometryKeys:[],generate(o,t,e,n){let i=Math.PI*(3-Math.sqrt(5));for(let r=0;r<o;r++){let s=1-2*(r+.5)/o,a=Math.sqrt(Math.max(0,1-s*s)),c=r*i;n(Math.cos(c)*a,s,Math.sin(c)*a,0);}},uniforms:o=>[1,Math.max(0,Math.min(1,o.morph??0)),0,0],glsl:`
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
`};var ne=`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 200">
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
</svg>`,ae=new Map;function rt(o,t){let n=o instanceof HTMLImageElement?o.naturalWidth||o.width||240:o.width,i=o instanceof HTMLImageElement?o.naturalHeight||o.height||240:o.height;if(n<=0||i<=0)return [];let r=Math.min(1,240/Math.max(n,i)),s=Math.max(2,Math.round(n*r)),a=Math.max(2,Math.round(i*r)),c=document.createElement("canvas");c.width=s,c.height=a;let l=c.getContext("2d",{willReadFrequently:true});if(!l)return [];l.clearRect(0,0,s,a),l.drawImage(o,0,0,s,a);let{data:f}=l.getImageData(0,0,s,a),h=255;for(let D=3;D<f.length&&!(f[D]<h&&(h=f[D],h<200));D+=16);let p=h<200,u=f[0],d=f[1],b=f[2],m=Math.max(10,Math.round(t*255)),g=Math.max(24,Math.round(t*255)),M=1/Math.max(s,a),O=[];for(let D=0;D<a;D++)for(let A=0;A<s;A++){let w=(D*s+A)*4,_=f[w],T=f[w+1],R=f[w+2],N=f[w+3];if(p){if(N<m)continue}else {let z=_-u,kt=T-d,Ut=R-b;if(Math.sqrt(z*z+kt*kt+Ut*Ut)<g)continue}let W=(A-s*.5)*M*1.9,H=-((D-a*.5)*M)*1.9;O.push({x:W,y:H,r:_/255,g:T/255,b:R/255});}return O}function be(o,t){return typeof o=="string"?`${o}::${t.toFixed(2)}`:null}function ge(o,t,e){let n=be(o,t),i=ae.get(n);if(i)return i.status==="ready"?i.points:(i.status==="loading"&&e&&(i.callbacks.add(e.refresh),i.errorCallbacks.add(f=>e.emit("asset:error",f))),[]);let r={status:"loading",points:[],callbacks:new Set(e?[e.refresh]:[]),errorCallbacks:new Set(e?[f=>e.emit("asset:error",f)]:[])};ae.set(n,r);let s=o.trim(),a=s.startsWith("<svg")||s.startsWith("<?xml"),c=null,l=new Image;if(l.crossOrigin="anonymous",l.onload=()=>{try{r.points=rt(l,t),r.status="ready",c&&URL.revokeObjectURL(c),r.callbacks.forEach(f=>f()),r.callbacks.clear(),e?.emit("asset:loaded",{count:r.points.length});}catch(f){r.status="error",c&&URL.revokeObjectURL(c),r.errorCallbacks.forEach(h=>h(f)),r.errorCallbacks.clear();}},l.onerror=f=>{r.status="error",c&&URL.revokeObjectURL(c),r.errorCallbacks.forEach(h=>h(f)),r.errorCallbacks.clear();},a){let f=new Blob([s],{type:"image/svg+xml;charset=utf-8"});c=URL.createObjectURL(f),l.src=c;}else l.src=s;return []}var ce={name:"logo",extent:1.1,defaults:{count:28e3,size:1.4,intensity:1.25,softness:.25,dust:.08,scale:1,tilt:0,rotationSpeed:0,pointerTilt:.2,source:ne,threshold:.18,preserveColors:true,depth:.06},geometryKeys:["source","threshold","depth"],generate(o,t,e,n,i){let r=t.source||ne,s=typeof t.threshold=="number"?t.threshold:.18,a=typeof t.depth=="number"?t.depth:.06,c=[];if(typeof document<"u"&&(typeof r=="string"?c=ge(r,s,i):r instanceof HTMLCanvasElement?c=rt(r,s):r instanceof HTMLImageElement&&(r.complete&&r.naturalWidth>0?c=rt(r,s):i&&r.addEventListener("load",()=>{i.refresh(),i.emit("asset:loaded");},{once:true}))),c.length===0){let l=Math.PI*2;for(let f=0;f<o;f++){let h=f/o*l,p=.45+(e()-.5)*.04;n(Math.cos(h)*p,Math.sin(h)*p,(e()-.5)*a,0);}return}for(let l=0;l<o;l++){let f=c[Math.floor(e()*c.length)],h=(e()-.5)*.009,p=(e()-.5)*.009,u=(e()-.5)*a;n(f.x+h,f.y+p,u,0,f.r,f.g,f.b);}},uniforms:o=>[1,o.preserveColors===false?0:1,0,0],glsl:`
vec3 effectPosition(vec3 b, vec4 r, float t) {
  vec3 p = b * u_e.x;
  p.z += flow(vec3(b.x * 2.5, b.y * 2.5, r.x * 4.0), t * 0.5) * 0.015;
  p.y += sin(t * 0.6 + b.x * 2.5 + r.x * 6.0) * 0.006;
  gEnergy = 0.78 + 0.22 * r.x;
  gTone = clamp(b.x * 0.45 + 0.5 + (r.y - 0.5) * 0.1, 0.0, 1.0);
  return p;
}
`};var it={sphere:Ht,galaxy:jt,ring:Kt,wave:Zt,torusKnot:$t,aurora:Jt,vortex:Qt,terrain:te,supershape:oe,smoke:se,text:re,morph:ie,logo:ce};q(it);var ve={float:`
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
}`};function x(o){return {name:o.name,extent:o.extent??1.1,defaults:o.defaults??{},geometryKeys:o.geometryKeys??[],generate:o.generate,uniforms:o.uniforms??(()=>[1,0,0,0]),glsl:o.glsl??ve[o.motion??"float"]}}function k(o,t,e,n,i,r,s,a){let[c,l,f]=t;for(let h=0;h<250;h++){let[p,u,d]=r(c,l,f);c+=p*e,l+=u*e,f+=d*e,(!Number.isFinite(c)||!Number.isFinite(l)||!Number.isFinite(f))&&([c,l,f]=t);}for(let h=0;h<o;h++){let[p,u,d]=r(c,l,f);c+=p*e,l+=u*e,f+=d*e,(!Number.isFinite(c)||!Number.isFinite(l)||!Number.isFinite(f)||Math.abs(c)+Math.abs(l)+Math.abs(f)>200)&&([c,l,f]=t);let b=.012;a(c*n+(s()-.5)*b,(l-i)*n+(s()-.5)*b,f*n+(s()-.5)*b,h/o);}}var nt=x({name:"lorenz",extent:1.15,defaults:{count:32e3,size:1.35,palette:"ember",rotationSpeed:.08,tilt:.25},motion:"float",generate(o,t,e,n){k(o,[.1,0,0],.0045,.036,0,(i,r,s)=>[10*(r-i),i*(28-s)-r,i*r-8/3*s],e,n);}}),at=x({name:"aizawa",extent:1.1,defaults:{count:32e3,size:1.35,palette:"aurora",rotationSpeed:.1,tilt:.35},motion:"swirl",generate(o,t,e,n){k(o,[.1,0,0],.008,.55,0,(f,h,p)=>[(p-.7)*f-3.5*h,3.5*f+(p-.7)*h,.6+.95*p-p*p*p/3-(f*f+h*h)*(1+.25*p)+.1*p*f*f*f],e,n);}}),ct=x({name:"halvorsen",extent:1.2,defaults:{count:32e3,size:1.35,palette:"sunset",rotationSpeed:.09,tilt:.3},motion:"float",generate(o,t,e,n){k(o,[-1.48,-1.51,2.04],.004,.09,0,(r,s,a)=>[-1.89*r-4*s-4*a-s*s,-1.89*s-4*a-4*r-a*a,-1.89*a-4*r-4*s-r*r],e,n);}}),ft=x({name:"thomas",extent:1.15,defaults:{count:3e4,size:1.4,palette:"ocean",rotationSpeed:.1,tilt:.3},motion:"float",generate(o,t,e,n){k(o,[.1,.2,.3],.03,.24,0,(r,s,a)=>[Math.sin(s)-.19*r,Math.sin(a)-.19*s,Math.sin(r)-.19*a],e,n);}}),lt=x({name:"rossler",extent:1.2,defaults:{count:3e4,size:1.35,palette:"neon",rotationSpeed:.08,tilt:.55},motion:"swirl",generate(o,t,e,n){k(o,[.1,0,0],.015,.065,0,(a,c,l)=>[-c-l,a+.2*c,.2+l*(a-5.7)],e,n);}}),ht=x({name:"dadras",extent:1.2,defaults:{count:32e3,size:1.35,palette:"aurora",rotationSpeed:.09,tilt:.25},motion:"float",generate(o,t,e,n){k(o,[1.1,2.1,-2],.004,.085,0,(l,f,h)=>[f-3*l+2.7*f*h,1.7*f-l*h+h,2*l*f-9*h],e,n);}});var B=Math.PI*2,pt=x({name:"nebula",extent:1.3,defaults:{count:36e3,size:1.8,intensity:1.15,softness:.65,palette:"sunset",rotationSpeed:.04},motion:"float",generate(o,t,e,n){let i=[[0,0,0],[.45,.2,-0.2],[-0.45,-0.15,.25],[.15,-0.4,-0.15]];for(let r=0;r<o;r++){let s=i[Math.floor(e()*i.length)],a=e()*B,c=Math.pow(e(),.7)*.55,l=s[0]+Math.cos(a)*c+v(e)*.14,f=s[1]+Math.sin(a*2)*c*.45+v(e)*.14,h=s[2]+Math.sin(a)*c+v(e)*.14;n(l,f,h,Math.min(1,Math.hypot(l,f,h)*.8));}}}),ut=x({name:"blackHole",extent:1.25,defaults:{count:34e3,size:1.35,intensity:1.35,palette:"ember",tilt:.35,rotationSpeed:.05},motion:"swirl",generate(o,t,e,n){let i=Math.floor(o*.28);for(let r=0;r<o-i;r++){let s=.28+Math.pow(e(),1.6)*.85,a=e()*B,c=(.015+(s-.28)*.03)*v(e);n(Math.cos(a)*s,c,Math.sin(a)*s,1-Math.min(1,(s-.28)/.85));}for(let r=0;r<i;r++){let s=e()*B,a=.3+Math.abs(v(e))*.06;n(Math.cos(s)*a,Math.sin(s)*a*.95,v(e)*.03,.9);}}}),mt=x({name:"quasar",extent:1.3,defaults:{count:32e3,size:1.35,intensity:1.3,palette:"ocean",tilt:.45,rotationSpeed:.1},motion:"swirl",generate(o,t,e,n){let i=Math.floor(o*.35);for(let r=0;r<o-i;r++){let s=.18+Math.pow(e(),1.3)*.72,a=e()*B;n(Math.cos(a)*s,v(e)*.035,Math.sin(a)*s,.3+s*.5);}for(let r=0;r<i;r++){let s=r%2===0?1:-1,a=Math.pow(e(),.8)*1.15*s,c=.02+Math.abs(a)*.12,l=e()*B,f=e()*c;n(Math.cos(l)*f,a,Math.sin(l)*f,.95-Math.abs(a)*.4);}}}),dt=x({name:"saturn",extent:1.25,defaults:{count:32e3,size:1.35,intensity:1.25,palette:"ember",tilt:.42,rotationSpeed:.08},motion:"swirl",generate(o,t,e,n){let i=Math.floor(o*.42),r=Math.PI*(3-Math.sqrt(5));for(let s=0;s<i;s++){let a=1-2*(s+.5)/i,c=Math.sqrt(Math.max(0,1-a*a)),l=s*r;n(Math.cos(l)*c*.38,a*.35,Math.sin(l)*c*.38,.25);}for(let s=0;s<o-i;s++){let a=e()<.55?.52+e()*.2:.78+e()*.28,c=e()*B;n(Math.cos(c)*a,v(e)*.008,Math.sin(c)*a,(a-.5)*1.6);}}}),bt=x({name:"pulsar",extent:1.2,defaults:{count:3e4,size:1.3,intensity:1.35,palette:"neon",tilt:.35,rotationSpeed:.2},motion:"pulse",generate(o,t,e,n){let r=Math.floor(o*.2);for(let s=0;s<o-r;s++){let c=s%12/12*B,l=e()*Math.PI,f=Math.sin(l)*Math.sin(l)*.9,h=f*Math.sin(l)*Math.cos(c)+v(e)*.012,p=f*Math.cos(l)+v(e)*.012,u=f*Math.sin(l)*Math.sin(c)+v(e)*.012;n(h,p,u,1-f);}for(let s=0;s<r;s++){let a=s%2===0?1:-1,c=e()*1.05*a,l=e()*B,f=e()*(.02+Math.abs(c)*.08);n(Math.cos(l)*f,c,Math.sin(l)*f,.95);}}}),gt=x({name:"constellation",extent:1.3,defaults:{count:24e3,size:1.5,intensity:1.2,palette:"mono",rotationSpeed:.04},motion:"float",generate(o,t,e,n){let i=[];for(let s=0;s<18;s++)i.push([(e()-.5)*1.7,(e()-.5)*1.4,(e()-.5)*1.2]);let r=Math.floor(o*.35);for(let s=0;s<r;s++){let a=i[s%i.length];n(a[0]+v(e)*.04,a[1]+v(e)*.04,a[2]+v(e)*.04,.95);}for(let s=0;s<o-r;s++){let a=i[s%i.length],c=i[(s+1+s%3)%i.length],l=e();n(a[0]+(c[0]-a[0])*l+v(e)*.008,a[1]+(c[1]-a[1])*l+v(e)*.008,a[2]+(c[2]-a[2])*l+v(e)*.008,.3);}}});var F=Math.PI*2,vt=x({name:"mobius",extent:1.1,defaults:{count:28e3,size:1.35,palette:"aurora",rotationSpeed:.12,tilt:.35},motion:"float",generate(o,t,e,n){for(let i=0;i<o;i++){let r=e()*F,s=(e()*2-1)*.32,a=.68+s*Math.cos(r*.5);n(a*Math.cos(r),s*Math.sin(r*.5),a*Math.sin(r),r/F);}}}),xt=x({name:"klein",extent:1.15,defaults:{count:3e4,size:1.35,palette:"ocean",rotationSpeed:.1,tilt:.3},motion:"float",generate(o,t,e,n){for(let i=0;i<o;i++){let r=e()*F,s=e()*F,a=2.2,c=Math.cos(r),l=Math.sin(r),f=Math.cos(r*.5),h=Math.sin(r*.5),p=Math.sin(s),u=Math.sin(2*s),d=a+f*p-h*u,b=d*c*.28,m=(h*p+f*u)*.28,g=d*l*.28;n(b,m,g,r/F);}}}),yt=x({name:"lissajous",extent:1.1,defaults:{count:28e3,size:1.4,palette:"neon",rotationSpeed:.14,tilt:.2},motion:"float",generate(o,t,e,n){for(let i=0;i<o;i++){let r=i/o*F*2+e()*.02,s=.025;n(Math.sin(3*r+.5)*.78+(e()-.5)*s,Math.sin(4*r)*.78+(e()-.5)*s,Math.sin(5*r+1.1)*.78+(e()-.5)*s,i/o);}}}),_t=x({name:"hyperboloid",extent:1.15,defaults:{count:28e3,size:1.35,palette:"mono",rotationSpeed:.12,tilt:.25},motion:"swirl",generate(o,t,e,n){for(let r=0;r<o;r++){let s=r%36,a=s/36*F,c=s%2===0?1:-1,l=e()*2-1,f=1.15*c,h=.32*Math.sqrt(1+l*l*3.2),p=a+l*f;n(Math.cos(p)*h+(e()-.5)*.01,l*.85,Math.sin(p)*h+(e()-.5)*.01,l*.5+.5);}}}),Mt=x({name:"fibonacciTorus",extent:1.1,defaults:{count:3e4,size:1.35,palette:"sunset",rotationSpeed:.1,tilt:.45},motion:"swirl",generate(o,t,e,n){let i=Math.PI*(3-Math.sqrt(5)),r=.62,s=.26;for(let a=0;a<o;a++){let c=a*i%F,l=a/o*F*31,f=r+s*Math.cos(l);n(f*Math.cos(c)+(e()-.5)*.008,s*Math.sin(l)+(e()-.5)*.008,f*Math.sin(c)+(e()-.5)*.008,Math.cos(l)*.5+.5);}}}),wt=x({name:"icosahedron",extent:1.1,defaults:{count:26e3,size:1.4,palette:"ocean",rotationSpeed:.14,tilt:.25},motion:"pulse",generate(o,t,e,n){let i=(1+Math.sqrt(5))/2,r=[[-1,i,0],[1,i,0],[-1,-i,0],[1,-i,0],[0,-1,i],[0,1,i],[0,-1,-i],[0,1,-i],[i,0,-1],[i,0,1],[-i,0,-1],[-i,0,1]].map(([a,c,l])=>{let f=Math.hypot(a,c,l)/.9;return [a/f,c/f,l/f]}),s=[];for(let a=0;a<r.length;a++)for(let c=a+1;c<r.length;c++)Math.hypot(r[a][0]-r[c][0],r[a][1]-r[c][1],r[a][2]-r[c][2])<1.05&&s.push([a,c]);for(let a=0;a<o;a++){let[c,l]=s[a%s.length],f=e(),h=r[c],p=r[l];n(h[0]+(p[0]-h[0])*f+(e()-.5)*.014,h[1]+(p[1]-h[1])*f+(e()-.5)*.014,h[2]+(p[2]-h[2])*f+(e()-.5)*.014,Math.abs(f-.5)*2);}}});var G=Math.PI*2,St=x({name:"dna",extent:1.15,defaults:{count:28e3,size:1.4,palette:"aurora",rotationSpeed:.16,tilt:.2},motion:"swirl",generate(o,t,e,n){let i=Math.floor(o*.65),r=20;for(let s=0;s<i;s++){let a=s%2===0?0:Math.PI,c=(e()*2-1)*.92,l=c*4.5+a,f=.38+v(e)*.018;n(Math.cos(l)*f,c+v(e)*.01,Math.sin(l)*f,a===0?.2:.85);}for(let s=0;s<o-i;s++){let c=-0.82+s%r/(r-1)*1.64,l=c*4.5,f=e()*2-1;n(Math.cos(l)*.38*f,c+v(e)*.008,Math.sin(l)*.38*f,.5+f*.25);}}}),Et=x({name:"neuron",extent:1.25,defaults:{count:3e4,size:1.4,palette:"neon",rotationSpeed:.06,tilt:.2},motion:"pulse",generate(o,t,e,n){let r=Math.floor(o*.25);for(let s=0;s<r;s++){let a=Math.pow(e(),.5)*.22,c=e()*2-1,l=e()*G,f=Math.sqrt(1-c*c);n(Math.cos(l)*f*a,c*a,Math.sin(l)*f*a,.95);}for(let s=0;s<o-r;s++){let a=s%14,c=a/14*G+a%3*.4,l=a*1.37%Math.PI,f=Math.sin(l)*Math.cos(c),h=Math.cos(l),p=Math.sin(l)*Math.sin(c),u=e(),d=Math.sin(u*7+a)*.14*u,b=.18+u*.85;n(f*b+d+v(e)*.015,h*b+Math.cos(u*6+a)*.1*u+v(e)*.015,p*b+v(e)*.015,1-u*.85);}}}),Ot=x({name:"quantumOrbital",extent:1.15,defaults:{count:32e3,size:1.35,palette:"ocean",rotationSpeed:.12,tilt:.25},motion:"pulse",generate(o,t,e,n){for(let i=0;i<o;i++){let r=Math.acos(e()*2-1),s=e()*G,a=Math.abs(3*Math.cos(r)**2-1),c=(.25+.65*a)*(.65+.35*e());n(c*Math.sin(r)*Math.cos(s),c*Math.cos(r),c*Math.sin(r)*Math.sin(s),a*.5);}}}),Tt=x({name:"jellyfish",extent:1.2,defaults:{count:3e4,size:1.4,palette:"aurora",rotationSpeed:.08,tilt:.15},motion:"wave",generate(o,t,e,n){let i=Math.floor(o*.55);for(let s=0;s<i;s++){let a=e()*Math.PI*.55,c=e()*G,l=Math.sin(a)*.58,f=Math.cos(a)*.45+.15;n(Math.cos(c)*l,f,Math.sin(c)*l,.2+a/Math.PI*.5);}let r=16;for(let s=0;s<o-i;s++){let a=s%r,c=a/r*G,l=e(),f=.45*(1-l*.4)+Math.sin(l*9+a)*.06,h=.2-l*1.05;n(Math.cos(c)*f+v(e)*.012,h,Math.sin(c)*f+v(e)*.012,.5+l*.5);}}}),Dt=x({name:"coral",extent:1.1,defaults:{count:32e3,size:1.4,palette:"sunset",rotationSpeed:.08,tilt:.25},motion:"pulse",generate(o,t,e,n){let i=Math.PI*(3-Math.sqrt(5));for(let r=0;r<o;r++){let s=1-2*(r+.5)/o,a=Math.sqrt(Math.max(0,1-s*s)),c=r*i,l=Math.cos(c)*a,f=Math.sin(c)*a,h=Math.abs(Math.sin(l*9+Math.cos(s*8))+Math.cos(f*9-Math.sin(l*6))),p=.62+h*.18+(e()-.5)*.02;n(l*p,s*p,f*p,Math.min(1,h*.55));}}}),Pt=x({name:"wing",extent:1.3,defaults:{count:3e4,size:1.35,palette:"ember",rotationSpeed:.05,tilt:.1},motion:"wave",generate(o,t,e,n){for(let i=0;i<o;i++){let r=i%2===0?1:-1,s=e()*Math.PI,a=.15+Math.sin(s)*.95,c=e(),l=r*(.1+c*a),f=Math.cos(s)*.55+Math.sin(c*3.14)*.25-.1,h=-c*.22+Math.sin(s*2)*.08+v(e)*.015;n(l,f,h,c);}}});var At=Math.PI*2,zt=x({name:"prism",extent:1.2,defaults:{count:28e3,size:1.4,palette:"neon",rotationSpeed:.1,tilt:.2},motion:"float",generate(o,t,e,n){let i=Math.floor(o*.65),r=[[0,.55],[-0.52,-0.35],[.52,-0.35]];for(let s=0;s<i;s++){let a=s%3,c=r[a],l=r[(a+1)%3],f=e(),h=(e()*2-1)*.55;n(c[0]+(l[0]-c[0])*f+v(e)*.01,c[1]+(l[1]-c[1])*f+v(e)*.01,h,.2);}for(let s=0;s<o-i;s++){let a=e(),c=s%7/6,l=.2+a*.95,f=.05+(c-.5)*a*.55;n(l,f,v(e)*.02,c);}}}),Ft=x({name:"hourglass",extent:1.15,defaults:{count:28e3,size:1.35,palette:"ember",rotationSpeed:.1,tilt:.15},motion:"swirl",generate(o,t,e,n){for(let i=0;i<o;i++){let r=e()*2-1,s=.04+Math.abs(r)*.58,a=e()*At,c=e()<.8?1:e();n(Math.cos(a)*s*c,r*.88,Math.sin(a)*s*c,r*.5+.5);}}}),Bt=x({name:"fountain",extent:1.25,defaults:{count:3e4,size:1.4,palette:"ocean",rotationSpeed:.08,tilt:.2},motion:"pulse",generate(o,t,e,n){for(let i=0;i<o;i++){let r=e()*At,s=e(),a=.25+e()*.45,c=s*a,l=-0.75+2.4*s-1.65*s*s;n(Math.cos(r)*c,l,Math.sin(r)*c,1-s);}}}),Rt=x({name:"fireflies",extent:1.4,defaults:{count:12e3,size:2.6,softness:.75,intensity:1.4,palette:"ember",rotationSpeed:.03},motion:"float",generate(o,t,e,n){for(let i=0;i<o;i++)n((e()*2-1)*1.15,(e()*2-1)*.85,(e()*2-1)*.9,e());}}),Lt=x({name:"crown",extent:1.15,defaults:{count:28e3,size:1.35,palette:"ember",rotationSpeed:.14,tilt:.3},motion:"swirl",generate(o,t,e,n){for(let r=0;r<o;r++){let s=e()*At,a=Math.pow(Math.abs(Math.sin(s*9*.5)),1.5),c=e(),l=.52+c*.16,f=-0.25+c*(.3+a*.55);n(Math.cos(s)*l+v(e)*.01,f,Math.sin(s)*l+v(e)*.01,c);}}}),It=x({name:"rose",extent:1.15,defaults:{count:32e3,size:1.35,palette:"sunset",rotationSpeed:.08,tilt:.55},motion:"float",generate(o,t,e,n){let i=Math.PI*(3-Math.sqrt(5));for(let r=0;r<o;r++){let s=r/o,a=r*i,c=Math.sqrt(s)*.85,l=Math.abs(Math.sin(a*3.5)),f=(s-.5)*.55+l*.18*c;n(Math.cos(a)*c,f,Math.sin(a)*c,s);}}});var Po=(o,t={})=>y(nt,o,t),Ao=(o,t={})=>y(at,o,t),zo=(o,t={})=>y(ct,o,t),Fo=(o,t={})=>y(ft,o,t),Bo=(o,t={})=>y(lt,o,t),Ro=(o,t={})=>y(ht,o,t),Lo=(o,t={})=>y(pt,o,t),Io=(o,t={})=>y(ut,o,t),Co=(o,t={})=>y(mt,o,t),ko=(o,t={})=>y(dt,o,t),Uo=(o,t={})=>y(bt,o,t),Go=(o,t={})=>y(gt,o,t),No=(o,t={})=>y(vt,o,t),Vo=(o,t={})=>y(xt,o,t),Xo=(o,t={})=>y(yt,o,t),Yo=(o,t={})=>y(_t,o,t),qo=(o,t={})=>y(Mt,o,t),Wo=(o,t={})=>y(wt,o,t),Ho=(o,t={})=>y(St,o,t),jo=(o,t={})=>y(Et,o,t),Ko=(o,t={})=>y(Ot,o,t),Zo=(o,t={})=>y(Tt,o,t),$o=(o,t={})=>y(Dt,o,t),Jo=(o,t={})=>y(Pt,o,t),Qo=(o,t={})=>y(zt,o,t),ts=(o,t={})=>y(Ft,o,t),es=(o,t={})=>y(Bt,o,t),os=(o,t={})=>y(Rt,o,t),ss=(o,t={})=>y(Lt,o,t),rs=(o,t={})=>y(It,o,t),Ct={lorenz:nt,aizawa:at,halvorsen:ct,thomas:ft,rossler:lt,dadras:ht,nebula:pt,blackHole:ut,quasar:mt,saturn:dt,pulsar:bt,constellation:gt,mobius:vt,klein:xt,lissajous:yt,hyperboloid:_t,fibonacciTorus:Mt,icosahedron:wt,dna:St,neuron:Et,quantumOrbital:Ot,jellyfish:Tt,coral:Dt,wing:Pt,prism:zt,hourglass:Ft,fountain:Bt,fireflies:Rt,crown:Lt,rose:It};q({...it,...Ct});function is(o,t,e={}){let n=Ct[o];if(!n)throw new Error(`[glowdots] Unknown shape "${String(o)}".`);return y(n,t,e)}function ns(o){return {...j,...Ct[o].defaults}}exports.aizawa=Ao;exports.aizawaDef=at;exports.blackHole=Io;exports.blackHoleDef=ut;exports.constellation=Go;exports.constellationDef=gt;exports.coral=$o;exports.coralDef=Dt;exports.createShape=is;exports.crown=ss;exports.crownDef=Lt;exports.dadras=Ro;exports.dadrasDef=ht;exports.defaultsForShape=ns;exports.dna=Ho;exports.dnaDef=St;exports.fibonacciTorus=qo;exports.fibonacciTorusDef=Mt;exports.fireflies=os;exports.firefliesDef=Rt;exports.fountain=es;exports.fountainDef=Bt;exports.halvorsen=zo;exports.halvorsenDef=ct;exports.hourglass=ts;exports.hourglassDef=Ft;exports.hyperboloid=Yo;exports.hyperboloidDef=_t;exports.icosahedron=Wo;exports.icosahedronDef=wt;exports.jellyfish=Zo;exports.jellyfishDef=Tt;exports.klein=Vo;exports.kleinDef=xt;exports.lissajous=Xo;exports.lissajousDef=yt;exports.lorenz=Po;exports.lorenzDef=nt;exports.mobius=No;exports.mobiusDef=vt;exports.nebula=Lo;exports.nebulaDef=pt;exports.neuron=jo;exports.neuronDef=Et;exports.prism=Qo;exports.prismDef=zt;exports.pulsar=Uo;exports.pulsarDef=bt;exports.quantumOrbital=Ko;exports.quantumOrbitalDef=Ot;exports.quasar=Co;exports.quasarDef=mt;exports.rose=rs;exports.roseDef=It;exports.rossler=Bo;exports.rosslerDef=lt;exports.saturn=ko;exports.saturnDef=dt;exports.shapeDefs=Ct;exports.thomas=Fo;exports.thomasDef=ft;exports.wing=Jo;exports.wingDef=Pt;
})(window.GLOWDOTS = window.GLOWDOTS || {});
