const fs = require("node:fs/promises");
const path = require("node:path");
const { performance } = require("node:perf_hooks");
const { ShrutiProvider } = require("./shruti-provider.cjs");

function distance(left, right) {
  const previous = Array.from({ length: right.length + 1 }, (_, i) => i);
  for (let i = 1; i <= left.length; i += 1) {
    let diagonal = previous[0];
    previous[0] = i;
    for (let j = 1; j <= right.length; j += 1) {
      const above = previous[j];
      previous[j] = Math.min(previous[j] + 1, previous[j - 1] + 1, diagonal + (left[i - 1] === right[j - 1] ? 0 : 1));
      diagonal = above;
    }
  }
  return previous[right.length];
}

function normalize(value) {
  return String(value).normalize("NFC").toLocaleLowerCase("und").replace(/[\p{P}\p{S}]+/gu, " ").trim().split(/\s+/u).filter(Boolean);
}

function score(reference, hypothesis) {
  const refWords = normalize(reference);
  const hypWords = normalize(hypothesis);
  const refChars = [...String(reference).normalize("NFC").toLocaleLowerCase("und").replace(/[\s\p{P}\p{S}]/gu, "")];
  const hypChars = [...String(hypothesis).normalize("NFC").toLocaleLowerCase("und").replace(/[\s\p{P}\p{S}]/gu, "")];
  return {
    wer: refWords.length ? distance(refWords, hypWords) / refWords.length : (hypWords.length ? 1 : 0),
    cer: refChars.length ? distance(refChars, hypChars) / refChars.length : (hypChars.length ? 1 : 0),
    referenceWords: refWords.length,
  };
}

async function run(manifestPath) {
  const manifest = JSON.parse(await fs.readFile(manifestPath, "utf8"));
  if (!Array.isArray(manifest.samples) || manifest.samples.length === 0) throw new Error("Manifest must contain a non-empty samples array.");
  const provider = new ShrutiProvider();
  await provider.initialize();
  const rows = [];
  for (const sample of manifest.samples) {
    if (!sample.wav || typeof sample.reference !== "string") throw new Error("Each sample requires wav and reference fields.");
    const wavPath = path.resolve(path.dirname(manifestPath), sample.wav);
    const wav = await fs.readFile(wavPath);
    const start = performance.now();
    const hypothesis = await provider.transcribe(wav, sample.language || "auto", sample.vocabulary || "");
    const latencyMs = performance.now() - start;
    rows.push({ id: sample.id || path.basename(wavPath), language: sample.language || "auto", reference: sample.reference, hypothesis, latencyMs: Math.round(latencyMs), ...score(sample.reference, hypothesis) });
  }
  const totalWords = rows.reduce((sum, row) => sum + row.referenceWords, 0);
  const result = {
    provider: "Shruti via Cactus Windows CLI",
    sampleCount: rows.length,
    meanLatencyMs: Math.round(rows.reduce((sum, row) => sum + row.latencyMs, 0) / rows.length),
    meanWer: rows.reduce((sum, row) => sum + row.wer, 0) / rows.length,
    weightedWer: totalWords ? rows.reduce((sum, row) => sum + row.wer * row.referenceWords, 0) / totalWords : null,
    meanCer: rows.reduce((sum, row) => sum + row.cer, 0) / rows.length,
    rows,
  };
  process.stdout.write(`${JSON.stringify(result, null, 2)}\n`);
}

if (require.main === module) {
  const manifestPath = process.argv[2];
  if (!manifestPath) {
    process.stderr.write("Usage: node voice-benchmark.cjs <manifest.json>\n");
    process.exitCode = 2;
  } else {
    run(path.resolve(manifestPath)).catch((error) => { process.stderr.write(`${error.message}\n`); process.exitCode = 1; });
  }
}

module.exports = { score };
