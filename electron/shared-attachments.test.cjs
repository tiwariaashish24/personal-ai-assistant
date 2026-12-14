const test = require("node:test");
const assert = require("node:assert/strict");
const {
  MAX_ATTACHMENT_BYTES,
  SharedAttachmentStore,
  extensionOf,
} = require("./shared-attachments.cjs");

test("attachment store accepts supported office, image, text, and source formats without exposing paths", () => {
  const store = new SharedAttachmentStore({ now: () => 1_700_000_000_000, idFactory: () => "attachment-1" });
  const item = store.add({ name: "C:\\private\\report.pdf", bytes: Buffer.from("%PDF-1.7\n") });
  assert.equal(item.name, "report.pdf");
  assert.equal(item.mimeType, "application/pdf");
  assert.equal(item.status, "ready");
  assert.equal(item.statusLabel, "Attached locally; choose Process locally");
  assert.equal(item.preview.type, "none");
  assert.equal(JSON.stringify(item).includes("C:\\\\private"), false);
  assert.equal(store.getBytes(item.id).toString(), "%PDF-1.7\n");
});

test("attachment previews are local image or escaped-text data, not executable markup", () => {
  const store = new SharedAttachmentStore({ idFactory: (() => { let id = 0; return () => `id-${++id}`; })() });
  const image = store.add({ name: "picture.png", bytes: Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]) });
  const text = store.add({ name: "snippet.html", bytes: Buffer.from("<script>alert(1)</script>") });
  assert.match(image.preview.dataUrl, /^data:image\/png;base64,/u);
  assert.equal(text.preview.type, "text");
  assert.match(text.preview.text, /<script>/u);
});

test("unsupported, empty, oversized, and over-budget attachments fail clearly", () => {
  const store = new SharedAttachmentStore();
  assert.throws(() => store.add({ name: "old.doc", bytes: Buffer.from("x") }), /Unsupported file type/u);
  assert.throws(() => store.add({ name: "empty.txt", bytes: Buffer.alloc(0) }), /empty/u);
  assert.throws(() => store.add({ name: "large.txt", bytes: Buffer.alloc(MAX_ATTACHMENT_BYTES + 1) }), /20 MiB/u);
  const limited = new SharedAttachmentStore();
  const file = Buffer.alloc(10 * 1024 * 1024, 1);
  for (let index = 0; index < 6; index += 1) limited.add({ name: `part-${index}.txt`, bytes: file });
  assert.throws(() => limited.add({ name: "extra.txt", bytes: Buffer.from("x") }), /60 MiB/u);
});

test("duplicate names are independent, and removing files releases bytes", () => {
  let id = 0;
  const store = new SharedAttachmentStore({ idFactory: () => `id-${++id}` });
  const first = store.add({ name: "notes.md", bytes: Buffer.from("one") });
  const second = store.add({ name: "notes.md", bytes: Buffer.from("two") });
  assert.notEqual(first.id, second.id);
  const ownedBytes = store.items.get(first.id).bytes;
  assert.equal(store.remove(first.id), true);
  assert.deepEqual([...ownedBytes], [0, 0, 0]);
  assert.equal(store.getBytes(first.id), null);
  assert.equal(store.totalBytes, 3);
  store.clear();
  assert.equal(store.totalBytes, 0);
  assert.deepEqual(store.list(), []);
});

test("parsed document content remains local, strips image bytes from IPC preview, and clears on removal", () => {
  const store = new SharedAttachmentStore({ idFactory: () => "local-doc" });
  const attachment = store.add({ name: "notes.md", bytes: Buffer.from("# Local notes\nprivate body") });
  const document = {
    id: "digest",
    name: "notes.md",
    format: "Markdown",
    pageCount: 1,
    extractedText: "Local notes\nprivate body",
    parsedAt: "2026-12-14T00:00:00Z",
    sections: [{ index: 1, heading: "Local notes", text: "private body" }],
    tables: [],
    pages: [{ number: 1, text: "private body", dataBase64: "not-for-renderer" }],
    images: [{ id: "img", dataBase64: Buffer.from("private pixels").toString("base64"), mediaType: "image/png" }],
    warnings: [],
  };
  assert.equal(store.markProcessing(attachment.id), true);
  assert.equal(store.setDocument(attachment.id, document), true);
  const publicItem = store.list()[0];
  assert.equal(publicItem.status, "processed");
  assert.equal(publicItem.documentMetadata.textChars, document.extractedText.length);
  assert.equal("document" in publicItem, false);
  assert.equal(JSON.stringify(publicItem.documentMetadata).includes("private body"), false);
  const preview = store.getDocument(attachment.id);
  assert.equal(preview.untrusted, true);
  assert.equal(preview.extractedText, document.extractedText);
  assert.equal("dataBase64" in preview.pages[0], false);
  assert.equal("dataBase64" in preview.images[0], false);
  assert.equal(store.getDocumentImageBytes(attachment.id, "img").toString(), "private pixels");
  assert.equal(store.markProcessingCancelled(attachment.id), true);
  assert.equal(store.list()[0].status, "ready");
  assert.equal(store.setDocument(attachment.id, document), true);
  assert.equal(store.remove(attachment.id), true);
  assert.equal(store.getDocument(attachment.id), null);
});

test("local index metadata is validated, public, and survives cancelled reparsing", () => {
  const store = new SharedAttachmentStore({ idFactory: () => "indexed-doc" });
  const attachment = store.add({ name: "notes.md", bytes: Buffer.from("# Local notes\nprivate body") });
  const indexed = {
    id: attachment.digest,
    name: attachment.name,
    chunkCount: 3,
    embeddedChunks: 3,
    embeddingModel: "nomic-embed-text",
    semanticReady: true,
    indexedAt: "2026-12-14T00:00:00Z",
  };
  assert.equal(store.setIndexResult(attachment.id, indexed), true);
  assert.equal(store.list()[0].indexMetadata.semanticReady, true);
  assert.equal("document" in store.list()[0], false);
  assert.equal(JSON.stringify(store.list()[0].indexMetadata).includes("private body"), false);
  assert.equal(store.setIndexResult(attachment.id, { ...indexed, id: "wrong" }), false);
  assert.equal(store.markProcessingCancelled(attachment.id), true);
  assert.equal(store.list()[0].indexMetadata.id, attachment.digest);
  assert.equal(store.clearIndexResult(attachment.id), true);
  assert.equal(store.list()[0].indexMetadata, null);
});

test("extension handling is case-insensitive and strips path components", () => {
  assert.equal(extensionOf("C:\\x\\table.XLSX"), ".xlsx");
});
