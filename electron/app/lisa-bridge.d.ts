export {};

declare global {
  type AgentDashboardStep = {
    id: string;
    agent?: string;
    tool?: string;
    summary?: string;
    dependsOn?: string[];
  };

  type AgentTaskStepEvidence = {
    verification?: string;
    verificationDetails?: { method?: string; summary?: string };
    errorCode?: string;
    durationMs?: number;
  };

  type AgentTask = {
    id: string;
    summary?: string;
    status?: string;
    route?: string;
    errorCode?: string;
    plan?: { goal?: string; steps?: AgentDashboardStep[] } | AgentDashboardStep[] | null;
    steps?: Array<{
      id?: string;
      tool?: string;
      name?: string;
      status?: string;
      evidence?: AgentTaskStepEvidence;
    }>;
  };

  type AgentApproval = {
    id: string;
    summary?: string;
    state: string;
  };

  type AgentToolHealth = {
    name: string;
    healthy: boolean;
    lastErrorCode?: string;
    calls?: number;
  };

  type AgentDashboardResponse = {
    data?: { tasks?: AgentTask[]; approvals?: AgentApproval[]; tools?: AgentToolHealth[] };
    error?: string;
    output?: string;
  };

  type MemoryNodeRecord = {
    id: string;
    name: string;
    description: string;
    category: string;
    properties?: Record<string, unknown>;
    confidence: number;
    importance: number;
    createdAt: string;
    updatedAt: string;
    sourceRef?: string;
    status?: string;
    supersededBy?: string;
    accessCount?: number;
    lastAccessedAt?: string;
    version?: number;
    sensitive?: boolean;
    outdated?: boolean;
    sourceConversation?: string;
  };

  type MemoryEdgeRecord = {
    id: string;
    source: string;
    target: string;
    relationship: string;
    bidirectional: boolean;
    confidence: number;
    evidenceRef?: string;
    createdAt?: string;
  };

  type MemoryGraphData = {
    nodes: MemoryNodeRecord[];
    edges: MemoryEdgeRecord[];
  };

  type MemorySettingsData = {
    automatic: boolean;
    requireApprovalSensitive: boolean;
    maxContextChars: number;
    staleDays: number;
  };

  type MemoryPendingRecord = {
    id: string;
    kind: string;
    node?: MemoryNodeRecord;
    existingNodeId?: string;
    existingNode?: MemoryNodeRecord;
    reason: string;
    sensitivity?: string;
    sourceConversation?: string;
    conflictId?: string;
    createdAt: string;
  };

  type MemoryConflictRecord = {
    id: string;
    nodeId: string;
    existingValue: string;
    proposedValue: string;
    proposed?: MemoryNodeRecord;
    reason: string;
    status: string;
    createdAt: string;
    resolvedAt?: string;
  };

  type MemoryHistoryRecord = {
    id: string;
    nodeId: string;
    operation: string;
    snapshot?: MemoryNodeRecord;
    createdAt: string;
  };

  type MemoryObservationRecord = {
    id: string;
    nodeId: string;
    content: string;
    confidence: number;
    sourceId?: string;
    createdAt: string;
  };

  type MemorySourceRecord = {
    id: string;
    kind: string;
    reference: string;
    summary: string;
    createdAt: string;
  };

  type MemoryNodeDetailsData = {
    node: MemoryNodeRecord;
    history: MemoryHistoryRecord[];
    observations: MemoryObservationRecord[];
    sources: MemorySourceRecord[];
    conflicts: MemoryConflictRecord[];
    related: MemoryGraphData;
  };

  type MemoryDashboardData = {
    graph: MemoryGraphData;
    stats: {
      totalNodes: number;
      totalEdges: number;
      pendingApprovals: number;
      openConflicts: number;
      outdatedCount: number;
      sensitiveCount: number;
      categoryCounts: Record<string, number>;
    };
    settings: MemorySettingsData;
    pending: MemoryPendingRecord[];
    conflicts: MemoryConflictRecord[];
    recentUpdates: MemoryNodeRecord[];
    frequentlyAccessed: MemoryNodeRecord[];
    categories: string[];
  };

  type MemoryEpisodeRecord = {
    id: string;
    kind: string;
    title: string;
    summary: string;
    occurredAt: string;
    sourceRef?: string;
    nodeIds?: string[];
  };

  type MemoryRoutineRecord = {
    id: string;
    name: string;
    triggerPattern: string;
    actions: string[];
    frequency: string;
    confidence: number;
    observationCount: number;
    confirmed: boolean;
    enabled: boolean;
    lastSeenAt: string;
  };

  type MemorySuggestionRecord = {
    id: string;
    kind: string;
    title: string;
    reason: string;
    memoryRefs: string[];
    confidence: number;
    priority: string;
    suggestedAction: string;
    requiresApproval: boolean;
    status: string;
    createdAt: string;
    expiresAt: string;
  };

  type MemoryConsolidationRunRecord = {
    id: string;
    status: string;
    duplicatesFound: number;
    linksSuggested: number;
    outdatedFound: number;
    episodesGrouped: number;
    summary: string;
    durationMs: number;
    createdAt: string;
  };

  type ProactiveSettingsData = {
    globalEnabled: boolean;
    consolidationEnabled: boolean;
    consolidationIntervalMinutes: number;
    proactiveEnabled: boolean;
    briefingEnabled: boolean;
    briefingTime: string;
    briefingFrequency: "daily" | "weekdays" | "weekly";
    lastBriefingDate?: string;
  };

  type DailyBriefingData = {
    generatedAt: string;
    summary: string;
    upcomingReminders: Array<{ id: string; message: string; dueAt: string }>;
    pendingTasks: Array<{ id: string; summary: string; status: string }>;
    recentEpisodes: MemoryEpisodeRecord[];
    unresolvedConflicts: number;
    openSuggestions: MemorySuggestionRecord[];
    recentUpdates: MemoryNodeRecord[];
  };

  type MemoryExplanationRecord = {
    node: MemoryNodeRecord;
    totalScore: number;
    keywordScore: number;
    tokenScore: number;
    semanticScore: number;
    graphBoost: number;
    recencyScore: number;
    confidence: number;
    importance: number;
    outdatedPenalty: number;
    sourceRefs?: string[];
    reasons: string[];
  };

  type UserProfileData = {
    id: string;
    fullName: string;
    preferredName: string;
    education: string;
    background: string;
    interests: string;
    preferredLanguage: string;
    responseLength: string;
    expertiseLevel: string;
    codingLanguages: string;
    devTools: string;
    operatingSystem: string;
    communicationStyle: string;
    learningPreferences: string;
    personalizationEnabled: boolean;
  };

  type ProjectCheckpointData = {
    id: string;
    projectName: string;
    description: string;
    repoRef: string;
    techStack: string;
    architectureDecisions: string;
    currentPhase: string;
    lastCompletedTask: string;
    activeTask: string;
    pendingTasks: string[];
    knownErrors: string[];
    previousSolutions: string[];
    fileRefs: string[];
    nextAction: string;
    lastActivityAt: string;
  };

  type ConversationSummaryData = {
    id: string;
    sessionId: string;
    projectName: string;
    summary: string;
    facts: string[];
    decisions: string[];
    pending: string[];
    openQuestions: string[];
    goals: string[];
    corrections: string[];
    updatedAt: string;
  };

  type MemoryDiagnosticsData = {
    activeProfileId: string;
    activeSessionId: string;
    activeProject: string;
    temporaryMode: boolean;
    embeddingModel: string;
    embeddingCount: number;
    totalNodes: number;
    totalEdges: number;
    totalEpisodes: number;
    totalCheckpoints: number;
    totalSummaries: number;
    totalRoutines: number;
    pendingApprovals: number;
    openConflicts: number;
    disabledCategories: string[];
  };

  interface Window {
    lisa: {
      getAgentDashboard: () => Promise<AgentDashboardResponse>;
      getMemoryGraph: (query?: string) => Promise<{ data?: MemoryGraphData; error?: string }>;
      getMemoryDashboard: (query?: string) => Promise<{ data?: MemoryDashboardData; error?: string }>;
      getMemoryNodeDetails: (id: string) => Promise<{ data?: MemoryNodeDetailsData; error?: string }>;
      saveMemoryNode: (node: Record<string, unknown>) => Promise<{ data?: MemoryNodeRecord; error?: string }>;
      saveMemoryEdge: (edge: Record<string, unknown>) => Promise<{ data?: MemoryEdgeRecord; error?: string }>;
      updateMemoryEdge: (edge: Record<string, unknown>) => Promise<{ data?: MemoryEdgeRecord; error?: string }>;
      deleteMemoryEdge: (id: string) => Promise<{ output?: string; error?: string }>;
      deleteMemoryNode: (id: string) => Promise<{ output?: string; error?: string }>;
      deleteAllMemories: (confirmed?: boolean) => Promise<{ output?: string; error?: string }>;
      getRelatedMemories: (id: string) => Promise<{ data?: MemoryGraphData; error?: string }>;
      getMemorySettings: () => Promise<{ data?: MemorySettingsData; error?: string }>;
      updateMemorySettings: (settings: MemorySettingsData) => Promise<{ data?: MemorySettingsData; error?: string }>;
      getPendingMemories: () => Promise<{ data?: MemoryPendingRecord[]; error?: string }>;
      approvePendingMemory: (id: string) => Promise<{ data?: MemoryNodeRecord; error?: string }>;
      rejectPendingMemory: (id: string) => Promise<{ output?: string; error?: string }>;
      getMemoryConflicts: () => Promise<{ data?: MemoryConflictRecord[]; error?: string }>;
      resolveMemoryConflict: (id: string, resolution: "keep_existing" | "replace" | "merge") => Promise<{ data?: MemoryNodeRecord; error?: string }>;
      getMemoryEpisodes: (options?: { kind?: string; query?: string }) => Promise<{ data?: MemoryEpisodeRecord[]; error?: string }>;
      saveMemoryEpisode: (ep: Record<string, unknown>) => Promise<{ data?: MemoryEpisodeRecord; error?: string }>;
      deleteMemoryEpisode: (id: string) => Promise<{ output?: string; error?: string }>;
      getMemoryRoutines: () => Promise<{ data?: MemoryRoutineRecord[]; error?: string }>;
      setMemoryRoutineState: (id: string, confirmed: boolean, enabled: boolean) => Promise<{ data?: MemoryRoutineRecord; error?: string }>;
      deleteMemoryRoutine: (id: string) => Promise<{ output?: string; error?: string }>;
      getMemorySuggestions: () => Promise<{ data?: MemorySuggestionRecord[]; error?: string }>;
      resolveMemorySuggestion: (id: string, action: "accept" | "dismiss" | "snooze", snoozeMinutes?: number) => Promise<{ data?: MemorySuggestionRecord; error?: string }>;
      getDailyBriefing: () => Promise<{ data?: DailyBriefingData; error?: string }>;
      runMemoryConsolidation: () => Promise<{ data?: MemoryConsolidationRunRecord; error?: string }>;
      getConsolidationRuns: () => Promise<{ data?: MemoryConsolidationRunRecord[]; error?: string }>;
      getProactiveSettings: () => Promise<{ data?: ProactiveSettingsData; error?: string }>;
      updateProactiveSettings: (settings: ProactiveSettingsData) => Promise<{ data?: ProactiveSettingsData; error?: string }>;
      explainMemorySearch: (query: string) => Promise<{ data?: MemoryExplanationRecord[]; error?: string }>;
      exportMemoryBackup: (passphrase: string) => Promise<{ data?: Record<string, unknown>; error?: string }>;
      restoreMemoryBackup: (payload: { backup: Record<string, unknown>; passphrase: string; replace?: boolean; confirmed?: boolean }) => Promise<{ data?: Record<string, number>; error?: string }>;
      getUserProfile: () => Promise<{ data?: UserProfileData; error?: string }>;
      updateUserProfile: (profile: UserProfileData) => Promise<{ data?: UserProfileData; error?: string }>;
      getProjectCheckpoints: () => Promise<{ data?: ProjectCheckpointData[]; error?: string }>;
      saveProjectCheckpoint: (cp: Record<string, unknown>) => Promise<{ data?: ProjectCheckpointData; error?: string }>;
      deleteProjectCheckpoint: (id: string) => Promise<{ output?: string; error?: string }>;
      getConversationSummaries: () => Promise<{ data?: ConversationSummaryData[]; error?: string }>;
      deleteConversationSummary: (id: string) => Promise<{ output?: string; error?: string }>;
      getMemoryCategoryControls: () => Promise<{ data?: Record<string, boolean>; error?: string }>;
      setMemoryCategoryEnabled: (category: string, enabled: boolean) => Promise<{ data?: Record<string, boolean>; error?: string }>;
      setTemporaryConversation: (enabled: boolean) => Promise<{ data?: { temporaryMode: boolean }; error?: string }>;
      getMemoryDiagnostics: () => Promise<{ data?: MemoryDiagnosticsData; error?: string }>;
      getStartupGreeting: () => Promise<{ output?: string; error?: string }>;
      continuePreviousWork: (projectName?: string) => Promise<{ output?: string; data?: ProjectCheckpointData; error?: string }>;
      getDocRoots: () => Promise<{ data?: Array<{ id: string; path: string; label: string; writeAllowed: boolean; enabled: boolean }>; error?: string }>;
      addDocRoot: (payload: { path: string; label?: string; writeAllowed?: boolean }) => Promise<{ data?: { id: string; path: string; label: string }; error?: string }>;
      removeDocRoot: (id: string) => Promise<{ output?: string; error?: string }>;
      runDocIndex: () => Promise<{ data?: { scanned: number; indexed: number; skipped: number; removed: number; failed: number; elapsedMs: number }; error?: string }>;
      getDocIndexStatus: () => Promise<{ data?: { rootCount: number; indexedFiles: number; totalChunks: number; embeddedChunks: number; totalBytes: number; failedFiles: number; byType: Record<string, number>; embeddingModel?: string }; error?: string }>;
      clearDocIndex: (confirmed?: boolean) => Promise<{ output?: string; error?: string }>;
      searchDocuments: (filter: { query?: string; ext?: string; fileType?: string; limit?: number; offset?: number }) => Promise<{ data?: Array<{ documentId: string; canonicalPath: string; filename: string; ext: string; fileType: string; sizeBytes: number; page?: number; sheet?: string; lineRef?: string; snippet: string; score: number; reasons: string[]; ocrApplied?: boolean }>; error?: string }>;
      getRecentDocuments: () => Promise<{ data?: Array<{ id: string; canonicalPath: string; filename: string; fileType: string; sizeBytes: number; pageCount: number; ocrApplied: boolean }>; error?: string }>;
      previewDocument: (rawPath: string) => Promise<{ data?: { name: string; format: string; pageCount?: number; extractedText: string; tables?: Array<{ name?: string; rows: Array<Array<{ value: string; formula?: string }>> }>; warnings?: string[] }; error?: string }>;
      askDocuments: (question: string, docIds?: string[]) => Promise<{ output?: string; data?: { answer: string; citations: Array<{ filename: string; page?: number; sheet?: string; lineRef?: string; snippet: string }> }; error?: string }>;
      analyzeSpreadsheet: (rawPath: string) => Promise<{ data?: { filename: string; summary: string; sheets: Array<{ name: string; rowCount: number; columnCount: number; duplicateRows: number; columns: Array<{ name: string; numericCount: number; missingCount: number; sum: number; average: number; min: number; max: number; formulaCount: number }> }> }; error?: string }>;
      inspectRepository: (rawPath: string, symbol?: string) => Promise<{ data?: { rootPath: string; fileCount: number; configs: string[]; symbols: string[]; gitStatus?: string; gitLog?: string }; error?: string }>;
      findDuplicateFiles: () => Promise<{ data?: Array<{ contentHash: string; sizeBytes: number; paths: string[] }>; error?: string }>;
      analyzeStorage: (rawPath: string) => Promise<{ data?: { rootPath: string; totalBytes: number; fileCount: number; byType: Record<string, number>; largeFiles: Array<{ filename: string; sizeBytes: number; canonicalPath: string }> }; error?: string }>;
      removeIndexedDoc: (id: string) => Promise<{ output?: string; error?: string }>;
      getBackendHealth: () => Promise<{ data?: { buildVersion: string; schemaVersion: number; requiredSchemaVersion: number; migrationsOk: boolean; migrationError?: string; pid: number; executablePath: string; dbPath: string; isTempGoBuild: boolean; heapAllocMb: number; sysMb: number; capabilities: string[] }; error?: string }>;
      getAvailableDrives: () => Promise<{ data?: Array<{ path: string; label?: string; ready: boolean; totalGb?: number; freeGb?: number }>; error?: string }>;
      pauseDocIndex: () => Promise<{ data?: { state: string; scanned: number; indexed: number; failed: number }; error?: string }>;
      resumeDocIndex: () => Promise<{ data?: { state: string; scanned: number; indexed: number; failed: number }; error?: string }>;
      cancelDocIndex: () => Promise<{ data?: { state: string; scanned: number; indexed: number; failed: number }; error?: string }>;
      getDocIndexControl: () => Promise<{ data?: { state: string; currentFile?: string; scanned: number; indexed: number; failed: number; lastSource?: string }; error?: string }>;
      setDocFavorite: (docId: string, favorite: boolean) => Promise<{ output?: string; error?: string }>;
      getFavoriteDocs: () => Promise<{ data?: Array<{ id: string; canonicalPath: string; filename: string; fileType: string; sizeBytes: number; pageCount: number; lastPage: number; lastScrollPct: number; readingProgress?: string }>; error?: string }>;
      setDocProgress: (payload: { docId: string; page: number; scrollPct: number; note?: string }) => Promise<{ output?: string; error?: string }>;
      getDocActivity: () => Promise<{ data?: Array<{ id: string; documentId: string; filename: string; action: string; summary?: string; occurredAt: string }>; error?: string }>;
      renderPDFPage: (payload: { path: string; page: number; maxWidth?: number }) => Promise<{ data?: { page: number; pageCount: number; width: number; height: number; mediaType: string; dataBase64: string }; error?: string }>;
      getDocOCRReport: (rawPath: string) => Promise<{ data?: { filename: string; pageCount: number; scannedPages: number[]; ocrApplied: boolean; visualModelUsed: boolean; pages: Array<{ number: number; text: string; ocrApplied: boolean; scanned: boolean }>; detectedTables?: string[][]; notice: string }; error?: string }>;
      getLocalVisionCapability: () => Promise<{ data?: { available: boolean; models: string[]; vramBudgetMb: number; notice: string }; error?: string }>;
      copyDocFile: (payload: { source: string; destination: string; confirmed?: boolean }) => Promise<{ data?: { action: string; destination?: string; message: string }; error?: string }>;
      moveDocFile: (payload: { source: string; destination: string; confirmed: boolean }) => Promise<{ data?: { action: string; destination?: string; message: string }; error?: string }>;
      renameDocFile: (payload: { source: string; newName: string; confirmed: boolean }) => Promise<{ data?: { action: string; destination?: string; message: string }; error?: string }>;
      createDocFolder: (rawPath: string) => Promise<{ data?: { action: string; destination?: string; message: string }; error?: string }>;
      openDocFile: (rawPath: string) => Promise<{ data?: { action: string; message: string }; error?: string }>;
      revealDocFile: (rawPath: string) => Promise<{ data?: { action: string; message: string }; error?: string }>;
      organizeDocFolder: (payload: { path: string; apply?: boolean; confirmed?: boolean }) => Promise<{ data?: { dryRun?: boolean; planned?: number; applied?: number; items?: Array<{ from: string; to: string; category: string }>; message: string }; error?: string }>;
      findUnusedLargeFiles: (rawPath: string) => Promise<{ data?: { largeFiles: Array<{ filename: string; sizeBytes: number; canonicalPath: string }>; unusedFiles: Array<{ filename: string; sizeBytes: number; canonicalPath: string; modifiedAt: string }> }; error?: string }>;
      compareDocuments: (first: string, second: string) => Promise<{ data?: { firstName: string; secondName: string; addedLines: string[]; removedLines: string[]; summary: string }; error?: string }>;
      createDocumentFile: (payload: { path: string; format: string; title: string; content: string; overwriteConfirmed?: boolean }) => Promise<{ data?: { action: string; destination?: string; message: string }; error?: string }>;
      previewDocumentEdit: (rawPath: string, content: string) => Promise<{ data?: { addedLines: string[]; removedLines: string[]; summary: string }; error?: string }>;
      getDocRevisions: () => Promise<{ data?: Array<{ id: string; sourcePath: string; outputPath: string; action: string; diffSummary: string; createdAt: string }>; error?: string }>;
      sendDocChat: (payload: { threadId?: string; docIds?: string[]; question: string }) => Promise<{ data?: { thread: { id: string; title: string; docIds: string[] }; message: { id: string; role: string; content: string; citations?: Array<{ filename: string; page?: number; snippet: string }> } }; error?: string }>;
      getDocChatThreads: () => Promise<{ data?: Array<{ id: string; title: string; docIds: string[]; updatedAt: string }>; error?: string }>;
      getDocChatMessages: (threadId: string) => Promise<{ data?: Array<{ id: string; role: string; content: string; citations?: Array<{ filename: string; page?: number; snippet: string }>; createdAt: string }>; error?: string }>;
      onBackendHealth?: (listener: (health: { buildVersion?: string; schemaVersion?: number; compatible?: boolean; warning?: string }) => void) => () => void;
      cancelAgentTask: (taskId: string) => Promise<AgentDashboardResponse>;
      onTaskEvent?: (listener: (task: { id: string; status: string }) => void) => () => void;
    };
  }
}
