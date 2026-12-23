"use strict";

function validateId(id, label = "memory identifier") {
  if (typeof id !== "string" || !id.trim() || id.length > 100) {
    throw new Error(`Invalid ${label}.`);
  }
  return id.trim();
}

function validateMemoryQuery(query = "") {
  if (typeof query !== "string" || query.length > 300) {
    throw new Error("Invalid memory search.");
  }
  return query;
}

function validateMemoryNode(node) {
  if (!node || typeof node !== "object") {
    throw new Error("Invalid memory node.");
  }
  if (typeof node.name !== "string" || !node.name.trim() || node.name.length > 200) {
    throw new Error("Invalid memory node name.");
  }
  if (typeof node.category !== "string" || !node.category.trim() || node.category.length > 80) {
    throw new Error("Invalid memory node category.");
  }
  if (node.description !== undefined && (typeof node.description !== "string" || node.description.length > 4000)) {
    throw new Error("Invalid memory node description.");
  }
  const confidence = node.confidence === undefined ? 0.9 : Number(node.confidence);
  const importance = node.importance === undefined ? 0.6 : Number(node.importance);
  if (!Number.isFinite(confidence) || confidence < 0 || confidence > 1) {
    throw new Error("Invalid memory confidence.");
  }
  if (!Number.isFinite(importance) || importance < 0 || importance > 1) {
    throw new Error("Invalid memory importance.");
  }
  return {
    id: typeof node.id === "string" && node.id.length <= 100 ? node.id : undefined,
    name: node.name.trim(),
    category: node.category.trim(),
    description: typeof node.description === "string" ? node.description : "",
    confidence,
    importance,
    sourceRef: typeof node.sourceRef === "string" && node.sourceRef.length <= 200 ? node.sourceRef : undefined,
    sourceConversation: typeof node.sourceConversation === "string" && node.sourceConversation.length <= 1000 ? node.sourceConversation : undefined,
    status: typeof node.status === "string" && ["active", "outdated", "superseded"].includes(node.status) ? node.status : undefined,
    properties: node.properties && typeof node.properties === "object" && !Array.isArray(node.properties) ? node.properties : {},
  };
}

function validateMemoryEdge(edge, requireId = false) {
  if (!edge || typeof edge !== "object") {
    throw new Error("Invalid memory relationship.");
  }
  if (requireId) {
    validateId(edge.id, "memory relationship identifier");
  }
  if (!requireId) {
    validateId(edge.source, "source node identifier");
    validateId(edge.target, "target node identifier");
  }
  if (typeof edge.relationship !== "string" || !edge.relationship.trim() || edge.relationship.length > 100) {
    throw new Error("Invalid memory relationship.");
  }
  const confidence = edge.confidence === undefined ? 0.9 : Number(edge.confidence);
  if (!Number.isFinite(confidence) || confidence < 0 || confidence > 1) {
    throw new Error("Invalid memory relationship confidence.");
  }
  return {
    id: requireId ? edge.id.trim() : undefined,
    source: typeof edge.source === "string" ? edge.source.trim() : "",
    target: typeof edge.target === "string" ? edge.target.trim() : "",
    relationship: edge.relationship.trim(),
    bidirectional: Boolean(edge.bidirectional),
    confidence,
    evidenceRef: typeof edge.evidenceRef === "string" && edge.evidenceRef.length <= 200 ? edge.evidenceRef : "",
  };
}

function validateMemorySettings(settings) {
  if (!settings || typeof settings !== "object") {
    throw new Error("Invalid memory settings.");
  }
  const maxContextChars = settings.maxContextChars === undefined ? 2400 : Math.floor(Number(settings.maxContextChars));
  const staleDays = settings.staleDays === undefined ? 90 : Math.floor(Number(settings.staleDays));
  if (!Number.isFinite(maxContextChars) || maxContextChars < 400 || maxContextChars > 8000) {
    throw new Error("Invalid maxContextChars value.");
  }
  if (!Number.isFinite(staleDays) || staleDays < 7 || staleDays > 3650) {
    throw new Error("Invalid staleDays value.");
  }
  return {
    automatic: Boolean(settings.automatic),
    requireApprovalSensitive: true,
    maxContextChars,
    staleDays,
  };
}

function validateConflictResolution(payload) {
  if (!payload || typeof payload !== "object") {
    throw new Error("Invalid conflict resolution request.");
  }
  const id = validateId(payload.id, "conflict identifier");
  const resolution = typeof payload.resolution === "string" ? payload.resolution.trim().toLowerCase() : "";
  if (!["keep_existing", "replace", "merge"].includes(resolution)) {
    throw new Error("Invalid conflict resolution action.");
  }
  return { id, resolution };
}

function registerMemoryIPC({ ipcMain, checkTrustedWindow, sendAssistantRequest }) {
  ipcMain.handle("lisa:memory-graph", async (event, query = "") => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryGraph: true, memorySearch: validateMemoryQuery(query) });
  });
  ipcMain.handle("lisa:memory-dashboard", async (event, query = "") => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryDashboard: true, memorySearch: validateMemoryQuery(query) });
  });
  ipcMain.handle("lisa:memory-node-details", async (event, id) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryNodeDetails: validateId(id) });
  });
  ipcMain.handle("lisa:memory-node-save", async (event, node) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryNode: validateMemoryNode(node) });
  });
  ipcMain.handle("lisa:memory-edge-save", async (event, edge) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryEdge: validateMemoryEdge(edge, false) });
  });
  ipcMain.handle("lisa:memory-edge-update", async (event, edge) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryEdgeUpdate: validateMemoryEdge(edge, true) });
  });
  ipcMain.handle("lisa:memory-edge-delete", async (event, id) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryDeleteEdge: validateId(id, "memory relationship identifier") });
  });
  ipcMain.handle("lisa:memory-node-delete", async (event, id) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryDeleteNode: validateId(id) });
  });
  ipcMain.handle("lisa:memory-delete-all", async (event, confirmed = false) => {
    checkTrustedWindow(event);
    if (confirmed !== true) {
      throw new Error("Explicit confirmation is required to delete all memories.");
    }
    return sendAssistantRequest({ memoryDeleteAll: true });
  });
  ipcMain.handle("lisa:memory-related", async (event, id) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryRelated: validateId(id) });
  });
  ipcMain.handle("lisa:memory-settings-get", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memorySettingsGet: true });
  });
  ipcMain.handle("lisa:memory-settings-set", async (event, settings) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memorySettingsSet: validateMemorySettings(settings) });
  });
  ipcMain.handle("lisa:memory-pending-list", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryPendingList: true });
  });
  ipcMain.handle("lisa:memory-pending-approve", async (event, id) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryPendingApprove: validateId(id, "pending memory identifier") });
  });
  ipcMain.handle("lisa:memory-pending-reject", async (event, id) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryPendingReject: validateId(id, "pending memory identifier") });
  });
  ipcMain.handle("lisa:memory-conflicts-list", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryConflictsList: true });
  });
  ipcMain.handle("lisa:memory-conflict-resolve", async (event, payload) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryConflictResolve: validateConflictResolution(payload) });
  });

  // Phase 5 — Episodic, Procedural, Consolidation, Proactive, Explainable & Backup
  ipcMain.handle("lisa:memory-episodes-list", async (event, options = {}) => {
    checkTrustedWindow(event);
    const kind = typeof options?.kind === "string" && ["all", "conversation", "project_activity", "decision", "event"].includes(options.kind) ? options.kind : "all";
    const query = validateMemoryQuery(options?.query || "");
    return sendAssistantRequest({ memoryEpisodesList: true, memoryEpisodeKind: kind, memorySearch: query });
  });
  ipcMain.handle("lisa:memory-episode-save", async (event, ep) => {
    checkTrustedWindow(event);
    if (!ep || typeof ep !== "object" || typeof ep.title !== "string" || !ep.title.trim() || ep.title.length > 240) {
      throw new Error("Invalid memory episode.");
    }
    return sendAssistantRequest({
      memoryEpisodeSave: {
        id: typeof ep.id === "string" && ep.id.length <= 100 ? ep.id : undefined,
        kind: typeof ep.kind === "string" ? ep.kind : "conversation",
        title: ep.title.trim(),
        summary: typeof ep.summary === "string" && ep.summary.length <= 2000 ? ep.summary : "",
        nodeIds: Array.isArray(ep.nodeIds) ? ep.nodeIds.filter((x) => typeof x === "string" && x.length <= 100).slice(0, 20) : [],
      },
    });
  });
  ipcMain.handle("lisa:memory-episode-delete", async (event, id) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryEpisodeDelete: validateId(id, "episode identifier") });
  });
  ipcMain.handle("lisa:memory-routines-list", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryRoutinesList: true });
  });
  ipcMain.handle("lisa:memory-routine-set", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object") throw new Error("Invalid routine update.");
    return sendAssistantRequest({
      memoryRoutineSet: {
        id: validateId(payload.id, "routine identifier"),
        confirmed: Boolean(payload.confirmed),
        enabled: Boolean(payload.enabled),
      },
    });
  });
  ipcMain.handle("lisa:memory-routine-delete", async (event, id) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryRoutineDelete: validateId(id, "routine identifier") });
  });
  ipcMain.handle("lisa:memory-suggestions-list", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memorySuggestionsList: true });
  });
  ipcMain.handle("lisa:memory-suggestion-resolve", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object") throw new Error("Invalid suggestion action.");
    const action = typeof payload.action === "string" ? payload.action.trim().toLowerCase() : "";
    if (!["accept", "dismiss", "snooze"].includes(action)) throw new Error("Invalid suggestion action.");
    const snoozeMinutes = Math.max(5, Math.min(10080, Math.floor(Number(payload.snoozeMinutes) || 60)));
    return sendAssistantRequest({
      memorySuggestionResolve: {
        id: validateId(payload.id, "suggestion identifier"),
        action,
        snoozeMinutes,
      },
    });
  });
  ipcMain.handle("lisa:memory-daily-briefing", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryDailyBriefing: true });
  });
  ipcMain.handle("lisa:memory-consolidate", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryConsolidate: true });
  });
  ipcMain.handle("lisa:memory-consolidation-runs", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryConsolidationRuns: true });
  });
  ipcMain.handle("lisa:memory-proactive-settings-get", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryProactiveSettingsGet: true });
  });
  ipcMain.handle("lisa:memory-proactive-settings-set", async (event, st) => {
    checkTrustedWindow(event);
    if (!st || typeof st !== "object") throw new Error("Invalid proactive settings.");
    return sendAssistantRequest({
      memoryProactiveSettingsSet: {
        globalEnabled: Boolean(st.globalEnabled),
        consolidationEnabled: Boolean(st.consolidationEnabled),
        consolidationIntervalMinutes: Math.max(5, Math.min(1440, Math.floor(Number(st.consolidationIntervalMinutes) || 30))),
        proactiveEnabled: Boolean(st.proactiveEnabled),
        briefingEnabled: Boolean(st.briefingEnabled),
        briefingTime: typeof st.briefingTime === "string" && /^\d{2}:\d{2}$/.test(st.briefingTime) ? st.briefingTime : "09:00",
        briefingFrequency: ["daily", "weekdays", "weekly"].includes(st.briefingFrequency) ? st.briefingFrequency : "daily",
      },
    });
  });
  ipcMain.handle("lisa:memory-explain-search", async (event, query = "") => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryExplainSearch: validateMemoryQuery(query) });
  });
  ipcMain.handle("lisa:memory-backup-export", async (event, passphrase) => {
    checkTrustedWindow(event);
    if (typeof passphrase !== "string" || passphrase.length < 8 || passphrase.length > 256) {
      throw new Error("Backup passphrase must be at least 8 characters.");
    }
    return sendAssistantRequest({ memoryBackupExport: passphrase });
  });
  ipcMain.handle("lisa:memory-backup-restore", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object" || !payload.backup || typeof payload.passphrase !== "string" || payload.passphrase.length < 8) {
      throw new Error("Invalid backup restore request.");
    }
    if (payload.replace === true && payload.confirmed !== true) {
      throw new Error("Explicit confirmation is required before destructive restore.");
    }
    return sendAssistantRequest({
      memoryBackupRestore: {
        backup: payload.backup,
        passphrase: payload.passphrase,
        replace: Boolean(payload.replace),
        confirmed: payload.confirmed === true,
      },
    });
  });

  // Phase 5.1 — Identity Profile, Project Checkpoints, Summaries, Category Controls, Temp Mode, Diagnostics
  ipcMain.handle("lisa:memory-profile-get", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryProfileGet: true });
  });
  ipcMain.handle("lisa:memory-profile-set", async (event, profile) => {
    checkTrustedWindow(event);
    if (!profile || typeof profile !== "object") throw new Error("Invalid user profile.");
    return sendAssistantRequest({ memoryProfileSet: profile });
  });
  ipcMain.handle("lisa:memory-checkpoints-list", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryCheckpointsList: true });
  });
  ipcMain.handle("lisa:memory-checkpoint-save", async (event, cp) => {
    checkTrustedWindow(event);
    if (!cp || typeof cp !== "object" || typeof cp.projectName !== "string" || !cp.projectName.trim() || cp.projectName.length > 120) {
      throw new Error("Invalid project checkpoint.");
    }
    return sendAssistantRequest({ memoryCheckpointSave: cp });
  });
  ipcMain.handle("lisa:memory-checkpoint-delete", async (event, id) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryCheckpointDelete: validateId(id, "checkpoint identifier") });
  });
  ipcMain.handle("lisa:memory-summaries-list", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memorySummariesList: true });
  });
  ipcMain.handle("lisa:memory-summary-delete", async (event, id) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memorySummaryDelete: validateId(id, "summary identifier") });
  });
  ipcMain.handle("lisa:memory-category-controls-get", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryCategoryControlsGet: true });
  });
  ipcMain.handle("lisa:memory-category-control-set", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object" || typeof payload.category !== "string" || !payload.category.trim()) {
      throw new Error("Invalid category control.");
    }
    return sendAssistantRequest({ memoryCategoryControlSet: { category: payload.category.trim(), enabled: Boolean(payload.enabled) } });
  });
  ipcMain.handle("lisa:memory-temporary-set", async (event, enabled) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryTemporarySet: Boolean(enabled) });
  });
  ipcMain.handle("lisa:memory-diagnostics-get", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryDiagnosticsGet: true });
  });
  ipcMain.handle("lisa:memory-startup-greeting", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ memoryStartupGreeting: true });
  });
  ipcMain.handle("lisa:memory-continue-work", async (event, projectName = "") => {
    checkTrustedWindow(event);
    const name = typeof projectName === "string" ? projectName.trim().slice(0, 120) : "";
    return sendAssistantRequest(name ? { memoryContinueWork: name } : { memoryContinueWorkLatest: true });
  });
}

module.exports = {
  registerMemoryIPC,
  validateConflictResolution,
  validateId,
  validateMemoryEdge,
  validateMemoryNode,
  validateMemoryQuery,
  validateMemorySettings,
};
