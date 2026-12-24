const { contextBridge, ipcRenderer } = require("electron");

contextBridge.exposeInMainWorld("lisa", {
  executeCommand: (command, stream = false, options = {}) => ipcRenderer.invoke("lisa:execute", command, stream, options),
  desktopVoiceAction: (action, payload = {}) => ipcRenderer.invoke("lisa:desktop-voice-action", action, payload),
  executeDesktopTextIntent: (intent, expectedWindow) => ipcRenderer.invoke("lisa:desktop-text-intent", intent, expectedWindow),
  cancelAll: () => ipcRenderer.invoke("lisa:cancel-all"),
  clearConversation: () => ipcRenderer.invoke("lisa:clear-conversation"),
  getIntegrations: () => ipcRenderer.invoke("lisa:integrations"),
  getTasks: () => ipcRenderer.invoke("lisa:tasks"),
  getAgentDashboard: () => ipcRenderer.invoke("lisa:agent-dashboard"),
  getMemoryGraph: (query = "") => ipcRenderer.invoke("lisa:memory-graph", query),
  getMemoryDashboard: (query = "") => ipcRenderer.invoke("lisa:memory-dashboard", query),
  getMemoryNodeDetails: (id) => ipcRenderer.invoke("lisa:memory-node-details", id),
  saveMemoryNode: (node) => ipcRenderer.invoke("lisa:memory-node-save", node),
  saveMemoryEdge: (edge) => ipcRenderer.invoke("lisa:memory-edge-save", edge),
  updateMemoryEdge: (edge) => ipcRenderer.invoke("lisa:memory-edge-update", edge),
  deleteMemoryEdge: (id) => ipcRenderer.invoke("lisa:memory-edge-delete", id),
  deleteMemoryNode: (id) => ipcRenderer.invoke("lisa:memory-node-delete", id),
  deleteAllMemories: (confirmed = false) => ipcRenderer.invoke("lisa:memory-delete-all", confirmed),
  getRelatedMemories: (id) => ipcRenderer.invoke("lisa:memory-related", id),
  getMemorySettings: () => ipcRenderer.invoke("lisa:memory-settings-get"),
  updateMemorySettings: (settings) => ipcRenderer.invoke("lisa:memory-settings-set", settings),
  getPendingMemories: () => ipcRenderer.invoke("lisa:memory-pending-list"),
  approvePendingMemory: (id) => ipcRenderer.invoke("lisa:memory-pending-approve", id),
  rejectPendingMemory: (id) => ipcRenderer.invoke("lisa:memory-pending-reject", id),
  getMemoryConflicts: () => ipcRenderer.invoke("lisa:memory-conflicts-list"),
  resolveMemoryConflict: (id, resolution) => ipcRenderer.invoke("lisa:memory-conflict-resolve", { id, resolution }),
  getMemoryEpisodes: (options = {}) => ipcRenderer.invoke("lisa:memory-episodes-list", options),
  saveMemoryEpisode: (ep) => ipcRenderer.invoke("lisa:memory-episode-save", ep),
  deleteMemoryEpisode: (id) => ipcRenderer.invoke("lisa:memory-episode-delete", id),
  getMemoryRoutines: () => ipcRenderer.invoke("lisa:memory-routines-list"),
  setMemoryRoutineState: (id, confirmed, enabled) => ipcRenderer.invoke("lisa:memory-routine-set", { id, confirmed, enabled }),
  deleteMemoryRoutine: (id) => ipcRenderer.invoke("lisa:memory-routine-delete", id),
  getMemorySuggestions: () => ipcRenderer.invoke("lisa:memory-suggestions-list"),
  resolveMemorySuggestion: (id, action, snoozeMinutes = 60) => ipcRenderer.invoke("lisa:memory-suggestion-resolve", { id, action, snoozeMinutes }),
  getDailyBriefing: () => ipcRenderer.invoke("lisa:memory-daily-briefing"),
  runMemoryConsolidation: () => ipcRenderer.invoke("lisa:memory-consolidate"),
  getConsolidationRuns: () => ipcRenderer.invoke("lisa:memory-consolidation-runs"),
  getProactiveSettings: () => ipcRenderer.invoke("lisa:memory-proactive-settings-get"),
  updateProactiveSettings: (settings) => ipcRenderer.invoke("lisa:memory-proactive-settings-set", settings),
  explainMemorySearch: (query) => ipcRenderer.invoke("lisa:memory-explain-search", query),
  exportMemoryBackup: (passphrase) => ipcRenderer.invoke("lisa:memory-backup-export", passphrase),
  restoreMemoryBackup: (payload) => ipcRenderer.invoke("lisa:memory-backup-restore", payload),
  getUserProfile: () => ipcRenderer.invoke("lisa:memory-profile-get"),
  updateUserProfile: (profile) => ipcRenderer.invoke("lisa:memory-profile-set", profile),
  getProjectCheckpoints: () => ipcRenderer.invoke("lisa:memory-checkpoints-list"),
  saveProjectCheckpoint: (cp) => ipcRenderer.invoke("lisa:memory-checkpoint-save", cp),
  deleteProjectCheckpoint: (id) => ipcRenderer.invoke("lisa:memory-checkpoint-delete", id),
  getConversationSummaries: () => ipcRenderer.invoke("lisa:memory-summaries-list"),
  deleteConversationSummary: (id) => ipcRenderer.invoke("lisa:memory-summary-delete", id),
  getMemoryCategoryControls: () => ipcRenderer.invoke("lisa:memory-category-controls-get"),
  setMemoryCategoryEnabled: (category, enabled) => ipcRenderer.invoke("lisa:memory-category-control-set", { category, enabled }),
  setTemporaryConversation: (enabled) => ipcRenderer.invoke("lisa:memory-temporary-set", enabled),
  getMemoryDiagnostics: () => ipcRenderer.invoke("lisa:memory-diagnostics-get"),
  getStartupGreeting: () => ipcRenderer.invoke("lisa:memory-startup-greeting"),
  continuePreviousWork: (projectName = "") => ipcRenderer.invoke("lisa:memory-continue-work", projectName),
  getDocRoots: () => ipcRenderer.invoke("lisa:doc-roots-list"),
  addDocRoot: (payload) => ipcRenderer.invoke("lisa:doc-root-add", payload),
  removeDocRoot: (id) => ipcRenderer.invoke("lisa:doc-root-remove", id),
  runDocIndex: () => ipcRenderer.invoke("lisa:doc-index-run"),
  getDocIndexStatus: () => ipcRenderer.invoke("lisa:doc-index-status"),
  clearDocIndex: (confirmed = false) => ipcRenderer.invoke("lisa:doc-index-clear", confirmed),
  searchDocuments: (filter) => ipcRenderer.invoke("lisa:doc-search", filter),
  getRecentDocuments: () => ipcRenderer.invoke("lisa:doc-recent"),
  previewDocument: (rawPath) => ipcRenderer.invoke("lisa:doc-preview", rawPath),
  askDocuments: (question, docIds = []) => ipcRenderer.invoke("lisa:doc-ask", { question, docIds }),
  analyzeSpreadsheet: (rawPath) => ipcRenderer.invoke("lisa:doc-spreadsheet-analyze", rawPath),
  inspectRepository: (rawPath, symbol = "") => ipcRenderer.invoke("lisa:doc-repo-inspect", { path: rawPath, symbol }),
  findDuplicateFiles: () => ipcRenderer.invoke("lisa:doc-duplicates"),
  analyzeStorage: (rawPath) => ipcRenderer.invoke("lisa:doc-storage-analyze", rawPath),
  removeIndexedDoc: (id) => ipcRenderer.invoke("lisa:doc-file-remove", id),
  getBackendHealth: () => ipcRenderer.invoke("lisa:backend-health"),
  getAvailableDrives: () => ipcRenderer.invoke("lisa:doc-drives"),
  pauseDocIndex: () => ipcRenderer.invoke("lisa:doc-index-pause"),
  resumeDocIndex: () => ipcRenderer.invoke("lisa:doc-index-resume"),
  cancelDocIndex: () => ipcRenderer.invoke("lisa:doc-index-cancel"),
  getDocIndexControl: () => ipcRenderer.invoke("lisa:doc-index-control"),
  setDocFavorite: (docId, favorite) => ipcRenderer.invoke("lisa:doc-favorite-set", { docId, favorite }),
  getFavoriteDocs: () => ipcRenderer.invoke("lisa:doc-favorites"),
  setDocProgress: (payload) => ipcRenderer.invoke("lisa:doc-progress-set", payload),
  getDocActivity: () => ipcRenderer.invoke("lisa:doc-activity"),
  renderPDFPage: (payload) => ipcRenderer.invoke("lisa:doc-render-page", payload),
  getDocOCRReport: (rawPath) => ipcRenderer.invoke("lisa:doc-ocr-report", rawPath),
  getLocalVisionCapability: () => ipcRenderer.invoke("lisa:doc-vision-cap"),
  copyDocFile: (payload) => ipcRenderer.invoke("lisa:doc-copy", payload),
  moveDocFile: (payload) => ipcRenderer.invoke("lisa:doc-move", payload),
  renameDocFile: (payload) => ipcRenderer.invoke("lisa:doc-rename", payload),
  createDocFolder: (rawPath) => ipcRenderer.invoke("lisa:doc-mkdir", rawPath),
  openDocFile: (rawPath) => ipcRenderer.invoke("lisa:doc-open", rawPath),
  revealDocFile: (rawPath) => ipcRenderer.invoke("lisa:doc-reveal", rawPath),
  organizeDocFolder: (payload) => ipcRenderer.invoke("lisa:doc-organize", payload),
  findUnusedLargeFiles: (rawPath) => ipcRenderer.invoke("lisa:doc-unused-large", rawPath),
  compareDocuments: (first, second) => ipcRenderer.invoke("lisa:doc-compare", { first, second }),
  createDocumentFile: (payload) => ipcRenderer.invoke("lisa:doc-create", payload),
  previewDocumentEdit: (rawPath, content) => ipcRenderer.invoke("lisa:doc-preview-edit", { path: rawPath, content }),
  getDocRevisions: () => ipcRenderer.invoke("lisa:doc-revisions"),
  sendDocChat: (payload) => ipcRenderer.invoke("lisa:doc-chat-send", payload),
  getDocChatThreads: () => ipcRenderer.invoke("lisa:doc-chat-threads"),
  getDocChatMessages: (threadId) => ipcRenderer.invoke("lisa:doc-chat-messages", threadId),
  onBackendHealth: (listener) => {
    const handler = (_event, health) => listener(health);
    ipcRenderer.on("lisa:backend-health", handler);
    return () => ipcRenderer.removeListener("lisa:backend-health", handler);
  },
  cancelAgentTask: (taskId) => ipcRenderer.invoke("lisa:agent-task-cancel", taskId),
  getNotifications: () => ipcRenderer.invoke("lisa:notifications"),
  getVoiceSettings: () => ipcRenderer.invoke("lisa:voice-settings"),
  setVoiceSetting: (key, value) => ipcRenderer.invoke("lisa:voice-setting", key, value),
  logVoiceDiagnostic: (record) => ipcRenderer.invoke("lisa:voice-diagnostic-log", record),
  getDiagnostics: () => ipcRenderer.invoke("lisa:diagnostics"),
  exportVoiceDiagnostics: (report) => ipcRenderer.invoke("lisa:voice-diagnostics-export", report),
  getVoiceDiagnostics: () => ipcRenderer.invoke("lisa:voice-diagnostics"),
  setVoiceControl: (action) => ipcRenderer.invoke("lisa:voice-control", action),
  transcribeAudio: (audio, language) => ipcRenderer.invoke("lisa:voice-transcribe", audio, language),
  speak: (text, options = {}) => ipcRenderer.invoke("lisa:voice-speak", text, options),
  geminiStart: () => ipcRenderer.invoke("lisa:gemini-start"),
  geminiStop: () => ipcRenderer.invoke("lisa:gemini-stop"),
  geminiAudio: (audio) => ipcRenderer.send("lisa:gemini-audio", audio),
  geminiAudioProbe: (audio) => ipcRenderer.invoke("lisa:gemini-audio-probe", audio),
  interruptSpeech: () => ipcRenderer.invoke("lisa:voice-interrupt"),
  duckAudio: () => ipcRenderer.invoke("lisa:media-duck"),
  restoreAudio: () => ipcRenderer.invoke("lisa:media-restore"),
  getMediaState: () => ipcRenderer.invoke("lisa:media-state"),
  getAIStatus: () => ipcRenderer.invoke("lisa:ai-status"),
  setVoiceState: (state, detail) => ipcRenderer.send("lisa:voice-state", { state, detail }),
  getWorkspace: () => ipcRenderer.invoke("lisa:workspace"),
  getScreenCaptureSources: () => ipcRenderer.invoke("lisa:screen-sources"),
  getScreenObservationStatus: () => ipcRenderer.invoke("lisa:screen-observation-status"),
  startScreenObservation: (options) => ipcRenderer.invoke("lisa:screen-observation-start", options),
  stopScreenObservation: () => ipcRenderer.invoke("lisa:screen-observation-stop"),
  clearScreenObservationContext: () => ipcRenderer.invoke("lisa:screen-observation-clear"),
  captureScreenSource: (sourceId) => ipcRenderer.invoke("lisa:screen-capture", sourceId),
  captureActiveWindow: () => ipcRenderer.invoke("lisa:screen-capture-active"),
  clearScreenCapture: (captureId) => ipcRenderer.invoke("lisa:screen-clear-capture", captureId),
  shareScreenCapture: (captureId, prompt) => ipcRenderer.invoke("lisa:screen-share-capture", captureId, prompt),
  startScreenSharing: (options) => ipcRenderer.invoke("lisa:screen-sharing-start", options),
  switchScreenSharing: (options) => ipcRenderer.invoke("lisa:screen-sharing-switch", options),
  pauseScreenSharing: () => ipcRenderer.invoke("lisa:screen-sharing-pause"),
  resumeScreenSharing: () => ipcRenderer.invoke("lisa:screen-sharing-resume"),
  stopScreenSharing: () => ipcRenderer.invoke("lisa:screen-sharing-stop"),
  sendScreenAwareText: (text) => ipcRenderer.invoke("lisa:gemini-text", text),
  getAttachments: () => ipcRenderer.invoke("lisa:attachments-list"),
  getAttachmentDocument: (id) => ipcRenderer.invoke("lisa:attachments-document", id),
  setActiveDocument: (id) => ipcRenderer.invoke("lisa:attachments-set-active", id),
  askAboutDocument: (question, id) => ipcRenderer.invoke("lisa:attachments-ask", question, id),
  analyzeDocumentImage: (id, imageId, prompt) => ipcRenderer.invoke("lisa:attachments-analyze-image", id, imageId, prompt),
  processAttachment: (id, processId) => ipcRenderer.invoke("lisa:attachments-process", id, processId),
  indexAttachment: (id, processId) => ipcRenderer.invoke("lisa:attachments-index", id, processId),
  chooseAttachments: (processId) => ipcRenderer.invoke("lisa:attachments-choose", processId),
  addAttachment: (payload) => ipcRenderer.invoke("lisa:attachments-add", payload),
  pasteClipboardImage: () => ipcRenderer.invoke("lisa:attachments-paste-image"),
  removeAttachment: (id) => ipcRenderer.invoke("lisa:attachments-remove", id),
  clearAttachments: () => ipcRenderer.invoke("lisa:attachments-clear"),
  cancelAttachmentProcessing: (processId) => ipcRenderer.invoke("lisa:attachments-cancel", processId),
  readScreenTextLocally: () => ipcRenderer.invoke("lisa:screen-read-text"),
  setWindowMode: (mode) => ipcRenderer.invoke("lisa:window-mode", mode),
  chooseWorkspace: () => ipcRenderer.invoke("lisa:choose-workspace"),
  onVoiceAction: (listener) => {
    const handler = (_event, action) => listener(action);
    ipcRenderer.on("lisa:voice-action", handler);
    return () => ipcRenderer.removeListener("lisa:voice-action", handler);
  },
  onAssistantDelta: (listener) => {
    const handler = (_event, update) => listener(update);
    ipcRenderer.on("lisa:assistant-delta", handler);
    return () => ipcRenderer.removeListener("lisa:assistant-delta", handler);
  },
  onVoiceState: (listener) => {
    const handler = (_event, state) => listener(state);
    ipcRenderer.on("lisa:voice-state", handler);
    return () => ipcRenderer.removeListener("lisa:voice-state", handler);
  },
  onGeminiEvent: (listener) => {
    const handler = (_event, update) => listener(update);
    ipcRenderer.on("lisa:gemini-event", handler);
    return () => ipcRenderer.removeListener("lisa:gemini-event", handler);
  },
  onScreenObservationStatus: (listener) => {
    const handler = (_event, status) => listener(status);
    ipcRenderer.on("lisa:screen-observation-status", handler);
    return () => ipcRenderer.removeListener("lisa:screen-observation-status", handler);
  },
  onScreenSharingPreview: (listener) => {
    const handler = (_event, preview) => listener(preview);
    ipcRenderer.on("lisa:screen-sharing-preview", handler);
    return () => ipcRenderer.removeListener("lisa:screen-sharing-preview", handler);
  },
  onAttachmentStatus: (listener) => {
    const handler = (_event, status) => listener(status);
    ipcRenderer.on("lisa:attachment-status", handler);
    return () => ipcRenderer.removeListener("lisa:attachment-status", handler);
  },
  onScreenGuidanceContext: (listener) => {
    const handler = (_event, context) => listener(context);
    ipcRenderer.on("lisa:screen-guidance-context", handler);
    return () => ipcRenderer.removeListener("lisa:screen-guidance-context", handler);
  },
  onTaskEvent: (listener) => {
    const handler = (_event, task) => listener(task);
    ipcRenderer.on("lisa:task-event", handler);
    return () => ipcRenderer.removeListener("lisa:task-event", handler);
  },
});
