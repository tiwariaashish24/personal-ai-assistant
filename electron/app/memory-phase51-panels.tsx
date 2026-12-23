"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";

const TOGGLE_CATEGORIES = ["profile", "preference", "project", "learning", "goal", "decision", "skill", "person"];

function errText(err: unknown): string {
  return err instanceof Error ? err.message : "Operation failed.";
}

export function MemoryProfilePanel({ onNotify, onError }: { onNotify: (m: string) => void; onError: (m: string) => void }) {
  const [profile, setProfile] = useState<UserProfileData>({
    id: "default",
    fullName: "",
    preferredName: "",
    education: "",
    background: "",
    interests: "",
    preferredLanguage: "English",
    responseLength: "concise",
    expertiseLevel: "intermediate",
    codingLanguages: "",
    devTools: "",
    operatingSystem: "Windows",
    communicationStyle: "direct",
    learningPreferences: "",
    personalizationEnabled: true,
  });
  const [controls, setControls] = useState<Record<string, boolean>>({});
  const [diag, setDiag] = useState<MemoryDiagnosticsData | null>(null);

  const load = useCallback(async () => {
    try {
      const [pRes, cRes, dRes] = await Promise.all([
        window.lisa.getUserProfile(),
        window.lisa.getMemoryCategoryControls(),
        window.lisa.getMemoryDiagnostics(),
      ]);
      if (pRes.data) setProfile(pRes.data);
      if (cRes.data) setControls(cRes.data);
      if (dRes.data) setDiag(dRes.data);
    } catch (err) {
      onError(errText(err));
    }
  }, [onError]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    try {
      const res = await window.lisa.updateUserProfile(profile);
      if (res.error) throw new Error(res.error);
      if (res.data) setProfile(res.data);
      onNotify("Personal profile and preferences saved.");
      await load();
    } catch (err) {
      onError(errText(err));
    }
  };

  const toggleCategory = async (category: string) => {
    const current = controls[category] !== false;
    try {
      const res = await window.lisa.setMemoryCategoryEnabled(category, !current);
      if (res.error) throw new Error(res.error);
      if (res.data) setControls(res.data);
      onNotify(`${category} memory ${!current ? "enabled" : "paused"}.`);
      await load();
    } catch (err) {
      onError(errText(err));
    }
  };

  const toggleTemporary = async () => {
    const next = !(diag?.temporaryMode);
    try {
      const res = await window.lisa.setTemporaryConversation(next);
      if (res.error) throw new Error(res.error);
      onNotify(next ? "Temporary conversation active — nothing will persist." : "Temporary conversation ended.");
      await load();
    } catch (err) {
      onError(errText(err));
    }
  };

  return (
    <div className="mg-two-col">
      <form className="mg-card mg-settings-form" onSubmit={(e) => void handleSave(e)}>
        <h3>Personal Profile &amp; Personalization</h3>
        <input value={profile.fullName} onChange={(e) => setProfile({ ...profile, fullName: e.target.value })} placeholder="Full name" />
        <input value={profile.preferredName} onChange={(e) => setProfile({ ...profile, preferredName: e.target.value })} placeholder="Preferred name" />
        <input value={profile.education} onChange={(e) => setProfile({ ...profile, education: e.target.value })} placeholder="Education" />
        <input value={profile.background} onChange={(e) => setProfile({ ...profile, background: e.target.value })} placeholder="Professional background" />
        <input value={profile.interests} onChange={(e) => setProfile({ ...profile, interests: e.target.value })} placeholder="Interests" />
        <div className="mg-row">
          <input value={profile.preferredLanguage} onChange={(e) => setProfile({ ...profile, preferredLanguage: e.target.value })} placeholder="Language (English/Hindi/Hinglish)" />
          <input value={profile.responseLength} onChange={(e) => setProfile({ ...profile, responseLength: e.target.value })} placeholder="Response length" />
        </div>
        <div className="mg-row">
          <input value={profile.codingLanguages} onChange={(e) => setProfile({ ...profile, codingLanguages: e.target.value })} placeholder="Coding languages" />
          <input value={profile.operatingSystem} onChange={(e) => setProfile({ ...profile, operatingSystem: e.target.value })} placeholder="OS" />
        </div>
        <label className="mg-toggle">
          <input type="checkbox" checked={profile.personalizationEnabled} onChange={(e) => setProfile({ ...profile, personalizationEnabled: e.target.checked })} />
          Enable response personalization
        </label>
        <button type="submit">Save profile</button>
      </form>

      <div className="mg-card">
        <h3>Session Mode &amp; Diagnostics</h3>
        <div className="mg-detail-actions">
          <button type="button" className={diag?.temporaryMode ? "mg-danger" : "mg-secondary"} onClick={() => void toggleTemporary()}>
            {diag?.temporaryMode ? "End temporary conversation" : "Start temporary conversation"}
          </button>
        </div>
        {diag ? (
          <div className="mg-queue-item">
            <p className="hint">Profile: <strong>{diag.activeProfileId}</strong> · Mode: <strong>{diag.temporaryMode ? "Temporary (no writes)" : "Persistent"}</strong></p>
            <p className="hint">Active project: <strong>{diag.activeProject || "none"}</strong></p>
            <p className="hint">Embeddings: <strong>{diag.embeddingModel || "disabled"}</strong> ({diag.embeddingCount} vectors)</p>
            <p className="hint">Nodes: {diag.totalNodes} · Edges: {diag.totalEdges} · Episodes: {diag.totalEpisodes} · Checkpoints: {diag.totalCheckpoints} · Summaries: {diag.totalSummaries}</p>
          </div>
        ) : null}

        <h3>Per-Category Memory Controls</h3>
        <div className="mg-category-pills">
          {TOGGLE_CATEGORIES.map((cat) => {
            const on = controls[cat] !== false;
            return (
              <button key={cat} type="button" className={on ? "mg-pill is-active" : "mg-pill"} onClick={() => void toggleCategory(cat)}>
                {cat}: {on ? "on" : "paused"}
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
}

export function MemoryProjectsPanel({ onNotify, onError }: { onNotify: (m: string) => void; onError: (m: string) => void }) {
  const [checkpoints, setCheckpoints] = useState<ProjectCheckpointData[]>([]);
  const [summaries, setSummaries] = useState<ConversationSummaryData[]>([]);
  const [greeting, setGreeting] = useState("");
  const [projectName, setProjectName] = useState("");
  const [currentPhase, setCurrentPhase] = useState("");
  const [activeTask, setActiveTask] = useState("");
  const [nextAction, setNextAction] = useState("");
  const [techStack, setTechStack] = useState("");

  const load = useCallback(async () => {
    try {
      const [cRes, sRes, gRes] = await Promise.all([
        window.lisa.getProjectCheckpoints(),
        window.lisa.getConversationSummaries(),
        window.lisa.getStartupGreeting(),
      ]);
      if (cRes.data) setCheckpoints(cRes.data);
      if (sRes.data) setSummaries(sRes.data);
      setGreeting(gRes.output || "");
    } catch (err) {
      onError(errText(err));
    }
  }, [onError]);

  const handleContinue = async (name = "") => {
    try {
      const res = await window.lisa.continuePreviousWork(name);
      if (res.error) throw new Error(res.error);
      onNotify(res.output || "Previous work context restored.");
    } catch (err) {
      onError(errText(err));
    }
  };

  useEffect(() => {
    void load();
  }, [load]);

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    if (!projectName.trim()) return;
    try {
      const res = await window.lisa.saveProjectCheckpoint({
        projectName: projectName.trim(),
        currentPhase: currentPhase.trim(),
        activeTask: activeTask.trim(),
        nextAction: nextAction.trim(),
        techStack: techStack.trim(),
      });
      if (res.error) throw new Error(res.error);
      setProjectName("");
      setCurrentPhase("");
      setActiveTask("");
      setNextAction("");
      setTechStack("");
      onNotify("Project checkpoint saved.");
      await load();
    } catch (err) {
      onError(errText(err));
    }
  };

  return (
    <div className="mg-two-col">
      <div className="mg-card">
        {greeting ? <p className="mg-alert is-ok">{greeting}</p> : null}
        <div className="mg-detail-actions">
          <button type="button" onClick={() => void handleContinue("")}>Continue Previous Work</button>
        </div>
        <h3>Project Work Checkpoints ({checkpoints.length})</h3>
        {checkpoints.length === 0 ? <p className="hint">No project checkpoints saved yet.</p> : checkpoints.map((cp) => (
          <article key={cp.id} className="mg-queue-item">
            <strong>{cp.projectName} <small>({cp.currentPhase || "active"})</small></strong>
            <p>Active: {cp.activeTask || "—"} · Last done: {cp.lastCompletedTask || "—"} · Next: {cp.nextAction || "—"}</p>
            <p className="hint">Stack: {cp.techStack || "—"}</p>
            <div className="mg-detail-actions">
              <button type="button" onClick={() => void handleContinue(cp.projectName)}>Continue</button>
              <button type="button" className="mg-danger" onClick={() => void window.lisa.deleteProjectCheckpoint(cp.id).then(load)}>Delete</button>
            </div>
          </article>
        ))}

        <h3>Conversation Summaries ({summaries.length})</h3>
        {summaries.length === 0 ? <p className="hint">No conversation summaries saved yet.</p> : summaries.map((s) => (
          <article key={s.id} className="mg-queue-item">
            <strong>{s.projectName || "General session"}</strong>
            <p>{s.summary}</p>
            <div className="mg-detail-actions">
              <button type="button" className="mg-danger" onClick={() => void window.lisa.deleteConversationSummary(s.id).then(load)}>Delete</button>
            </div>
          </article>
        ))}
      </div>

      <form className="mg-card mg-settings-form" onSubmit={(e) => void handleSave(e)}>
        <h3>Save Project Checkpoint</h3>
        <input value={projectName} onChange={(e) => setProjectName(e.target.value)} placeholder="Project name" required />
        <input value={currentPhase} onChange={(e) => setCurrentPhase(e.target.value)} placeholder="Current phase" />
        <input value={techStack} onChange={(e) => setTechStack(e.target.value)} placeholder="Tech stack" />
        <input value={activeTask} onChange={(e) => setActiveTask(e.target.value)} placeholder="Active task" />
        <input value={nextAction} onChange={(e) => setNextAction(e.target.value)} placeholder="Next recommended action" />
        <button type="submit">Save checkpoint</button>
      </form>
    </div>
  );
}
