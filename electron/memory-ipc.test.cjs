const test = require("node:test");
const assert = require("node:assert/strict");
const {
  registerMemoryIPC,
  validateConflictResolution,
  validateMemoryEdge,
  validateMemoryNode,
  validateMemoryQuery,
  validateMemorySettings,
} = require("./memory-ipc.cjs");

test("memory IPC enforces trusted-window authorization on every handler", async () => {
  const handlers = new Map();
  const sent = [];
  registerMemoryIPC({
    ipcMain: {
      handle: (name, fn) => handlers.set(name, fn),
    },
    checkTrustedWindow: (event) => {
      if (!event?.trusted) {
        throw new Error("Untrusted window");
      }
    },
    sendAssistantRequest: async (payload) => {
      sent.push(payload);
      return { data: { ok: true } };
    },
  });

  const expectedChannels = [
    "lisa:memory-graph",
    "lisa:memory-dashboard",
    "lisa:memory-node-details",
    "lisa:memory-node-save",
    "lisa:memory-edge-save",
    "lisa:memory-edge-update",
    "lisa:memory-edge-delete",
    "lisa:memory-node-delete",
    "lisa:memory-delete-all",
    "lisa:memory-related",
    "lisa:memory-settings-get",
    "lisa:memory-settings-set",
    "lisa:memory-pending-list",
    "lisa:memory-pending-approve",
    "lisa:memory-pending-reject",
    "lisa:memory-conflicts-list",
    "lisa:memory-conflict-resolve",
    "lisa:memory-episodes-list",
    "lisa:memory-episode-save",
    "lisa:memory-episode-delete",
    "lisa:memory-routines-list",
    "lisa:memory-routine-set",
    "lisa:memory-routine-delete",
    "lisa:memory-suggestions-list",
    "lisa:memory-suggestion-resolve",
    "lisa:memory-daily-briefing",
    "lisa:memory-consolidate",
    "lisa:memory-consolidation-runs",
    "lisa:memory-proactive-settings-get",
    "lisa:memory-proactive-settings-set",
    "lisa:memory-explain-search",
    "lisa:memory-backup-export",
    "lisa:memory-backup-restore",
    "lisa:memory-profile-get",
    "lisa:memory-profile-set",
    "lisa:memory-checkpoints-list",
    "lisa:memory-checkpoint-save",
    "lisa:memory-checkpoint-delete",
    "lisa:memory-summaries-list",
    "lisa:memory-summary-delete",
    "lisa:memory-category-controls-get",
    "lisa:memory-category-control-set",
    "lisa:memory-temporary-set",
    "lisa:memory-diagnostics-get",
    "lisa:memory-startup-greeting",
    "lisa:memory-continue-work",
  ];

  for (const ch of expectedChannels) {
    assert.ok(handlers.has(ch), `missing IPC handler ${ch}`);
    await assert.rejects(
      () => handlers.get(ch)({ trusted: false }, "test-id"),
      /Untrusted window/,
    );
  }
  assert.equal(sent.length, 0);
});

test("memory IPC validates node, edge, settings, conflict, and delete-all requests", async () => {
  const handlers = new Map();
  const sent = [];
  registerMemoryIPC({
    ipcMain: { handle: (name, fn) => handlers.set(name, fn) },
    checkTrustedWindow: () => {},
    sendAssistantRequest: async (payload) => {
      sent.push(payload);
      return { data: { ok: true } };
    },
  });

  assert.throws(() => validateMemoryQuery("x".repeat(301)), /Invalid memory search/);
  assert.throws(() => validateMemoryNode({ name: "", category: "project" }), /Invalid memory node name/);
  assert.throws(() => validateMemoryNode({ name: "LISA", category: "project", confidence: 2 }), /Invalid memory confidence/);
  assert.throws(() => validateMemoryEdge({ source: "a", target: "b", relationship: "" }, false), /Invalid memory relationship/);
  assert.throws(() => validateMemorySettings({ automatic: true, maxContextChars: 100 }), /Invalid maxContextChars/);
  assert.throws(() => validateConflictResolution({ id: "c1", resolution: "overwrite_all" }), /Invalid conflict resolution/);

  // delete-all must require explicit confirmed=true
  await assert.rejects(
    () => handlers.get("lisa:memory-delete-all")({}, false),
    /Explicit confirmation/,
  );

  await handlers.get("lisa:memory-dashboard")({}, "LISA");
  await handlers.get("lisa:memory-node-save")({}, { name: "LISA", category: "project", description: "Assistant", confidence: 0.9, importance: 0.8 });
  await handlers.get("lisa:memory-edge-update")({}, { id: "e1", source: "a", target: "b", relationship: "USES", bidirectional: true, confidence: 0.85 });
  await handlers.get("lisa:memory-pending-approve")({}, "p1");
  await handlers.get("lisa:memory-pending-reject")({}, "p2");
  await handlers.get("lisa:memory-conflict-resolve")({}, { id: "c1", resolution: "merge" });
  await handlers.get("lisa:memory-settings-set")({}, { automatic: false, maxContextChars: 2000, staleDays: 60 });
  await handlers.get("lisa:memory-delete-all")({}, true);

  assert.equal(sent.length, 8);
  assert.equal(sent[0].memoryDashboard, true);
  assert.equal(sent[2].memoryEdgeUpdate.relationship, "USES");
  assert.equal(sent[5].memoryConflictResolve.resolution, "merge");
  // Sensitive approval invariant cannot be turned off through IPC
  assert.equal(sent[6].memorySettingsSet.requireApprovalSensitive, true);
  assert.equal(sent[7].memoryDeleteAll, true);

  // Phase 5 validation checks: backup passphrase & confirmed destructive restore
  await assert.rejects(() => handlers.get("lisa:memory-backup-export")({}, "short"), /at least 8 characters/);
  await assert.rejects(
    () => handlers.get("lisa:memory-backup-restore")({}, { backup: {}, passphrase: "long-enough-password", replace: true, confirmed: false }),
    /Explicit confirmation/,
  );
  await assert.rejects(
    () => handlers.get("lisa:memory-suggestion-resolve")({}, { id: "s1", action: "execute_now" }),
    /Invalid suggestion action/,
  );
});
