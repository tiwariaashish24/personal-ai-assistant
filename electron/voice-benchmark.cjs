#!/usr/bin/env node
"use strict";

const fs = require("node:fs/promises");
const path = require("node:path");
const { VoiceRuntime } = require("./voice-runtime.cjs");

function tokenize(value) {
  return String(value || "")
    .normalize("NFKC")
    .toLocaleLowerCase()
    .match(/[\p{L}\p{M}\p{N}]+/gu) || [];
}

function alignErrors(reference, hypothesis) {
  const rows = reference.length + 1;
  const columns = hypothesis.length + 1;
  if (rows * columns > 20_000_000) {
    throw new Error("Benchmark transcript is too large to align safely.");
  }
  const costs = Array.from({ length: rows }, () => new Uint32Array(columns));
  const operations = Array.from({ length: rows }, () => new Uint8Array(columns));
  for (let row = 1; row < rows; row += 1) {
    costs[row][0] = row;
    operations[row][0] = 3;
  }
  for (let column = 1; column < columns; column += 1) {
    costs[0][column] = column;
    operations[0][column] = 4;
  }
  for (let row = 1; row < rows; row += 1) {
    for (let column = 1; column < columns; column += 1) {
      if (reference[row - 1] === hypothesis[column - 1]) {
        costs[row][column] = costs[row - 1][column - 1];
        operations[row][column] = 1;
        continue;
      }
      const substitution = costs[row - 1][column - 1] + 1;
      const deletion = costs[row - 1][column] + 1;
      const insertion = costs[row][column - 1] + 1;
      if (substitution <= deletion && substitution <= insertion) {
        costs[row][column] = substitution;
        operations[row][column] = 2;
      } else if (deletion <= insertion) {
        costs[row][column] = deletion;
        operations[row][column] = 3;
      } else {
        costs[row][column] = insertion;
        operations[row][column] = 4;
      }
    }
  }
  let row = rows - 1;
  let column = columns - 1;
  const errors = { substitutions: 0, deletions: 0, insertions: 0 };
  while (row > 0 || column > 0) {
    switch (operations[row][column]) {
      case 1:
        row -= 1;
        column -= 1;
        break;
      case 2:
        errors.substitutions += 1;
        row -= 1;
        column -= 1;
        break;
      case 3:
        errors.deletions += 1;
        row -= 1;
        break;
      case 4:
        errors.insertions += 1;
        column -= 1;
        break;
      default:
        throw new Error("Could not align benchmark transcripts.");
    }
  }
  return errors;
}

function scoreTranscript(referenceText, hypothesisText) {
  const referenceWords = tokenize(referenceText);
  const hypothesisWords = tokenize(hypothesisText);
  const normalizeCharacters = (value) => String(value || "")
    .normalize("NFKC")
    .toLocaleLowerCase()
    .replace(/\s+/gu, " ")
    .trim();
  const referenceCharacters = Array.from(normalizeCharacters(referenceText));
  const hypothesisCharacters = Array.from(normalizeCharacters(hypothesisText));
  const wordErrors = alignErrors(referenceWords, hypothesisWords);
  const characterErrors = alignErrors(referenceCharacters, hypothesisCharacters);
  const repeatedCount = (words) => words.reduce(
    (count, word, index) => count + (index > 0 && words[index - 1] === word ? 1 : 0),
    0,
  );
  const duplicateWords = Math.max(
    0,
    repeatedCount(hypothesisWords) - repeatedCount(referenceWords),
  );
  const totalWordErrors = wordErrors.substitutions + wordErrors.deletions + wordErrors.insertions;
  const totalCharacterErrors = characterErrors.substitutions +
    characterErrors.deletions + characterErrors.insertions;
  return {
    referenceWords: referenceWords.length,
    hypothesisWords: hypothesisWords.length,
    ...wordErrors,
    duplicateWords,
    wer: referenceWords.length ? totalWordErrors / referenceWords.length : (hypothesisWords.length ? 1 : 0),
    referenceCharacters: referenceCharacters.length,
    characterErrors: totalCharacterErrors,
    cer: referenceCharacters.length
      ? totalCharacterErrors / referenceCharacters.length
      : (hypothesisCharacters.length ? 1 : 0),
  };
}

function validateManifest(value) {
  const samples = Array.isArray(value) ? value : value?.samples;
  if (!Array.isArray(samples) || samples.length === 0) {
    throw new Error("Benchmark manifest must be a non-empty array or contain a non-empty samples array.");
  }
  return samples.map((sample, index) => {
    if (!sample || typeof sample.audio !== "string" || !sample.audio.trim() ||
      typeof sample.reference !== "string" || !sample.reference.trim() ||
      !["auto", "en", "hi"].includes(sample.language)) {
      throw new Error(`Benchmark sample ${index + 1} needs audio, reference, and language (auto, en, or hi).`);
    }
    return {
      id: typeof sample.id === "string" && sample.id.trim() ? sample.id.trim() : `sample-${index + 1}`,
      audio: sample.audio,
      reference: sample.reference,
      language: sample.language,
    };
  });
}

function aggregateScores(samples) {
  const totals = samples.reduce((sum, sample) => {
    for (const key of ["referenceWords", "referenceCharacters", "characterErrors", "substitutions", "deletions", "insertions", "duplicateWords"]) {
      sum[key] += sample.metrics[key];
    }
    return sum;
  }, {
    referenceWords: 0,
    referenceCharacters: 0,
    characterErrors: 0,
    substitutions: 0,
    deletions: 0,
    insertions: 0,
    duplicateWords: 0,
  });
  const wordErrors = totals.substitutions + totals.deletions + totals.insertions;
  return {
    ...totals,
    wer: totals.referenceWords ? wordErrors / totals.referenceWords : null,
    cer: totals.referenceCharacters ? totals.characterErrors / totals.referenceCharacters : null,
    averageLatencyMs: samples.length
      ? samples.reduce((sum, sample) => sum + sample.latencyMs, 0) / samples.length
      : null,
    averageDecoderMs: samples.length
      ? samples.reduce((sum, sample) => sum + (sample.decoderMs || 0), 0) / samples.length
      : null,
  };
}

async function runBenchmark({ manifestPath, models = ["base", "small"], voiceDirectory }) {
  const absoluteManifestPath = path.resolve(manifestPath);
  const manifest = validateManifest(JSON.parse(await fs.readFile(absoluteManifestPath, "utf8")));
  const resolvedVoiceDirectory = voiceDirectory
    ? path.resolve(voiceDirectory)
    : await findVoiceDirectory();
  const runtime = new VoiceRuntime({
    voiceDirectory: resolvedVoiceDirectory,
    keepModelLoaded: true,
    ttsEnabled: false,
  });
  const repositoryRoot = path.resolve(__dirname, "..");
  await runtime.initialize([
    path.join(repositoryRoot, ".env"),
    path.join(__dirname, ".env"),
  ]);
  const report = {
    generatedAt: new Date().toISOString(),
    manifestPath: absoluteManifestPath,
    models: {},
  };
  try {
    for (const model of models) {
      await runtime.selectModel(model);
      const samples = [];
      for (const item of manifest) {
        const audioPath = path.resolve(path.dirname(absoluteManifestPath), item.audio);
        const audio = await fs.readFile(audioPath);
        const startedAt = Date.now();
        const transcript = await runtime.transcribe(audio, item.language);
        const latencyMs = Date.now() - startedAt;
        samples.push({
          id: item.id,
          language: item.language,
          transcript,
          engine: runtime.whisperLast.engine || "unknown",
          fallbackReason: runtime.whisperLast.fallbackReason || "",
          latencyMs,
          decoderMs: Number.isFinite(runtime.whisperLast.durationMs) ? runtime.whisperLast.durationMs : null,
          metrics: scoreTranscript(item.reference, transcript),
        });
      }
      report.models[model] = { samples, aggregate: aggregateScores(samples) };
    }
  } finally {
    await runtime.stopWhisperServer();
  }
  return report;
}

async function findVoiceDirectory() {
  const candidates = [
    path.resolve(__dirname, "..", "whisper", "Release"),
    process.env.APPDATA ? path.join(process.env.APPDATA, "JARVIS", "voice") : "",
    process.env.APPDATA ? path.join(process.env.APPDATA, "jarvis-desktop", "voice") : "",
  ].filter(Boolean);
  for (const candidate of candidates) {
    for (const model of ["ggml-base.bin", "ggml-small.bin"]) {
      try {
        await fs.access(path.join(candidate, model));
        return candidate;
      } catch (error) {
        if (error.code !== "ENOENT") {
          throw error;
        }
      }
    }
  }
  return candidates[0];
}

function parseArguments(args) {
  const options = {};
  const positional = [];
  for (const arg of args) {
    if (arg.startsWith("--models=")) {
      options.models = arg.slice("--models=".length).split(",").filter(Boolean);
    } else if (arg.startsWith("--voice-dir=")) {
      options.voiceDirectory = arg.slice("--voice-dir=".length);
    } else {
      positional.push(arg);
    }
  }
  if (!positional[0]) {
    throw new Error("Usage: node voice-benchmark.cjs <manifest.json> [--models=base,small] [--voice-dir=<path>]");
  }
  const models = options.models || ["base", "small"];
  if (models.length === 0 || models.some((model) => !["base", "small"].includes(model))) {
    throw new Error("Benchmark models must be base and/or small.");
  }
  return {
    manifestPath: positional[0],
    models: [...new Set(models)],
    voiceDirectory: options.voiceDirectory,
  };
}

if (require.main === module) {
  runBenchmark(parseArguments(process.argv.slice(2)))
    .then((report) => process.stdout.write(`${JSON.stringify(report, null, 2)}\n`))
    .catch((error) => {
      console.error(`Voice benchmark failed: ${error.message}`);
      process.exitCode = 1;
    });
}

module.exports = { aggregateScores, runBenchmark, scoreTranscript, validateManifest };
