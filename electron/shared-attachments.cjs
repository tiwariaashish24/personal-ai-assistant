const { createHash, randomUUID } = require("node:crypto");

const MAX_ATTACHMENT_BYTES = 20 * 1024 * 1024;
const MAX_TOTAL_ATTACHMENT_BYTES = 60 * 1024 * 1024;
const MAX_IMAGE_PREVIEW_BYTES = 8 * 1024 * 1024;
const TEXT_PREVIEW_CHARS = 2400;

const FORMATS = Object.freeze({
  ".pdf": { mimeType: "application/pdf", kind: "document" },
  ".docx": { mimeType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", kind: "document" },
  ".txt": { mimeType: "text/plain", kind: "text" },
  ".md": { mimeType: "text/markdown", kind: "text" },
  ".xlsx": { mimeType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", kind: "document" },
  ".csv": { mimeType: "text/csv", kind: "text" },
  ".pptx": { mimeType: "application/vnd.openxmlformats-officedocument.presentationml.presentation", kind: "document" },
  ".png": { mimeType: "image/png", kind: "image" },
  ".jpg": { mimeType: "image/jpeg", kind: "image" },
  ".jpeg": { mimeType: "image/jpeg", kind: "image" },
  ".json": { mimeType: "application/json", kind: "text" },
  ".html": { mimeType: "text/html", kind: "text" },
  ".go": { mimeType: "text/x-go", kind: "text" },
  ".js": { mimeType: "text/javascript", kind: "text" },
  ".cjs": { mimeType: "text/javascript", kind: "text" },
  ".mjs": { mimeType: "text/javascript", kind: "text" },
  ".ts": { mimeType: "text/typescript", kind: "text" },
  ".tsx": { mimeType: "text/typescript", kind: "text" },
  ".jsx": { mimeType: "text/javascript", kind: "text" },
  ".py": { mimeType: "text/x-python", kind: "text" },
  ".java": { mimeType: "text/x-java", kind: "text" },
  ".cs": { mimeType: "text/plain", kind: "text" },
  ".c": { mimeType: "text/plain", kind: "text" },
  ".h": { mimeType: "text/plain", kind: "text" },
  ".cpp": { mimeType: "text/plain", kind: "text" },
  ".rs": { mimeType: "text/plain", kind: "text" },
  ".sh": { mimeType: "text/plain", kind: "text" },
  ".ps1": { mimeType: "text/plain", kind: "text" },
  ".sql": { mimeType: "text/plain", kind: "text" },
  ".css": { mimeType: "text/css", kind: "text" },
  ".xml": { mimeType: "application/xml", kind: "text" },
  ".yaml": { mimeType: "text/yaml", kind: "text" },
  ".yml": { mimeType: "text/yaml", kind: "text" },
});

function extensionOf(name) {
  const base = typeof name === "string" ? name.split(/[\\/]/u).at(-1) || "" : "";
  const dot = base.lastIndexOf(".");
  return dot > 0 ? base.slice(dot).toLowerCase() : "";
}

function safeName(name) {
  const base = String(name || "attachment").split(/[\\/]/u).at(-1) || "attachment";
  return base.replace(/[\u0000-\u001f\u007f]/gu, "_").slice(0, 240);
}

function hasExpectedSignature(extension, bytes) {
  if (extension === ".pdf") return bytes.subarray(0, 5).toString("ascii") === "%PDF-";
  if (extension === ".png") return bytes.length >= 8 && bytes.subarray(0, 8).equals(Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]));
  if (extension === ".jpg" || extension === ".jpeg") return bytes.length >= 4 && bytes[0] === 0xff && bytes[1] === 0xd8 && bytes.at(-2) === 0xff && bytes.at(-1) === 0xd9;
  if ([".docx", ".xlsx", ".pptx"].includes(extension)) return bytes.length >= 4 && bytes[0] === 0x50 && bytes[1] === 0x4b && bytes[2] === 0x03 && bytes[3] === 0x04;
  return !bytes.includes(0);
}

class SharedAttachmentStore {
  constructor({ now = Date.now, idFactory = randomUUID } = {}) {
    this.now = now;
    this.idFactory = idFactory;
    this.items = new Map();
    this.totalBytes = 0;
  }

  add({ name, bytes }) {
    const safeFilename = safeName(name);
    const format = FORMATS[extensionOf(safeFilename)];
    if (!format) throw new Error(`Unsupported file type: ${extensionOf(safeFilename) || "no extension"}. Choose PDF, DOCX, TXT, Markdown, XLSX, CSV, PPTX, PNG, JPEG, JSON, HTML, or supported source code.`);
    if (!Buffer.isBuffer(bytes) && !(bytes instanceof Uint8Array)) throw new Error("The attachment could not be read as file bytes.");
    if (bytes.byteLength === 0) throw new Error(`${safeFilename} is empty.`);
    if (bytes.byteLength > MAX_ATTACHMENT_BYTES) throw new Error(`${safeFilename} exceeds the 20 MiB per-file limit.`);
    if (this.totalBytes + bytes.byteLength > MAX_TOTAL_ATTACHMENT_BYTES) throw new Error("Attachments exceed the 60 MiB in-memory limit. Remove a file before adding another.");

    const content = Buffer.from(bytes);
    const extension = extensionOf(safeFilename);
    if (!hasExpectedSignature(extension, content)) {
      content.fill(0);
      throw new Error(`${safeFilename} does not match its declared file type or appears corrupted.`);
    }
    const digest = createHash("sha256").update(content).digest("hex");
    const preview = this.createPreview(format, content);
    const item = {
      id: this.idFactory(),
      name: safeFilename,
      mimeType: format.mimeType,
      kind: format.kind,
      size: content.byteLength,
      digest,
      status: "ready",
      statusLabel: "Attached locally; choose Process locally",
      document: null,
      documentMetadata: null,
      indexMetadata: null,
      createdAt: new Date(this.now()).toISOString(),
      preview,
      bytes: content,
    };
    this.items.set(item.id, item);
    this.totalBytes += content.byteLength;
    return this.toPublic(item);
  }

  createPreview(format, bytes) {
    if (format.kind === "image" && bytes.byteLength <= MAX_IMAGE_PREVIEW_BYTES) {
      const mimeType = format.mimeType;
      return { type: "image", dataUrl: `data:${mimeType};base64,${bytes.toString("base64")}` };
    }
    if (format.kind === "text") {
      const sample = bytes.subarray(0, TEXT_PREVIEW_CHARS * 4).toString("utf8");
      if (sample.includes("\u0000")) return { type: "none" };
      return { type: "text", text: sample.slice(0, TEXT_PREVIEW_CHARS), truncated: bytes.byteLength > Buffer.byteLength(sample) };
    }
    return { type: "none" };
  }

  toPublic(item) {
    const { bytes, document, ...metadata } = item;
    return { ...metadata, preview: { ...metadata.preview } };
  }

  list() {
    return [...this.items.values()].map((item) => this.toPublic(item));
  }

  getBytes(id) {
    const item = this.items.get(id);
    return item ? Buffer.from(item.bytes) : null;
  }

  markProcessing(id) {
    const item = this.items.get(id);
    if (!item) return false;
    item.status = "processing";
    item.statusLabel = "Processing locally";
    item.document = null;
    item.documentMetadata = null;
    return true;
  }

  setDocument(id, document) {
    const item = this.items.get(id);
    if (!item || !document || typeof document !== "object") return false;
    item.document = document;
    item.documentMetadata = {
      id: document.id,
      format: document.format,
      title: document.title || "",
      author: document.author || "",
      pageCount: Number.isSafeInteger(document.pageCount) ? document.pageCount : 0,
      sectionCount: Array.isArray(document.sections) ? document.sections.length : 0,
      tableCount: Array.isArray(document.tables) ? document.tables.length : 0,
      imageCount: Array.isArray(document.images) ? document.images.length : 0,
      warningCount: Array.isArray(document.warnings) ? document.warnings.length : 0,
      textChars: typeof document.extractedText === "string" ? document.extractedText.length : 0,
      parsedAt: document.parsedAt || "",
    };
    item.status = "processed";
    item.statusLabel = "Processed locally; not shared with AI";
    return true;
  }

  setIndexResult(id, result) {
    const item = this.items.get(id);
    if (!item || !result || typeof result !== "object" || result.id !== item.digest) return false;
    item.indexMetadata = {
      id: result.id,
      chunkCount: Number.isSafeInteger(result.chunkCount) ? result.chunkCount : 0,
      embeddedChunks: Number.isSafeInteger(result.embeddedChunks) ? result.embeddedChunks : 0,
      embeddingModel: typeof result.embeddingModel === "string" ? result.embeddingModel : "",
      semanticReady: result.semanticReady === true,
      reused: result.reused === true,
      warning: typeof result.warning === "string" ? result.warning.slice(0, 240) : "",
      indexedAt: typeof result.indexedAt === "string" ? result.indexedAt : "",
    };
    item.statusLabel = item.indexMetadata.semanticReady
      ? `Indexed locally with ${item.indexMetadata.embeddingModel}`
      : "Indexed locally for keyword search";
    return true;
  }

  clearIndexResult(id) {
    const item = this.items.get(id);
    if (!item) return false;
    item.indexMetadata = null;
    if (item.status === "processed") item.statusLabel = "Processed locally; not shared with AI";
    return true;
  }

  markProcessingError(id, message) {
    const item = this.items.get(id);
    if (!item) return false;
    item.document = null;
    item.documentMetadata = null;
    item.status = "error";
    item.statusLabel = typeof message === "string" ? message.slice(0, 240) : "Local processing failed";
    return true;
  }

  markProcessingCancelled(id) {
    const item = this.items.get(id);
    if (!item) return false;
    item.document = null;
    item.documentMetadata = null;
    item.status = "ready";
    item.statusLabel = "Processing cancelled; still local";
    return true;
  }

  getDocument(id) {
    const item = this.items.get(id);
    if (!item?.document) return null;
    const document = item.document;
    return {
      id: document.id,
      name: document.name,
      format: document.format,
      sizeBytes: document.sizeBytes,
      title: document.title || "",
      author: document.author || "",
      pageCount: document.pageCount || 0,
      extractedText: document.extractedText || "",
      pages: Array.isArray(document.pages) ? document.pages.map(({ dataBase64, ...page }) => ({ ...page })) : [],
      sections: Array.isArray(document.sections) ? document.sections.map((section) => ({ ...section })) : [],
      tables: Array.isArray(document.tables) ? document.tables.map((table) => ({
        ...table,
        rows: Array.isArray(table.rows) ? table.rows.map((row) => row.map((cell) => ({ ...cell }))) : [],
      })) : [],
      images: Array.isArray(document.images) ? document.images.map(({ dataBase64, ...image }) => ({ ...image })) : [],
      warnings: Array.isArray(document.warnings) ? [...document.warnings] : [],
      untrusted: true,
      parsedAt: document.parsedAt || "",
    };
  }

  getDocumentImageBytes(id, imageId) {
    const item = this.items.get(id);
    const image = item?.document?.images?.find((candidate) => candidate.id === imageId);
    if (!image || typeof image.dataBase64 !== "string") return null;
    try { return Buffer.from(image.dataBase64, "base64"); } catch { return null; }
  }

  remove(id) {
    const item = this.items.get(id);
    if (!item) return false;
    item.bytes.fill(0);
    item.bytes = Buffer.alloc(0);
    item.document = null;
    item.documentMetadata = null;
    this.totalBytes = Math.max(0, this.totalBytes - item.size);
    this.items.delete(id);
    return true;
  }

  clear() {
    for (const id of this.items.keys()) this.remove(id);
  }
}

module.exports = {
  FORMATS,
  MAX_ATTACHMENT_BYTES,
  MAX_TOTAL_ATTACHMENT_BYTES,
  SharedAttachmentStore,
  extensionOf,
  hasExpectedSignature,
};
