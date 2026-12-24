"use strict";

function validatePath(raw, label = "path") {
  if (typeof raw !== "string" || !raw.trim() || raw.length > 1000 || raw.includes("\0")) {
    throw new Error(`Invalid ${label}.`);
  }
  return raw.trim();
}

function validateQuery(raw = "") {
  if (typeof raw !== "string" || raw.length > 400) {
    throw new Error("Invalid document search query.");
  }
  return raw;
}

function validateId(raw, label = "document identifier") {
  if (typeof raw !== "string" || !raw.trim() || raw.length > 120) {
    throw new Error(`Invalid ${label}.`);
  }
  return raw.trim();
}

function registerDocIntelIPC({ ipcMain, checkTrustedWindow, sendAssistantRequest }) {
  ipcMain.handle("lisa:doc-roots-list", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docRootsList: true });
  });
  ipcMain.handle("lisa:doc-root-add", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object") throw new Error("Invalid root payload.");
    return sendAssistantRequest({
      docRootAdd: {
        path: validatePath(payload.path, "directory path"),
        label: typeof payload.label === "string" ? payload.label.slice(0, 80) : "",
        writeAllowed: Boolean(payload.writeAllowed),
      },
    });
  });
  ipcMain.handle("lisa:doc-root-remove", async (event, id) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docRootRemove: validateId(id, "root identifier") });
  });
  ipcMain.handle("lisa:doc-index-run", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docIndexRun: true });
  });
  ipcMain.handle("lisa:doc-index-status", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docIndexStatus: true });
  });
  ipcMain.handle("lisa:doc-index-clear", async (event, confirmed = false) => {
    checkTrustedWindow(event);
    if (confirmed !== true) throw new Error("Explicit confirmation is required to clear the document index.");
    return sendAssistantRequest({ docIndexClear: true });
  });
  ipcMain.handle("lisa:doc-search", async (event, filter = {}) => {
    checkTrustedWindow(event);
    if (!filter || typeof filter !== "object") throw new Error("Invalid search filter.");
    return sendAssistantRequest({
      docSearch: {
        query: validateQuery(filter.query || ""),
        ext: typeof filter.ext === "string" ? filter.ext.slice(0, 16) : "",
        fileType: typeof filter.fileType === "string" ? filter.fileType.slice(0, 32) : "",
        modifiedAfter: typeof filter.modifiedAfter === "string" ? filter.modifiedAfter.slice(0, 40) : "",
        limit: Math.max(1, Math.min(50, Math.floor(Number(filter.limit) || 20))),
        offset: Math.max(0, Math.floor(Number(filter.offset) || 0)),
      },
    });
  });
  ipcMain.handle("lisa:doc-recent", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docRecent: true });
  });
  ipcMain.handle("lisa:doc-preview", async (event, rawPath) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docPreview: validatePath(rawPath, "document path") });
  });
  ipcMain.handle("lisa:doc-ask", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object" || typeof payload.question !== "string" || !payload.question.trim() || payload.question.length > 1000) {
      throw new Error("Invalid document question.");
    }
    const docIds = Array.isArray(payload.docIds) ? payload.docIds.filter((id) => typeof id === "string" && id.length <= 120).slice(0, 20) : [];
    return sendAssistantRequest({ docAsk: { question: payload.question.trim(), docIds } });
  });
  ipcMain.handle("lisa:doc-spreadsheet-analyze", async (event, rawPath) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docSpreadsheetAnalyze: validatePath(rawPath, "spreadsheet path") });
  });
  ipcMain.handle("lisa:doc-repo-inspect", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object") throw new Error("Invalid repository request.");
    return sendAssistantRequest({
      docRepoInspect: {
        path: validatePath(payload.path, "repository path"),
        symbol: typeof payload.symbol === "string" ? payload.symbol.slice(0, 80) : "",
      },
    });
  });
  ipcMain.handle("lisa:doc-duplicates", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docDuplicates: true });
  });
  ipcMain.handle("lisa:doc-storage-analyze", async (event, rawPath) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docStorageAnalyze: validatePath(rawPath, "directory path") });
  });
  ipcMain.handle("lisa:doc-file-remove", async (event, id) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docFileRemove: validateId(id) });
  });
  ipcMain.handle("lisa:backend-health", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ healthCheck: true });
  });
  ipcMain.handle("lisa:doc-drives", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docDrivesList: true });
  });
  ipcMain.handle("lisa:doc-index-pause", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docIndexPause: true });
  });
  ipcMain.handle("lisa:doc-index-resume", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docIndexResume: true });
  });
  ipcMain.handle("lisa:doc-index-cancel", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docIndexCancel: true });
  });
  ipcMain.handle("lisa:doc-index-control", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docIndexControl: true });
  });
  ipcMain.handle("lisa:doc-favorite-set", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object") throw new Error("Invalid favorite payload.");
    return sendAssistantRequest({ docSetFavorite: { docId: validateId(payload.docId), favorite: Boolean(payload.favorite) } });
  });
  ipcMain.handle("lisa:doc-favorites", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docFavoritesList: true });
  });
  ipcMain.handle("lisa:doc-progress-set", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object") throw new Error("Invalid reading progress payload.");
    return sendAssistantRequest({
      docSetProgress: {
        docId: validateId(payload.docId),
        page: Math.max(0, Math.floor(Number(payload.page) || 0)),
        scrollPct: Math.max(0, Math.min(100, Math.floor(Number(payload.scrollPct) || 0))),
        note: typeof payload.note === "string" ? payload.note.slice(0, 240) : "",
      },
    });
  });
  ipcMain.handle("lisa:doc-activity", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docActivityList: true });
  });
  ipcMain.handle("lisa:doc-render-page", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object") throw new Error("Invalid page render payload.");
    return sendAssistantRequest({
      docRenderPage: {
        path: validatePath(payload.path, "PDF path"),
        page: Math.max(1, Math.floor(Number(payload.page) || 1)),
        maxWidth: Math.max(320, Math.min(1800, Math.floor(Number(payload.maxWidth) || 960))),
      },
    });
  });
  ipcMain.handle("lisa:doc-ocr-report", async (event, rawPath) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docOCRReport: validatePath(rawPath, "document path") });
  });
  ipcMain.handle("lisa:doc-vision-cap", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docVisionCap: true });
  });
  ipcMain.handle("lisa:doc-copy", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object") throw new Error("Invalid copy payload.");
    return sendAssistantRequest({
      docCopy: {
        source: validatePath(payload.source, "source path"),
        destination: validatePath(payload.destination, "destination path"),
        confirmed: payload.confirmed === true,
      },
    });
  });
  ipcMain.handle("lisa:doc-move", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object") throw new Error("Invalid move payload.");
    if (payload.confirmed !== true) throw new Error("Explicit confirmation is required to move files.");
    return sendAssistantRequest({
      docMove: {
        source: validatePath(payload.source, "source path"),
        destination: validatePath(payload.destination, "destination path"),
        confirmed: true,
      },
    });
  });
  ipcMain.handle("lisa:doc-rename", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object") throw new Error("Invalid rename payload.");
    if (payload.confirmed !== true) throw new Error("Explicit confirmation is required to rename files.");
    if (typeof payload.newName !== "string" || !payload.newName.trim() || payload.newName.length > 200) throw new Error("Invalid target filename.");
    return sendAssistantRequest({
      docRename: {
        source: validatePath(payload.source, "source path"),
        newName: payload.newName.trim(),
        confirmed: true,
      },
    });
  });
  ipcMain.handle("lisa:doc-mkdir", async (event, rawPath) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docMkdir: validatePath(rawPath, "folder path") });
  });
  ipcMain.handle("lisa:doc-open", async (event, rawPath) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docOpen: validatePath(rawPath, "file path") });
  });
  ipcMain.handle("lisa:doc-reveal", async (event, rawPath) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docReveal: validatePath(rawPath, "file path") });
  });
  ipcMain.handle("lisa:doc-organize", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object") throw new Error("Invalid organize payload.");
    const apply = payload.apply === true;
    const confirmed = payload.confirmed === true;
    if (apply && !confirmed) throw new Error("Explicit confirmation is required to organize files.");
    return sendAssistantRequest({
      docOrganize: {
        path: validatePath(payload.path, "directory path"),
        apply,
        confirmed,
      },
    });
  });
  ipcMain.handle("lisa:doc-unused-large", async (event, rawPath) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docUnusedLarge: validatePath(rawPath, "directory path") });
  });
  ipcMain.handle("lisa:doc-compare", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object") throw new Error("Invalid compare payload.");
    return sendAssistantRequest({
      docCompare: {
        first: validatePath(payload.first, "first document path"),
        second: validatePath(payload.second, "second document path"),
      },
    });
  });
  ipcMain.handle("lisa:doc-create", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object" || typeof payload.content !== "string") throw new Error("Invalid document creation payload.");
    return sendAssistantRequest({
      docCreate: {
        path: validatePath(payload.path, "document path"),
        format: typeof payload.format === "string" ? payload.format.slice(0, 12) : "",
        title: typeof payload.title === "string" ? payload.title.slice(0, 200) : "",
        content: payload.content.slice(0, 200000),
        overwriteConfirmed: payload.overwriteConfirmed === true,
      },
    });
  });
  ipcMain.handle("lisa:doc-preview-edit", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object" || typeof payload.content !== "string") throw new Error("Invalid edit preview payload.");
    return sendAssistantRequest({
      docPreviewEdit: {
        path: validatePath(payload.path, "document path"),
        content: payload.content.slice(0, 200000),
      },
    });
  });
  ipcMain.handle("lisa:doc-revisions", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docRevisionsList: true });
  });
  ipcMain.handle("lisa:doc-chat-send", async (event, payload) => {
    checkTrustedWindow(event);
    if (!payload || typeof payload !== "object" || typeof payload.question !== "string" || !payload.question.trim() || payload.question.length > 1000) {
      throw new Error("Invalid document chat question.");
    }
    const docIds = Array.isArray(payload.docIds) ? payload.docIds.filter((id) => typeof id === "string" && id.length <= 120).slice(0, 20) : [];
    return sendAssistantRequest({
      docChatSend: {
        threadId: typeof payload.threadId === "string" ? payload.threadId.slice(0, 120) : "",
        docIds,
        question: payload.question.trim(),
      },
    });
  });
  ipcMain.handle("lisa:doc-chat-threads", async (event) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docChatThreads: true });
  });
  ipcMain.handle("lisa:doc-chat-messages", async (event, threadId) => {
    checkTrustedWindow(event);
    return sendAssistantRequest({ docChatMessages: validateId(threadId, "thread identifier") });
  });
}

module.exports = { registerDocIntelIPC, validatePath, validateQuery, validateId };
