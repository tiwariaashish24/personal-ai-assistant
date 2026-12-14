const DEFAULT_MAX_CHARS = 48_000;
const DEFAULT_MAX_EVIDENCE = 12;
const CHUNK_CHARS = 2400;
const STOP_WORDS = new Set([
  "the", "a", "an", "is", "are", "was", "were", "what", "which", "this", "that", "it", "me", "my", "in", "on", "of", "to", "for", "and", "or", "explain", "summarize", "summary", "please",
  "hai", "hain", "kya", "ye", "yah", "isey", "isko", "ka", "ki", "ke", "mein", "par", "aur", "mujhe", "iska", "iske", "ko", "se",
]);

function words(value) {
  return String(value || "").toLocaleLowerCase().match(/[\p{L}\p{N}]{2,}/gu) || [];
}

function splitEvidence(name, location, text) {
  const content = String(text || "").trim();
  if (!content) return [];
  if (content.length <= CHUNK_CHARS) return [{ name, location, text: content }];
  const chunks = [];
  for (let offset = 0; offset < content.length; offset += CHUNK_CHARS) {
    const end = Math.min(content.length, offset + CHUNK_CHARS);
    chunks.push({ name, location: `${location}; excerpt ${offset + 1}-${end}`, text: content.slice(offset, end) });
  }
  return chunks;
}

function documentCandidates(document) {
  const candidates = [];
  for (const section of document?.sections || []) {
    const heading = String(section.heading || section.kind || `section ${section.index || ""}`).trim();
    const location = [section.page ? `page ${section.page}` : "", heading].filter(Boolean).join("; ");
    candidates.push(...splitEvidence(document.name, location || `section ${section.index || candidates.length + 1}`, `${section.heading ? `${section.heading}\n` : ""}${section.text || ""}`));
  }
  if (!candidates.length) {
    for (const page of document?.pages || []) {
      candidates.push(...splitEvidence(document.name, page.label || `page ${page.number || candidates.length + 1}`, page.text));
    }
  }
  for (const table of document?.tables || []) {
    const rows = (table.rows || []).map((row) => row.map((cell) => {
      const value = typeof cell === "string" ? cell : `${cell.reference ? `${cell.reference}: ` : ""}${cell.value || ""}${cell.formula ? ` (${cell.formula})` : ""}`;
      return value;
    }).join(" | ")).join("\n");
    candidates.push(...splitEvidence(document.name, [table.page ? `page ${table.page}` : "", table.name || `table ${table.index || ""}`].filter(Boolean).join("; "), rows));
  }
  return candidates;
}

function retrieveDocumentEvidence(document, query, options = {}) {
  if (!document || typeof document !== "object") return [];
  const maxChars = Math.max(1000, Math.min(64_000, Number(options.maxChars) || DEFAULT_MAX_CHARS));
  const maxEvidence = Math.max(1, Math.min(16, Number(options.maxEvidence) || DEFAULT_MAX_EVIDENCE));
  const queryWords = [...new Set(words(query).filter((word) => !STOP_WORDS.has(word)))];
  const candidates = documentCandidates(document).map((candidate, index) => {
    const haystack = `${candidate.location} ${candidate.text}`.toLocaleLowerCase();
    let score = 0;
    for (const word of queryWords) {
      const matches = haystack.match(new RegExp(word.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&"), "gu")) || [];
      score += Math.min(matches.length, 6) * (word.length >= 6 ? 2 : 1);
    }
    return { ...candidate, index, score };
  });
  candidates.sort((left, right) => right.score - left.score || left.index - right.index);
  const selected = [];
  let total = 0;
  for (const candidate of candidates) {
    if (selected.length >= maxEvidence || total >= maxChars) break;
    const remaining = maxChars - total;
    const text = candidate.text.slice(0, remaining);
    if (!text.trim()) continue;
    selected.push({ name: candidate.name, location: candidate.location.slice(0, 320), text });
    total += text.length;
  }
  return selected;
}

module.exports = { DEFAULT_MAX_CHARS, DEFAULT_MAX_EVIDENCE, retrieveDocumentEvidence };
