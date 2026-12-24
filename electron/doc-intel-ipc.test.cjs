const test = require("node:test");
const assert = require("node:assert/strict");
const { registerDocIntelIPC, validatePath, validateQuery } = require("./doc-intel-ipc.cjs");

test("doc-intel IPC enforces trusted-window authorization on every handler", async () => {
  const handlers = new Map();
  registerDocIntelIPC({
    ipcMain: { handle: (name, fn) => handlers.set(name, fn) },
    checkTrustedWindow: (event) => {
      if (!event?.trusted) throw new Error("Untrusted window");
    },
    sendAssistantRequest: async () => ({ data: { ok: true } }),
  });

  const channels = [
    "lisa:doc-roots-list",
    "lisa:doc-root-add",
    "lisa:doc-root-remove",
    "lisa:doc-index-run",
    "lisa:doc-index-status",
    "lisa:doc-index-clear",
    "lisa:doc-search",
    "lisa:doc-recent",
    "lisa:doc-preview",
    "lisa:doc-ask",
    "lisa:doc-spreadsheet-analyze",
    "lisa:doc-repo-inspect",
    "lisa:doc-duplicates",
    "lisa:doc-storage-analyze",
    "lisa:doc-file-remove",
  ];
  for (const ch of channels) {
    assert.ok(handlers.has(ch), `missing handler ${ch}`);
    await assert.rejects(() => handlers.get(ch)({ trusted: false }, {}), /Untrusted window/);
  }
});

test("doc-intel IPC validates paths, queries, and confirmation on index clear", async () => {
  const handlers = new Map();
  const sent = [];
  registerDocIntelIPC({
    ipcMain: { handle: (name, fn) => handlers.set(name, fn) },
    checkTrustedWindow: () => {},
    sendAssistantRequest: async (payload) => { sent.push(payload); return { data: { ok: true } }; },
  });

  assert.throws(() => validatePath("a\0b"), /Invalid path/);
  assert.throws(() => validateQuery("x".repeat(401)), /Invalid document search query/);
  await assert.rejects(() => handlers.get("lisa:doc-index-clear")({}, false), /Explicit confirmation/);

  await handlers.get("lisa:doc-index-clear")({}, true);
  await handlers.get("lisa:doc-search")({}, { query: "resume", fileType: "pdf" });
  await assert.rejects(() => handlers.get("lisa:doc-move")({}, { source: "C:\\a.txt", destination: "C:\\b.txt", confirmed: false }), /Explicit confirmation/);
  await assert.rejects(() => handlers.get("lisa:doc-rename")({}, { source: "C:\\a.txt", newName: "b.txt", confirmed: false }), /Explicit confirmation/);
  await assert.rejects(() => handlers.get("lisa:doc-organize")({}, { path: "C:\\docs", apply: true, confirmed: false }), /Explicit confirmation/);
  await handlers.get("lisa:backend-health")({});
  assert.equal(sent.length, 3);
  assert.equal(sent[0].docIndexClear, true);
  assert.equal(sent[1].docSearch.fileType, "pdf");
  assert.equal(sent[2].healthCheck, true);
});
