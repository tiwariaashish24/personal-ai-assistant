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
  assert.equal(item.statusLabel, "Attached locally; not analyzed");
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

test("extension handling is case-insensitive and strips path components", () => {
  assert.equal(extensionOf("C:\\x\\table.XLSX"), ".xlsx");
});
