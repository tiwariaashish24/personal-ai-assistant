"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";

type DocTab = "search" | "recent" | "folders" | "preview" | "ops" | "analysis" | "storage";

function errText(err: unknown): string {
  return err instanceof Error ? err.message : "Document operation failed.";
}

function fmtBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export default function DocumentIntelligenceDashboard() {
  const [tab, setTab] = useState<DocTab>("search");
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");
  const [health, setHealth] = useState<{ buildVersion?: string; schemaVersion?: number; requiredSchemaVersion?: number; migrationsOk?: boolean; isTempGoBuild?: boolean; heapAllocMb?: number; warning?: string; compatible?: boolean } | null>(null);
  const [idxCtrl, setIdxCtrl] = useState<{ state: string; scanned: number; indexed: number; failed: number; lastSource?: string } | null>(null);
  const [indexStatus, setIndexStatus] = useState<{ rootCount: number; indexedFiles: number; totalChunks: number; embeddedChunks: number; totalBytes: number; failedFiles: number; embeddingModel?: string } | null>(null);
  const [roots, setRoots] = useState<Array<{ id: string; path: string; label: string; writeAllowed: boolean; enabled: boolean }>>([]);
  const [drives, setDrives] = useState<Array<{ path: string; label?: string; freeGb?: number; totalGb?: number }>>([]);
  const [query, setQuery] = useState("");
  const [fileType, setFileType] = useState("all");
  const [hits, setHits] = useState<Array<{ documentId: string; canonicalPath: string; filename: string; ext: string; fileType: string; sizeBytes: number; page?: number; sheet?: string; lineRef?: string; snippet: string; score: number; reasons: string[]; ocrApplied?: boolean }>>([]);
  const [recent, setRecent] = useState<Array<{ id: string; canonicalPath: string; filename: string; fileType: string; sizeBytes: number; pageCount: number; ocrApplied: boolean }>>([]);
  const [favorites, setFavorites] = useState<Array<{ id: string; canonicalPath: string; filename: string; lastPage: number; lastScrollPct: number }>>([]);
  const [activity, setActivity] = useState<Array<{ id: string; filename: string; action: string; summary?: string; occurredAt: string }>>([]);
  const [rootPath, setRootPath] = useState("");
  const [rootLabel, setRootLabel] = useState("");
  const [rootWrite, setRootWrite] = useState(false);
  const [previewPath, setPreviewPath] = useState("");
  const [previewDoc, setPreviewDoc] = useState<{ name: string; format: string; pageCount?: number; extractedText: string; tables?: Array<{ name?: string; rows: Array<Array<{ value: string; formula?: string }>> }>; warnings?: string[] } | null>(null);
  const [pdfPage, setPdfPage] = useState(1);
  const [pdfImage, setPdfImage] = useState<{ page: number; pageCount: number; dataBase64: string } | null>(null);
  const [ocrInfo, setOcrInfo] = useState<{ scannedPages: number[]; ocrApplied: boolean; notice: string; pages: Array<{ number: number; text: string; ocrApplied: boolean }> } | null>(null);
  const [question, setQuestion] = useState("");
  const [answer, setAnswer] = useState("");
  const [chatThreadId, setChatThreadId] = useState("");
  const [chatThreads, setChatThreads] = useState<Array<{ id: string; title: string; docIds: string[]; updatedAt: string }>>([]);
  const [chatMessages, setChatMessages] = useState<Array<{ id: string; role: string; content: string; citations?: Array<{ filename: string; page?: number }> }>>([]);
  const [selectedDocIds, setSelectedDocIds] = useState<string[]>([]);
  const [opSrc, setOpSrc] = useState("");
  const [opDst, setOpDst] = useState("");
  const [opConfirm, setOpConfirm] = useState(false);
  const [opResult, setOpResult] = useState("");
  const [createPath, setCreatePath] = useState("");
  const [createFormat, setCreateFormat] = useState("md");
  const [createTitle, setCreateTitle] = useState("");
  const [createContent, setCreateContent] = useState("");
  const [compareA, setCompareA] = useState("");
  const [compareB, setCompareB] = useState("");
  const [compareResult, setCompareResult] = useState<{ summary: string; addedLines: string[]; removedLines: string[] } | null>(null);
  const [revisions, setRevisions] = useState<Array<{ id: string; action: string; sourcePath: string; outputPath: string; diffSummary: string; createdAt: string }>>([]);
  const [analysisPath, setAnalysisPath] = useState("");
  const [repoSymbol, setRepoSymbol] = useState("");
  const [sheetSummary, setSheetSummary] = useState("");
  const [repoReport, setRepoReport] = useState<{ fileCount: number; configs: string[]; symbols: string[]; gitStatus?: string } | null>(null);
  const [storagePath, setStoragePath] = useState("");
  const [storageReport, setStorageReport] = useState<{ totalBytes: number; fileCount: number; largeFiles: Array<{ filename: string; sizeBytes: number; canonicalPath: string }> } | null>(null);
  const [duplicates, setDuplicates] = useState<Array<{ contentHash: string; sizeBytes: number; paths: string[] }>>([]);
  const [confirmClear, setConfirmClear] = useState(false);

  const refreshMeta = useCallback(async () => {
    try {
      const [sRes, rRes, recRes, hRes, cRes, fRes, aRes, tRes, revRes] = await Promise.all([
        window.lisa.getDocIndexStatus(),
        window.lisa.getDocRoots(),
        window.lisa.getRecentDocuments(),
        window.lisa.getBackendHealth(),
        window.lisa.getDocIndexControl(),
        window.lisa.getFavoriteDocs(),
        window.lisa.getDocActivity(),
        window.lisa.getDocChatThreads(),
        window.lisa.getDocRevisions(),
      ]);
      if (sRes.data) setIndexStatus(sRes.data);
      if (rRes.data) setRoots(rRes.data);
      if (recRes.data) setRecent(recRes.data);
      if (hRes.data) setHealth(hRes.data);
      if (cRes.data) setIdxCtrl(cRes.data);
      if (fRes.data) setFavorites(fRes.data);
      if (aRes.data) setActivity(aRes.data);
      if (tRes.data) setChatThreads(tRes.data);
      if (revRes.data) setRevisions(revRes.data);
    } catch (err) {
      setError(errText(err));
    }
  }, []);

  useEffect(() => {
    void refreshMeta();
    const unsub = window.lisa.onBackendHealth?.((h) => setHealth((prev) => ({ ...prev, ...h })));
    return () => { unsub?.(); };
  }, [refreshMeta]);

  const handleSearch = async (e?: FormEvent) => {
    e?.preventDefault();
    try {
      const res = await window.lisa.searchDocuments({ query, fileType, limit: 20 });
      if (res.error) throw new Error(res.error);
      setHits(res.data ?? []);
      setError("");
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleAddRoot = async (e: FormEvent) => {
    e.preventDefault();
    if (!rootPath.trim()) return;
    try {
      const res = await window.lisa.addDocRoot({ path: rootPath.trim(), label: rootLabel.trim(), writeAllowed: rootWrite });
      if (res.error) throw new Error(res.error);
      setRootPath("");
      setRootLabel("");
      setRootWrite(false);
      setStatus("Approved directory added.");
      await refreshMeta();
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleRunIndex = async () => {
    try {
      setStatus("Indexing approved directories…");
      const res = await window.lisa.runDocIndex();
      if (res.error) throw new Error(res.error);
      const d = res.data;
      setStatus(`Indexed ${d?.indexed ?? 0}, skipped ${d?.skipped ?? 0}, removed ${d?.removed ?? 0}, failed ${d?.failed ?? 0} (${d?.elapsedMs ?? 0} ms).`);
      await refreshMeta();
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleClearIndex = async () => {
    if (!confirmClear) {
      setConfirmClear(true);
      setStatus("Click again to confirm clearing the entire local document index.");
      return;
    }
    try {
      const res = await window.lisa.clearDocIndex(true);
      if (res.error) throw new Error(res.error);
      setConfirmClear(false);
      setHits([]);
      setStatus("Document index cleared.");
      await refreshMeta();
    } catch (err) {
      setError(errText(err));
    }
  };

  const handlePreview = async (rawPath: string, targetPage = 1) => {
    setPreviewPath(rawPath);
    setPdfImage(null);
    setOcrInfo(null);
    setPdfPage(targetPage);
    setTab("preview");
    try {
      const res = await window.lisa.previewDocument(rawPath);
      if (res.error) throw new Error(res.error);
      setPreviewDoc(res.data ?? null);
      if (rawPath.toLowerCase().endsWith(".pdf")) {
        const pg = await window.lisa.renderPDFPage({ path: rawPath, page: targetPage, maxWidth: 900 });
        if (pg.data) setPdfImage(pg.data);
      }
      setError("");
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleLoadOCR = async () => {
    if (!previewPath) return;
    try {
      const res = await window.lisa.getDocOCRReport(previewPath);
      if (res.error) throw new Error(res.error);
      setOcrInfo(res.data ?? null);
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleChatSend = async (e: FormEvent) => {
    e.preventDefault();
    if (!question.trim()) return;
    try {
      const res = await window.lisa.sendDocChat({ threadId: chatThreadId, docIds: selectedDocIds, question });
      if (res.error) throw new Error(res.error);
      if (res.data) {
        setChatThreadId(res.data.thread.id);
        setAnswer(res.data.message.content);
        const mRes = await window.lisa.getDocChatMessages(res.data.thread.id);
        if (mRes.data) setChatMessages(mRes.data);
      }
      setQuestion("");
      await refreshMeta();
    } catch (err) {
      setError(errText(err));
    }
  };

  const toggleDocSelected = (id: string) => {
    setSelectedDocIds((prev) => prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]);
  };

  const handleCreateDoc = async (e: FormEvent) => {
    e.preventDefault();
    try {
      const res = await window.lisa.createDocumentFile({ path: createPath, format: createFormat, title: createTitle, content: createContent, overwriteConfirmed: false });
      if (res.error) throw new Error(res.error);
      setOpResult(res.data?.message || "Document created.");
      await refreshMeta();
    } catch (err) {
      setError(errText(err));
    }
  };

  const healthOK = health && health.migrationsOk !== false && !health.isTempGoBuild && !health.warning;

  return (
    <section className="mg-panel" aria-labelledby="doc-intel-title" style={{ marginTop: 18 }}>
      <header className="mg-header">
        <div>
          <h2 id="doc-intel-title">Documents &amp; Code Intelligence</h2>
          <p className="hint">
            SQLite FTS5 + Nomic embeddings · read-only by default ·{" "}
            {health ? (
              <strong style={{ color: healthOK ? "#6ee7b7" : "#fca5a5" }}>
                Backend v{health.buildVersion || "?"} · DB v{health.schemaVersion ?? "?"} · {health.heapAllocMb ? `${health.heapAllocMb.toFixed(1)} MB` : ""}{health.isTempGoBuild ? " · STALE TEMP BUILD" : healthOK ? " · OK" : " · CHECK"}
              </strong>
            ) : "Checking backend…"}
          </p>
        </div>
        <div className="mg-tabs" role="tablist" aria-label="Document intelligence tabs">
          <button type="button" role="tab" aria-selected={tab === "search"} className={tab === "search" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("search")}>Search</button>
          <button type="button" role="tab" aria-selected={tab === "recent"} className={tab === "recent" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("recent")}>Recent</button>
          <button type="button" role="tab" aria-selected={tab === "folders"} className={tab === "folders" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("folders")}>Folders</button>
          <button type="button" role="tab" aria-selected={tab === "preview"} className={tab === "preview" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("preview")}>Preview &amp; Chat</button>
          <button type="button" role="tab" aria-selected={tab === "ops"} className={tab === "ops" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("ops")}>Ops &amp; Create</button>
          <button type="button" role="tab" aria-selected={tab === "analysis"} className={tab === "analysis" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("analysis")}>Sheets &amp; Code</button>
          <button type="button" role="tab" aria-selected={tab === "storage"} className={tab === "storage" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("storage")}>Storage</button>
        </div>
      </header>

      <div className="mg-stats-row">
        <div className="mg-stat"><strong>{indexStatus?.rootCount ?? 0}</strong><span>Folders</span></div>
        <div className="mg-stat"><strong>{indexStatus?.indexedFiles ?? 0}</strong><span>Files</span></div>
        <div className="mg-stat"><strong>{indexStatus?.totalChunks ?? 0}</strong><span>Chunks</span></div>
        <div className="mg-stat"><strong>{indexStatus?.embeddedChunks ?? 0}</strong><span>Vectors</span></div>
        <div className="mg-stat"><strong>{fmtBytes(indexStatus?.totalBytes ?? 0)}</strong><span>Size</span></div>
        <div className="mg-stat"><strong>{idxCtrl?.state ?? "idle"}</strong><span>Indexer</span></div>
      </div>

      {health?.warning ? <p className="mg-alert is-error" role="alert">{health.warning}</p> : null}
      {error ? <p className="mg-alert is-error" role="alert">{error}</p> : null}
      {status ? <p className="mg-alert is-ok" role="status">{status}</p> : null}
      {opResult ? <p className="mg-alert is-ok" role="status">{opResult}</p> : null}

      {tab === "search" ? (
        <div className="mg-card">
          <form className="mg-search" onSubmit={(e) => void handleSearch(e)}>
            <input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search filenames, content, resume, expenses, Go memory code…" />
            <select aria-label="Filter file type" value={fileType} onChange={(e) => setFileType(e.target.value)}>
              <option value="all">All types</option>
              <option value="pdf">PDF</option>
              <option value="document">Documents</option>
              <option value="spreadsheet">Spreadsheets</option>
              <option value="presentation">Slides</option>
              <option value="code">Code</option>
              <option value="text">Text/Markdown</option>
              <option value="image">Images</option>
            </select>
            <button type="submit">Search</button>
          </form>
          {hits.length === 0 ? <p className="hint">No indexed matches yet. Approve a folder in Folders and run indexing.</p> : hits.map((h) => (
            <article key={`${h.documentId}-${h.page || 0}-${h.sheet || ""}`} className="mg-queue-item">
              <strong>{h.filename} <small>({h.fileType} · {fmtBytes(h.sizeBytes)} · score {h.score.toFixed(2)}{h.ocrApplied ? " · OCR" : ""})</small></strong>
              <p className="hint">{h.canonicalPath}{h.page ? ` · p.${h.page}` : ""}{h.sheet ? ` · sheet:${h.sheet}` : ""}{h.lineRef ? ` · ${h.lineRef}` : ""}</p>
              <p>{h.snippet || "—"}</p>
              <p className="hint">Match: {h.reasons.join(", ")}</p>
              <div className="mg-detail-actions">
                <button type="button" onClick={() => void handlePreview(h.canonicalPath, h.page || 1)}>Preview</button>
                <button type="button" className="mg-secondary" onClick={() => void window.lisa.openDocFile(h.canonicalPath)}>Open</button>
                <button type="button" className="mg-secondary" onClick={() => void window.lisa.revealDocFile(h.canonicalPath)}>Folder</button>
                <button type="button" className="mg-secondary" onClick={() => void window.lisa.setDocFavorite(h.documentId, true).then(refreshMeta)}>Favorite</button>
                <label className="mg-toggle"><input type="checkbox" checked={selectedDocIds.includes(h.documentId)} onChange={() => toggleDocSelected(h.documentId)} /> Chat</label>
              </div>
            </article>
          ))}
        </div>
      ) : null}

      {tab === "recent" ? (
        <div className="mg-two-col">
          <div className="mg-card">
            <h3>Recent ({recent.length}) &amp; Favorites ({favorites.length})</h3>
            {favorites.map((f) => (
              <p key={f.id} className="hint">★ <strong>{f.filename}</strong> (p.{f.lastPage}, {f.lastScrollPct}%)</p>
            ))}
            {recent.length === 0 ? <p className="hint">No indexed documents yet.</p> : recent.map((d) => (
              <article key={d.id} className="mg-queue-item">
                <strong>{d.filename} <small>({d.fileType} · {fmtBytes(d.sizeBytes)})</small></strong>
                <p className="hint">{d.canonicalPath}</p>
                <div className="mg-detail-actions">
                  <button type="button" onClick={() => void handlePreview(d.canonicalPath)}>Preview</button>
                  <button type="button" className="mg-secondary" onClick={() => void window.lisa.setDocFavorite(d.id, true).then(refreshMeta)}>★</button>
                  <button type="button" className="mg-danger" onClick={() => void window.lisa.removeIndexedDoc(d.id).then(refreshMeta)}>Remove</button>
                </div>
              </article>
            ))}
          </div>
          <div className="mg-card">
            <h3>Activity Timeline ({activity.length})</h3>
            {activity.length === 0 ? <p className="hint">No document activity recorded yet.</p> : activity.slice(0, 15).map((a) => (
              <p key={a.id} className="hint"><strong>{a.action}</strong> · {a.filename || "doc"} — {a.summary || a.occurredAt}</p>
            ))}
          </div>
        </div>
      ) : null}

      {tab === "folders" ? (
        <div className="mg-two-col">
          <div className="mg-card">
            <h3>Approved Directories ({roots.length})</h3>
            <div className="mg-detail-actions">
              <button type="button" onClick={() => void handleRunIndex()}>Index folders</button>
              <button type="button" className="mg-secondary" onClick={() => void window.lisa.pauseDocIndex().then((r) => r.data && setIdxCtrl(r.data))}>Pause</button>
              <button type="button" className="mg-secondary" onClick={() => void window.lisa.resumeDocIndex().then((r) => r.data && setIdxCtrl(r.data))}>Resume</button>
              <button type="button" className="mg-secondary" onClick={() => void window.lisa.cancelDocIndex().then((r) => r.data && setIdxCtrl(r.data))}>Cancel</button>
              <button type="button" className="mg-danger" onClick={() => void handleClearIndex()}>{confirmClear ? "Confirm clear index" : "Clear index"}</button>
            </div>
            {roots.length === 0 ? <p className="hint">No directories approved yet. LISA never scans your entire PC automatically.</p> : roots.map((r) => (
              <article key={r.id} className="mg-queue-item">
                <strong>{r.label} <small>({r.writeAllowed ? "read/write" : "read-only"})</small></strong>
                <p className="hint">{r.path}</p>
                <div className="mg-detail-actions">
                  <button type="button" className="mg-danger" onClick={() => void window.lisa.removeDocRoot(r.id).then(refreshMeta)}>Remove</button>
                </div>
              </article>
            ))}
          </div>
          <form className="mg-card mg-settings-form" onSubmit={(e) => void handleAddRoot(e)}>
            <h3>Approve Folder or Drive Scope</h3>
            <input value={rootPath} onChange={(e) => setRootPath(e.target.value)} placeholder="Absolute directory path (e.g. C:\Users\...\Documents)" required />
            <input value={rootLabel} onChange={(e) => setRootLabel(e.target.value)} placeholder="Label (optional)" />
            <label className="mg-toggle"><input type="checkbox" checked={rootWrite} onChange={(e) => setRootWrite(e.target.checked)} /> Allow write operations (default read-only)</label>
            <div className="mg-detail-actions">
              <button type="submit">Approve directory</button>
              <button type="button" className="mg-secondary" onClick={() => void window.lisa.getAvailableDrives().then((r) => r.data && setDrives(r.data))}>List drives</button>
            </div>
            {drives.length > 0 ? <p className="hint">Drives: {drives.map((d) => `${d.path} (${d.freeGb ?? "?"} GB free)`).join(" · ")}</p> : null}
          </form>
        </div>
      ) : null}

      {tab === "preview" ? (
        <div className="mg-two-col">
          <div className="mg-card">
            <h3>Preview, PDF Render &amp; OCR Viewer</h3>
            <p className="hint">{previewPath || "Select a document from Search or Recent."}</p>
            {previewPath ? (
              <div className="mg-detail-actions">
                {previewPath.toLowerCase().endsWith(".pdf") ? (
                  <>
                    <button type="button" className="mg-secondary" onClick={() => void handlePreview(previewPath, Math.max(1, pdfPage - 1))}>Prev</button>
                    <span className="hint">Page {pdfPage}{pdfImage ? ` / ${pdfImage.pageCount}` : ""}</span>
                    <button type="button" className="mg-secondary" onClick={() => void handlePreview(previewPath, pdfPage + 1)}>Next</button>
                  </>
                ) : null}
                <button type="button" className="mg-secondary" onClick={() => void handleLoadOCR()}>Run OCR Inspector</button>
              </div>
            ) : null}
            {pdfImage ? <img src={`data:image/png;base64,${pdfImage.dataBase64}`} alt={`PDF page ${pdfImage.page}`} style={{ maxWidth: "100%", borderRadius: 6, marginTop: 8 }} /> : null}
            {ocrInfo ? <p className="hint">{ocrInfo.notice} Scanned pages: {ocrInfo.scannedPages.join(", ") || "none"}.</p> : null}
            {previewDoc?.tables?.length ? (
              <div style={{ maxHeight: 160, overflow: "auto", marginTop: 8 }}>
                <table style={{ width: "100%", fontSize: 12, borderCollapse: "collapse" }}>
                  <tbody>
                    {previewDoc.tables[0].rows.slice(0, 15).map((row, ri) => (
                      <tr key={ri}>{row.map((cell, ci) => <td key={ci} style={{ border: "1px solid rgba(255,255,255,0.12)", padding: "2px 6px" }}>{cell.value}</td>)}</tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : null}
            {previewDoc ? <pre style={{ maxHeight: 220, overflow: "auto", whiteSpace: "pre-wrap", fontSize: 12 }}>{previewDoc.extractedText.slice(0, 8000) || "No text extracted."}</pre> : null}
          </div>
          <form className="mg-card mg-settings-form" onSubmit={(e) => void handleChatSend(e)}>
            <h3>Multi-Document Chat ({selectedDocIds.length || "all"} docs)</h3>
            <input value={question} onChange={(e) => setQuestion(e.target.value)} placeholder="Ask across selected documents…" required />
            <div className="mg-detail-actions">
              <button type="submit">Send</button>
              <button type="button" className="mg-secondary" onClick={() => { setChatThreadId(""); setChatMessages([]); setAnswer(""); }}>New thread</button>
            </div>
            {chatThreads.length > 0 ? <p className="hint">Threads: {chatThreads.slice(0, 3).map((t) => t.title).join(" | ")}</p> : null}
            {chatMessages.map((m) => (
              <p key={m.id} className="hint" style={{ whiteSpace: "pre-wrap" }}><strong>{m.role}:</strong> {m.content}</p>
            ))}
            {answer && chatMessages.length === 0 ? <p style={{ whiteSpace: "pre-wrap" }}>{answer}</p> : null}
          </form>
        </div>
      ) : null}

      {tab === "ops" ? (
        <div className="mg-two-col">
          <div className="mg-card mg-settings-form">
            <h3>File Operations &amp; Compare</h3>
            <input value={opSrc} onChange={(e) => setOpSrc(e.target.value)} placeholder="Source path (or folder)" />
            <input value={opDst} onChange={(e) => setOpDst(e.target.value)} placeholder="Destination path / new name" />
            <label className="mg-toggle"><input type="checkbox" checked={opConfirm} onChange={(e) => setOpConfirm(e.target.checked)} /> Confirm write / move / organize action</label>
            <div className="mg-detail-actions">
              <button type="button" onClick={() => void window.lisa.copyDocFile({ source: opSrc, destination: opDst, confirmed: opConfirm }).then((r) => r.error ? setError(r.error) : setOpResult(r.data?.message || "Copied."))}>Copy</button>
              <button type="button" className="mg-secondary" onClick={() => void window.lisa.moveDocFile({ source: opSrc, destination: opDst, confirmed: opConfirm }).then((r) => r.error ? setError(r.error) : setOpResult(r.data?.message || "Moved."))}>Move</button>
              <button type="button" className="mg-secondary" onClick={() => void window.lisa.createDocFolder(opSrc).then((r) => r.error ? setError(r.error) : setOpResult(r.data?.message || "Created."))}>New folder</button>
              <button type="button" className="mg-secondary" onClick={() => void window.lisa.organizeDocFolder({ path: opSrc, apply: opConfirm, confirmed: opConfirm }).then((r) => r.error ? setError(r.error) : setOpResult(r.data?.message || "Organized."))}>Organize preview/apply</button>
            </div>
            <input value={compareA} onChange={(e) => setCompareA(e.target.value)} placeholder="Compare file A" />
            <input value={compareB} onChange={(e) => setCompareB(e.target.value)} placeholder="Compare file B" />
            <button type="button" className="mg-secondary" onClick={() => void window.lisa.compareDocuments(compareA, compareB).then((r) => r.error ? setError(r.error) : setCompareResult(r.data ?? null))}>Compare versions</button>
            {compareResult ? <p className="hint">{compareResult.summary}</p> : null}
          </div>
          <form className="mg-card mg-settings-form" onSubmit={(e) => void handleCreateDoc(e)}>
            <h3>Create Document (preserves originals)</h3>
            <input value={createPath} onChange={(e) => setCreatePath(e.target.value)} placeholder="Output path inside writable root" required />
            <select value={createFormat} onChange={(e) => setCreateFormat(e.target.value)}>
              <option value="md">Markdown (.md)</option>
              <option value="txt">Text (.txt)</option>
              <option value="pdf">PDF Report (.pdf)</option>
              <option value="docx">Word (.docx)</option>
              <option value="xlsx">Excel (.xlsx)</option>
              <option value="pptx">Presentation (.pptx)</option>
            </select>
            <input value={createTitle} onChange={(e) => setCreateTitle(e.target.value)} placeholder="Title / Sheet name" />
            <textarea value={createContent} onChange={(e) => setCreateContent(e.target.value)} rows={4} placeholder="Content (or CSV rows for .xlsx)…" required />
            <button type="submit">Create document</button>
            <p className="hint">Revisions recorded: {revisions.length}</p>
          </form>
        </div>
      ) : null}

      {tab === "analysis" ? (
        <div className="mg-card mg-settings-form">
          <h3>Deterministic Spreadsheet &amp; Repository Analysis</h3>
          <input value={analysisPath} onChange={(e) => setAnalysisPath(e.target.value)} placeholder="Approved .xlsx/.csv file path or repository directory" />
          <div className="mg-detail-actions">
            <button type="button" onClick={() => void window.lisa.analyzeSpreadsheet(analysisPath).then((r) => { if (r.error) setError(r.error); else setSheetSummary(r.data?.summary || ""); })}>Analyze spreadsheet</button>
            <input value={repoSymbol} onChange={(e) => setRepoSymbol(e.target.value)} placeholder="Optional symbol filter" />
            <button type="button" className="mg-secondary" onClick={() => void window.lisa.inspectRepository(analysisPath, repoSymbol).then((r) => { if (r.error) setError(r.error); else setRepoReport(r.data ?? null); })}>Inspect repository</button>
          </div>
          {sheetSummary ? <p className="mg-alert is-ok">{sheetSummary}</p> : null}
          {repoReport ? (
            <div className="mg-queue-item">
              <p><strong>{repoReport.fileCount} files</strong> · Configs: {repoReport.configs.join(", ") || "none"}</p>
              <p className="hint">Symbols ({repoReport.symbols.length}): {repoReport.symbols.slice(0, 12).join(" | ")}</p>
            </div>
          ) : null}
        </div>
      ) : null}

      {tab === "storage" ? (
        <div className="mg-card mg-settings-form">
          <h3>Storage Analytics &amp; Duplicate Detection</h3>
          <div className="mg-detail-actions">
            <input value={storagePath} onChange={(e) => setStoragePath(e.target.value)} placeholder="Approved directory path" />
            <button type="button" onClick={() => void window.lisa.analyzeStorage(storagePath).then((r) => { if (r.error) setError(r.error); else setStorageReport(r.data ?? null); })}>Analyze storage</button>
            <button type="button" className="mg-secondary" onClick={() => void window.lisa.findDuplicateFiles().then((r) => { if (r.error) setError(r.error); else setDuplicates(r.data ?? []); })}>Find duplicates</button>
          </div>
          {storageReport ? (
            <p className="hint">Total: <strong>{fmtBytes(storageReport.totalBytes)}</strong> across {storageReport.fileCount} files. Largest: {storageReport.largeFiles.slice(0, 5).map((f) => `${f.filename} (${fmtBytes(f.sizeBytes)})`).join(", ")}</p>
          ) : null}
          {duplicates.length > 0 ? duplicates.map((g) => (
            <p key={g.contentHash} className="hint">Duplicate ({fmtBytes(g.sizeBytes)}): {g.paths.join(" | ")}</p>
          )) : <p className="hint">No duplicate files detected in index (duplicates are never auto-deleted).</p>}
        </div>
      ) : null}
    </section>
  );
}
