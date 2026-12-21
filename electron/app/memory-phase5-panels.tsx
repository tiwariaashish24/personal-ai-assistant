"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";

function errText(err: unknown): string {
  return err instanceof Error ? err.message : "Operation failed.";
}

function fmtDate(value?: string): string {
  if (!value) return "—";
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? value : d.toLocaleString();
}

export function MemoryTimelinePanel({ onNotify, onError }: { onNotify: (m: string) => void; onError: (m: string) => void }) {
  const [episodes, setEpisodes] = useState<MemoryEpisodeRecord[]>([]);
  const [kind, setKind] = useState("all");
  const [query, setQuery] = useState("");
  const [title, setTitle] = useState("");
  const [epKind, setEpKind] = useState("project_activity");
  const [summary, setSummary] = useState("");

  const load = useCallback(async (k = kind, q = query) => {
    try {
      const res = await window.lisa.getMemoryEpisodes({ kind: k, query: q });
      if (res.error) throw new Error(res.error);
      setEpisodes(res.data ?? []);
    } catch (err) {
      onError(errText(err));
    }
  }, [kind, query, onError]);

  useEffect(() => {
    void load("all", "");
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const handleAdd = async (e: FormEvent) => {
    e.preventDefault();
    if (!title.trim()) return;
    try {
      const res = await window.lisa.saveMemoryEpisode({ kind: epKind, title: title.trim(), summary: summary.trim() });
      if (res.error) throw new Error(res.error);
      setTitle("");
      setSummary("");
      onNotify("Episode recorded.");
      await load();
    } catch (err) {
      onError(errText(err));
    }
  };

  const handleDelete = async (id: string) => {
    try {
      const res = await window.lisa.deleteMemoryEpisode(id);
      if (res.error) throw new Error(res.error);
      onNotify("Episode deleted.");
      await load();
    } catch (err) {
      onError(errText(err));
    }
  };

  return (
    <div className="mg-two-col">
      <div className="mg-card">
        <h3>Memory Timeline ({episodes.length})</h3>
        <form className="mg-search" onSubmit={(e) => { e.preventDefault(); void load(kind, query); }}>
          <select aria-label="Filter episode kind" value={kind} onChange={(e) => { setKind(e.target.value); void load(e.target.value, query); }}>
            <option value="all">All</option>
            <option value="conversation">Conversation</option>
            <option value="project_activity">Project activity</option>
            <option value="decision">Decision</option>
            <option value="event">Event</option>
          </select>
          <input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search timeline…" />
          <button type="submit">Filter</button>
        </form>
        {episodes.length === 0 ? <p className="hint">No episodes recorded yet. Conversations, decisions, and manual events appear chronologically here.</p> : episodes.map((ep) => (
          <article key={ep.id} className="mg-queue-item">
            <strong>{ep.title} <small>({ep.kind})</small></strong>
            <p>{ep.summary || "—"}</p>
            <p className="hint">{fmtDate(ep.occurredAt)}</p>
            <div className="mg-detail-actions">
              <button type="button" className="mg-danger" onClick={() => void handleDelete(ep.id)}>Delete</button>
            </div>
          </article>
        ))}
      </div>

      <form className="mg-card mg-settings-form" onSubmit={(e) => void handleAdd(e)}>
        <h3>Record episode</h3>
        <select value={epKind} onChange={(e) => setEpKind(e.target.value)}>
          <option value="project_activity">Project activity</option>
          <option value="decision">Decision</option>
          <option value="conversation">Conversation</option>
          <option value="event">Event</option>
        </select>
        <input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Episode title" required />
        <input value={summary} onChange={(e) => setSummary(e.target.value)} placeholder="Summary (no credentials or sensitive PII)" />
        <button type="submit">Save episode</button>
      </form>
    </div>
  );
}

export function MemoryRoutinesPanel({ onNotify, onError }: { onNotify: (m: string) => void; onError: (m: string) => void }) {
  const [routines, setRoutines] = useState<MemoryRoutineRecord[]>([]);

  const load = useCallback(async () => {
    try {
      const res = await window.lisa.getMemoryRoutines();
      if (res.error) throw new Error(res.error);
      setRoutines(res.data ?? []);
    } catch (err) {
      onError(errText(err));
    }
  }, [onError]);

  useEffect(() => {
    void load();
  }, [load]);

  const toggle = async (r: MemoryRoutineRecord, confirmed: boolean, enabled: boolean) => {
    try {
      const res = await window.lisa.setMemoryRoutineState(r.id, confirmed, enabled);
      if (res.error) throw new Error(res.error);
      onNotify(confirmed ? `Routine "${r.name}" confirmed.` : `Routine "${r.name}" updated.`);
      await load();
    } catch (err) {
      onError(errText(err));
    }
  };

  const remove = async (id: string) => {
    try {
      const res = await window.lisa.deleteMemoryRoutine(id);
      if (res.error) throw new Error(res.error);
      onNotify("Routine deleted.");
      await load();
    } catch (err) {
      onError(errText(err));
    }
  };

  return (
    <div className="mg-card">
      <h3>Learned Routines &amp; Workflows ({routines.length})</h3>
      <p className="hint">LISA observes repeated non-sensitive commands locally. Routines are NEVER executed automatically without your explicit authorization.</p>
      {routines.length === 0 ? <p className="hint">No recurring workflows learned yet.</p> : routines.map((r) => (
        <article key={r.id} className="mg-queue-item">
          <strong>{r.name} <small>({r.frequency} · {r.observationCount} obs · conf {Math.round(r.confidence * 100)}%)</small></strong>
          <p className="hint">Status: {r.confirmed ? "Confirmed" : "Candidate"} · {r.enabled ? "Enabled" : "Paused"} · Last seen {fmtDate(r.lastSeenAt)}</p>
          <div className="mg-detail-actions">
            <button type="button" onClick={() => void toggle(r, !r.confirmed, r.enabled)}>{r.confirmed ? "Unconfirm" : "Confirm"}</button>
            <button type="button" className="mg-secondary" onClick={() => void toggle(r, r.confirmed, !r.enabled)}>{r.enabled ? "Pause" : "Enable"}</button>
            <button type="button" className="mg-danger" onClick={() => void remove(r.id)}>Delete</button>
          </div>
        </article>
      ))}
    </div>
  );
}

export function MemoryProactivePanel({ onNotify, onError, onRefreshParent }: { onNotify: (m: string) => void; onError: (m: string) => void; onRefreshParent: () => Promise<void> }) {
  const [suggestions, setSuggestions] = useState<MemorySuggestionRecord[]>([]);
  const [runs, setRuns] = useState<MemoryConsolidationRunRecord[]>([]);
  const [briefing, setBriefing] = useState<DailyBriefingData | null>(null);
  const [settings, setSettings] = useState<ProactiveSettingsData>({
    globalEnabled: true,
    consolidationEnabled: true,
    consolidationIntervalMinutes: 30,
    proactiveEnabled: true,
    briefingEnabled: false,
    briefingTime: "09:00",
    briefingFrequency: "daily",
  });
  const [explainQuery, setExplainQuery] = useState("");
  const [explanations, setExplanations] = useState<MemoryExplanationRecord[]>([]);
  const [passphrase, setPassphrase] = useState("");
  const [backupJson, setBackupJson] = useState("");
  const [replaceRestore, setReplaceRestore] = useState(false);
  const [confirmRestore, setConfirmRestore] = useState(false);

  const loadAll = useCallback(async () => {
    try {
      const [sRes, rRes, stRes] = await Promise.all([
        window.lisa.getMemorySuggestions(),
        window.lisa.getConsolidationRuns(),
        window.lisa.getProactiveSettings(),
      ]);
      if (sRes.data) setSuggestions(sRes.data);
      if (rRes.data) setRuns(rRes.data);
      if (stRes.data) setSettings(stRes.data);
    } catch (err) {
      onError(errText(err));
    }
  }, [onError]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const actSuggestion = async (id: string, action: "accept" | "dismiss" | "snooze") => {
    try {
      const res = await window.lisa.resolveMemorySuggestion(id, action, 60);
      if (res.error) throw new Error(res.error);
      onNotify(`Suggestion ${action}ed.`);
      await loadAll();
    } catch (err) {
      onError(errText(err));
    }
  };

  const runConsolidation = async () => {
    try {
      const res = await window.lisa.runMemoryConsolidation();
      if (res.error) throw new Error(res.error);
      onNotify(res.data?.summary || "Consolidation complete.");
      await loadAll();
    } catch (err) {
      onError(errText(err));
    }
  };

  const loadBriefing = async () => {
    try {
      const res = await window.lisa.getDailyBriefing();
      if (res.error) throw new Error(res.error);
      if (res.data) setBriefing(res.data);
    } catch (err) {
      onError(errText(err));
    }
  };

  const saveSettings = async (e: FormEvent) => {
    e.preventDefault();
    try {
      const res = await window.lisa.updateProactiveSettings(settings);
      if (res.error) throw new Error(res.error);
      if (res.data) setSettings(res.data);
      onNotify("Proactive intelligence settings saved.");
    } catch (err) {
      onError(errText(err));
    }
  };

  const handleExplain = async (e: FormEvent) => {
    e.preventDefault();
    if (!explainQuery.trim()) return;
    try {
      const res = await window.lisa.explainMemorySearch(explainQuery.trim());
      if (res.error) throw new Error(res.error);
      setExplanations(res.data ?? []);
    } catch (err) {
      onError(errText(err));
    }
  };

  const handleExport = async () => {
    try {
      const res = await window.lisa.exportMemoryBackup(passphrase);
      if (res.error) throw new Error(res.error);
      setBackupJson(JSON.stringify(res.data, null, 2));
      onNotify("Encrypted AES-256-GCM backup exported (credentials scrubbed).");
    } catch (err) {
      onError(errText(err));
    }
  };

  const handleRestore = async () => {
    try {
      const parsed = JSON.parse(backupJson) as Record<string, unknown>;
      const res = await window.lisa.restoreMemoryBackup({
        backup: parsed,
        passphrase,
        replace: replaceRestore,
        confirmed: confirmRestore,
      });
      if (res.error) throw new Error(res.error);
      onNotify(`Backup restored: ${JSON.stringify(res.data)}.`);
      setConfirmRestore(false);
      await onRefreshParent();
      await loadAll();
    } catch (err) {
      onError(errText(err));
    }
  };

  return (
    <div className="mg-two-col">
      <div className="mg-card">
        <h3>Proactive Suggestions ({suggestions.length})</h3>
        {suggestions.length === 0 ? <p className="hint">No active suggestions right now.</p> : suggestions.map((sg) => (
          <article key={sg.id} className="mg-queue-item">
            <strong>[{sg.priority}] {sg.title}</strong>
            <p>{sg.reason}</p>
            <p className="hint">Conf {Math.round(sg.confidence * 100)}% · Expires {fmtDate(sg.expiresAt)}{sg.requiresApproval ? " · Approval required" : ""}</p>
            <div className="mg-detail-actions">
              <button type="button" onClick={() => void actSuggestion(sg.id, "accept")}>Accept</button>
              <button type="button" className="mg-secondary" onClick={() => void actSuggestion(sg.id, "snooze")}>Snooze 1h</button>
              <button type="button" className="mg-danger" onClick={() => void actSuggestion(sg.id, "dismiss")}>Dismiss</button>
            </div>
          </article>
        ))}

        <h3>Daily Briefing (local-only)</h3>
        <button type="button" onClick={() => void loadBriefing()}>Generate briefing</button>
        {briefing ? (
          <div className="mg-queue-item">
            <p><strong>{briefing.summary}</strong></p>
            <p className="hint">Generated {fmtDate(briefing.generatedAt)}</p>
          </div>
        ) : null}

        <h3>Memory Consolidation</h3>
        <button type="button" onClick={() => void runConsolidation()}>Run consolidation now</button>
        {runs.slice(0, 3).map((r) => (
          <p key={r.id} className="hint">• [{r.status}] {r.summary} ({r.durationMs}ms)</p>
        ))}
      </div>

      <div className="mg-card">
        <form className="mg-settings-form" onSubmit={(e) => void saveSettings(e)}>
          <h3>Background Controls</h3>
          <label className="mg-toggle"><input type="checkbox" checked={settings.globalEnabled} onChange={(e) => setSettings({ ...settings, globalEnabled: e.target.checked })} /> Enable proactive intelligence (global)</label>
          <label className="mg-toggle"><input type="checkbox" checked={settings.consolidationEnabled} onChange={(e) => setSettings({ ...settings, consolidationEnabled: e.target.checked })} /> Enable background consolidation</label>
          <label className="mg-toggle"><input type="checkbox" checked={settings.proactiveEnabled} onChange={(e) => setSettings({ ...settings, proactiveEnabled: e.target.checked })} /> Generate proactive suggestions</label>
          <label className="mg-toggle"><input type="checkbox" checked={settings.briefingEnabled} onChange={(e) => setSettings({ ...settings, briefingEnabled: e.target.checked })} /> Opt in to scheduled daily briefing</label>
          <div className="mg-row">
            <label>Interval (min) <input type="number" min="5" max="1440" value={settings.consolidationIntervalMinutes} onChange={(e) => setSettings({ ...settings, consolidationIntervalMinutes: Number(e.target.value) || 30 })} /></label>
            <label>Briefing time <input type="time" value={settings.briefingTime} onChange={(e) => setSettings({ ...settings, briefingTime: e.target.value })} /></label>
          </div>
          <button type="submit">Save proactive controls</button>
        </form>

        <form className="mg-search" onSubmit={(e) => void handleExplain(e)}>
          <input value={explainQuery} onChange={(e) => setExplainQuery(e.target.value)} placeholder="Explain retrieval for query…" />
          <button type="submit">Explain</button>
        </form>
        {explanations.map((ex) => (
          <p key={ex.node.id} className="hint">
            <strong>{ex.node.name}</strong> ({ex.totalScore.toFixed(2)}) — sem {ex.semanticScore.toFixed(2)}, kw {ex.keywordScore.toFixed(2)}, tok {ex.tokenScore.toFixed(2)}, graph {ex.graphBoost.toFixed(2)}, rec {ex.recencyScore.toFixed(2)} [{ex.reasons.join(", ")}]
          </p>
        ))}

        <h3>Encrypted Backup &amp; Restore</h3>
        <input type="password" value={passphrase} onChange={(e) => setPassphrase(e.target.value)} placeholder="Backup passphrase (8+ chars)" />
        <div className="mg-detail-actions">
          <button type="button" onClick={() => void handleExport()}>Export encrypted backup</button>
          <button type="button" className="mg-secondary" onClick={() => void handleRestore()}>Restore backup</button>
        </div>
        <label className="mg-toggle"><input type="checkbox" checked={replaceRestore} onChange={(e) => setReplaceRestore(e.target.checked)} /> Replace existing memories</label>
        {replaceRestore ? <label className="mg-toggle"><input type="checkbox" checked={confirmRestore} onChange={(e) => setConfirmRestore(e.target.checked)} /> Confirm destructive restore</label> : null}
        <textarea aria-label="Encrypted backup JSON" rows={4} value={backupJson} onChange={(e) => setBackupJson(e.target.value)} placeholder="Encrypted AES-256-GCM backup JSON…" />
      </div>
    </div>
  );
}
