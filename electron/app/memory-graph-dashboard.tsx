"use client";

import { FormEvent, useCallback, useEffect, useMemo, useState } from "react";
import MemoryGraph3D, { categoryColor } from "./memory-graph-3d";
import { MemoryProactivePanel, MemoryRoutinesPanel, MemoryTimelinePanel } from "./memory-phase5-panels";
import { MemoryProfilePanel, MemoryProjectsPanel } from "./memory-phase51-panels";

type TabId = "graph" | "profile" | "projects" | "timeline" | "routines" | "proactive" | "approvals" | "insights" | "settings";

const CATEGORIES = [
  "profile",
  "skill",
  "project",
  "technology",
  "preference",
  "goal",
  "person",
  "decision",
  "experience",
  "health",
  "financial",
  "user_fact",
];

function errText(err: unknown): string {
  return err instanceof Error ? err.message : "Memory operation failed.";
}

function fmtDate(value?: string): string {
  if (!value) return "—";
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? value : d.toLocaleString();
}

function parseBounded(raw: string, fallback: number, min: number, max: number): number {
  if (raw.trim() === "") return fallback;
  const num = Number(raw);
  if (!Number.isFinite(num)) return fallback;
  return Math.max(min, Math.min(max, num));
}

export default function MemoryGraphDashboard() {
  const [tab, setTab] = useState<TabId>("graph");
  const [dashboard, setDashboard] = useState<MemoryDashboardData | null>(null);
  const [expandedGraph, setExpandedGraph] = useState<MemoryGraphData | null>(null);
  const [query, setQuery] = useState("");
  const [categoryFilter, setCategoryFilter] = useState<string>("all");
  const [showOutdated, setShowOutdated] = useState(true);
  const [selectedNode, setSelectedNode] = useState<MemoryNodeRecord | null>(null);
  const [nodeDetails, setNodeDetails] = useState<MemoryNodeDetailsData | null>(null);
  const [selectedEdge, setSelectedEdge] = useState<MemoryEdgeRecord | null>(null);
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");
  const [confirmClearAll, setConfirmClearAll] = useState(false);

  // Create / Edit Node Form
  const [editingNodeId, setEditingNodeId] = useState<string | null>(null);
  const [nodeName, setNodeName] = useState("");
  const [nodeCategory, setNodeCategory] = useState("project");
  const [nodeDescription, setNodeDescription] = useState("");
  const [nodeConfidence, setNodeConfidence] = useState("0.9");
  const [nodeImportance, setNodeImportance] = useState("0.7");

  // Create / Edit Edge Form
  const [edgeSource, setEdgeSource] = useState("");
  const [edgeTarget, setEdgeTarget] = useState("");
  const [edgeRel, setEdgeRel] = useState("RELATED_TO");
  const [edgeConfidence, setEdgeConfidence] = useState("0.9");
  const [edgeBidir, setEdgeBidir] = useState(false);
  const [edgeEvidence, setEdgeEvidence] = useState("");

  // Edit selected edge state
  const [editEdgeRel, setEditEdgeRel] = useState("");
  const [editEdgeConfidence, setEditEdgeConfidence] = useState("0.9");
  const [editEdgeBidir, setEditEdgeBidir] = useState(false);
  const [editEdgeEvidence, setEditEdgeEvidence] = useState("");

  // Settings local draft
  const [autoLearn, setAutoLearn] = useState(true);
  const [maxContextChars, setMaxContextChars] = useState("2400");
  const [staleDays, setStaleDays] = useState("90");

  const refresh = useCallback(async (q = query) => {
    try {
      const res = await window.lisa.getMemoryDashboard(q);
      if (res.error) throw new Error(res.error);
      const data = res.data;
      if (data) {
        setDashboard(data);
        setAutoLearn(data.settings.automatic);
        setMaxContextChars(String(data.settings.maxContextChars));
        setStaleDays(String(data.settings.staleDays));
      }
      setError("");
    } catch (err) {
      setError(errText(err));
    }
  }, [query]);

  useEffect(() => {
    void refresh("");
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const loadNodeDetails = useCallback(async (node: MemoryNodeRecord) => {
    setSelectedNode(node);
    setSelectedEdge(null);
    setNodeDetails(null);
    try {
      const res = await window.lisa.getMemoryNodeDetails(node.id);
      if (res.error) throw new Error(res.error);
      if (res.data) {
        setNodeDetails(res.data);
        setSelectedNode(res.data.node);
      }
    } catch (err) {
      setError(errText(err));
    }
  }, []);

  const handleSelectEdge = useCallback((edge: MemoryEdgeRecord) => {
    setSelectedEdge(edge);
    setSelectedNode(null);
    setEditEdgeRel(edge.relationship);
    setEditEdgeConfidence(String(edge.confidence));
    setEditEdgeBidir(Boolean(edge.bidirectional));
    setEditEdgeEvidence(edge.evidenceRef || "");
  }, []);

  const activeGraph: MemoryGraphData = useMemo(() => {
    const base = expandedGraph ?? dashboard?.graph ?? { nodes: [], edges: [] };
    const nodes = base.nodes.filter((n) => {
      if (categoryFilter !== "all" && n.category.toLowerCase() !== categoryFilter.toLowerCase()) {
        return false;
      }
      if (!showOutdated && n.outdated) {
        return false;
      }
      return true;
    });
    const ids = new Set(nodes.map((n) => n.id));
    const edges = base.edges.filter((e) => ids.has(e.source) && ids.has(e.target));
    return { nodes, edges };
  }, [expandedGraph, dashboard, categoryFilter, showOutdated]);

  const allNodes = dashboard?.graph.nodes ?? [];
  const nodeNameById = useMemo(() => {
    const map = new Map<string, string>();
    for (const n of activeGraph.nodes) map.set(n.id, n.name);
    for (const n of allNodes) map.set(n.id, n.name);
    return map;
  }, [activeGraph.nodes, allNodes]);

  const resetNodeForm = () => {
    setEditingNodeId(null);
    setNodeName("");
    setNodeCategory("project");
    setNodeDescription("");
    setNodeConfidence("0.9");
    setNodeImportance("0.7");
  };

  const startEditNode = (node: MemoryNodeRecord) => {
    setEditingNodeId(node.id);
    setNodeName(node.name);
    setNodeCategory(node.category);
    setNodeDescription(node.description);
    setNodeConfidence(String(node.confidence));
    setNodeImportance(String(node.importance));
  };

  const handleSaveNode = async (event: FormEvent) => {
    event.preventDefault();
    if (!nodeName.trim()) return;
    try {
      const res = await window.lisa.saveMemoryNode({
        id: editingNodeId || undefined,
        name: nodeName.trim(),
        category: nodeCategory,
        description: nodeDescription.trim(),
        confidence: parseBounded(nodeConfidence, 0.9, 0, 1),
        importance: parseBounded(nodeImportance, 0.7, 0, 1),
        properties: { source: "dashboard" },
      });
      if (res.error) throw new Error(res.error);
      setStatus(editingNodeId ? `Updated memory "${nodeName.trim()}" (new version saved).` : `Added memory "${nodeName.trim()}".`);
      resetNodeForm();
      setExpandedGraph(null);
      await refresh();
      if (res.data) await loadNodeDetails(res.data);
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleDeleteNode = async (id: string) => {
    try {
      const res = await window.lisa.deleteMemoryNode(id);
      if (res.error) throw new Error(res.error);
      setSelectedNode(null);
      setNodeDetails(null);
      setSelectedEdge((prev) => (prev && (prev.source === id || prev.target === id) ? null : prev));
      setExpandedGraph(null);
      setStatus("Memory deleted.");
      await refresh();
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleExpandNode = async () => {
    if (!selectedNode) return;
    try {
      const res = await window.lisa.getRelatedMemories(selectedNode.id);
      if (res.error) throw new Error(res.error);
      if (res.data) {
        setExpandedGraph(res.data);
        setStatus(`Expanded ${res.data.nodes.length} connected nodes around "${selectedNode.name}".`);
      }
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleAddEdge = async (event: FormEvent) => {
    event.preventDefault();
    if (!edgeSource || !edgeTarget || !edgeRel.trim()) return;
    try {
      const res = await window.lisa.saveMemoryEdge({
        source: edgeSource,
        target: edgeTarget,
        relationship: edgeRel.trim().toUpperCase().replace(/\s+/g, "_"),
        bidirectional: edgeBidir,
        confidence: parseBounded(edgeConfidence, 0.9, 0, 1),
        evidenceRef: edgeEvidence.trim(),
      });
      if (res.error) throw new Error(res.error);
      setEdgeRel("RELATED_TO");
      setEdgeEvidence("");
      setStatus("Relationship created.");
      setExpandedGraph(null);
      await refresh();
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleUpdateEdge = async (event: FormEvent) => {
    event.preventDefault();
    if (!selectedEdge || !editEdgeRel.trim()) return;
    try {
      const res = await window.lisa.updateMemoryEdge({
        id: selectedEdge.id,
        source: selectedEdge.source,
        target: selectedEdge.target,
        relationship: editEdgeRel.trim().toUpperCase().replace(/\s+/g, "_"),
        bidirectional: editEdgeBidir,
        confidence: parseBounded(editEdgeConfidence, 0.9, 0, 1),
        evidenceRef: editEdgeEvidence.trim(),
      });
      if (res.error) throw new Error(res.error);
      setStatus("Relationship updated.");
      await refresh();
      if (res.data) setSelectedEdge(res.data);
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleDeleteEdge = async (id: string) => {
    try {
      const res = await window.lisa.deleteMemoryEdge(id);
      if (res.error) throw new Error(res.error);
      setSelectedEdge(null);
      setStatus("Relationship deleted.");
      await refresh();
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleApprovePending = async (id: string) => {
    try {
      const res = await window.lisa.approvePendingMemory(id);
      if (res.error) throw new Error(res.error);
      setStatus("Pending memory approved and saved.");
      await refresh();
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleRejectPending = async (id: string) => {
    try {
      const res = await window.lisa.rejectPendingMemory(id);
      if (res.error) throw new Error(res.error);
      setStatus("Pending memory rejected.");
      await refresh();
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleResolveConflict = async (id: string, resolution: "keep_existing" | "replace" | "merge") => {
    try {
      const res = await window.lisa.resolveMemoryConflict(id, resolution);
      if (res.error) throw new Error(res.error);
      setStatus(`Conflict resolved (${resolution.replace("_", " ")}).`);
      await refresh();
      if (res.data && selectedNode?.id === res.data.id) {
        await loadNodeDetails(res.data);
      }
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleSaveSettings = async (event: FormEvent) => {
    event.preventDefault();
    try {
      const res = await window.lisa.updateMemorySettings({
        automatic: autoLearn,
        requireApprovalSensitive: true,
        maxContextChars: Math.round(parseBounded(maxContextChars, 2400, 400, 8000)),
        staleDays: Math.round(parseBounded(staleDays, 90, 7, 3650)),
      });
      if (res.error) throw new Error(res.error);
      setStatus("Memory privacy settings saved.");
      await refresh();
    } catch (err) {
      setError(errText(err));
    }
  };

  const handleDeleteAll = async () => {
    if (!confirmClearAll) {
      setConfirmClearAll(true);
      return;
    }
    try {
      const res = await window.lisa.deleteAllMemories(true);
      if (res.error) throw new Error(res.error);
      setConfirmClearAll(false);
      setSelectedNode(null);
      setSelectedEdge(null);
      setNodeDetails(null);
      setExpandedGraph(null);
      setStatus("All memories deleted.");
      await refresh("");
    } catch (err) {
      setError(errText(err));
    }
  };

  const stats = dashboard?.stats;
  const pending = dashboard?.pending ?? [];
  const conflicts = dashboard?.conflicts ?? [];

  return (
    <section className="mg-panel inner-panel" aria-labelledby="mg-title">
      <header className="mg-header">
        <div>
          <h2 id="mg-title">Personal Neural Memory</h2>
          <p className="hint">SQLite-backed 3D knowledge graph · hybrid semantic &amp; relationship retrieval</p>
        </div>
        <div className="mg-tabs" role="tablist" aria-label="Memory dashboard sections">
          <button type="button" role="tab" aria-selected={tab === "graph"} className={tab === "graph" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("graph")}>3D Graph</button>
          <button type="button" role="tab" aria-selected={tab === "profile"} className={tab === "profile" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("profile")}>Profile</button>
          <button type="button" role="tab" aria-selected={tab === "projects"} className={tab === "projects" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("projects")}>Projects</button>
          <button type="button" role="tab" aria-selected={tab === "timeline"} className={tab === "timeline" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("timeline")}>Timeline</button>
          <button type="button" role="tab" aria-selected={tab === "routines"} className={tab === "routines" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("routines")}>Routines</button>
          <button type="button" role="tab" aria-selected={tab === "proactive"} className={tab === "proactive" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("proactive")}>Proactive</button>
          <button type="button" role="tab" aria-selected={tab === "approvals"} className={tab === "approvals" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("approvals")}>
            Approvals {(stats?.pendingApprovals || 0) + (stats?.openConflicts || 0) > 0 ? `(${(stats?.pendingApprovals || 0) + (stats?.openConflicts || 0)})` : ""}
          </button>
          <button type="button" role="tab" aria-selected={tab === "insights"} className={tab === "insights" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("insights")}>Insights</button>
          <button type="button" role="tab" aria-selected={tab === "settings"} className={tab === "settings" ? "mg-tab is-active" : "mg-tab"} onClick={() => setTab("settings")}>Privacy</button>
        </div>
      </header>

      <div className="mg-stats-row">
        <div className="mg-stat"><strong>{stats?.totalNodes ?? 0}</strong><span>Memories</span></div>
        <div className="mg-stat"><strong>{stats?.totalEdges ?? 0}</strong><span>Relationships</span></div>
        <div className="mg-stat"><strong>{stats?.pendingApprovals ?? 0}</strong><span>Pending</span></div>
        <div className="mg-stat"><strong>{stats?.openConflicts ?? 0}</strong><span>Conflicts</span></div>
        <div className="mg-stat"><strong>{stats?.outdatedCount ?? 0}</strong><span>Outdated</span></div>
        <div className="mg-stat"><strong>{stats?.sensitiveCount ?? 0}</strong><span>Sensitive</span></div>
      </div>

      {error ? <p className="mg-alert is-error" role="alert">{error}</p> : null}
      {status ? <p className="mg-alert is-ok" role="status">{status}</p> : null}

      {tab === "graph" ? (
        <>
          <div className="mg-controls">
            <form className="mg-search" onSubmit={(e) => { e.preventDefault(); setExpandedGraph(null); void refresh(query); }}>
              <input aria-label="Search memory graph" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search memories, skills, projects…" />
              <button type="submit">Search</button>
              <button type="button" className="mg-secondary" onClick={() => { setQuery(""); setCategoryFilter("all"); setExpandedGraph(null); void refresh(""); }}>Reset</button>
            </form>
            <label className="mg-toggle">
              <input type="checkbox" checked={showOutdated} onChange={(e) => setShowOutdated(e.target.checked)} />
              Show outdated
            </label>
          </div>

          <div className="mg-category-pills">
            <button type="button" className={categoryFilter === "all" ? "mg-pill is-active" : "mg-pill"} onClick={() => setCategoryFilter("all")}>
              All ({stats?.totalNodes ?? 0})
            </button>
            {(dashboard?.categories ?? []).map((cat) => (
              <button
                key={cat}
                type="button"
                className={categoryFilter === cat ? "mg-pill is-active" : "mg-pill"}
                style={{ borderColor: categoryColor(cat) }}
                onClick={() => setCategoryFilter(cat)}
              >
                <span className="mg-dot" style={{ background: categoryColor(cat) }} />
                {cat} ({stats?.categoryCounts?.[cat] ?? 0})
              </button>
            ))}
          </div>

          <div className="mg-workspace">
            <div className="mg-canvas-col">
              <MemoryGraph3D
                graph={activeGraph}
                selectedNodeId={selectedNode?.id ?? null}
                selectedEdgeId={selectedEdge?.id ?? null}
                onSelectNode={(n) => void loadNodeDetails(n)}
                onSelectEdge={handleSelectEdge}
                onClearSelection={() => { setSelectedNode(null); setSelectedEdge(null); setNodeDetails(null); }}
              />
              {expandedGraph ? (
                <div className="mg-expand-banner">
                  Showing 2-hop neighborhood ({expandedGraph.nodes.length} nodes).{" "}
                  <button type="button" className="mg-chip-btn" onClick={() => setExpandedGraph(null)}>Show full graph</button>
                </div>
              ) : null}
              <div className="mg-edge-list" aria-label="Memory relationships">
                {activeGraph.edges.map((e) => (
                  <button
                    key={e.id}
                    type="button"
                    className={selectedEdge?.id === e.id ? "mg-edge-chip is-active" : "mg-edge-chip"}
                    onClick={() => handleSelectEdge(e)}
                  >
                    {nodeNameById.get(e.source) || e.source} —{e.relationship}{e.bidirectional ? "↔" : "→"} {nodeNameById.get(e.target) || e.target}
                  </button>
                ))}
              </div>
            </div>

            <aside className="mg-inspector" aria-label="Memory detail panel">
              {selectedNode ? (
                <div className="mg-detail">
                  <div className="mg-detail-head">
                    <span className="mg-dot" style={{ background: categoryColor(selectedNode.category) }} />
                    <h3>{selectedNode.name}</h3>
                  </div>
                  <p className="mg-desc">{selectedNode.description || "No description saved."}</p>
                  <div className="mg-meta">
                    <span>Category: {selectedNode.category}</span>
                    <span>Version: v{selectedNode.version ?? 1}</span>
                    <span>Confidence: {Math.round(selectedNode.confidence * 100)}%</span>
                    <span>Importance: {Math.round(selectedNode.importance * 100)}%</span>
                    <span>Accesses: {selectedNode.accessCount ?? 0}</span>
                    <span>Status: {selectedNode.outdated ? "outdated" : selectedNode.status || "active"}</span>
                    {selectedNode.sensitive ? <span className="mg-badge-warn">Sensitive</span> : null}
                  </div>
                  {selectedNode.sourceConversation ? (
                    <p className="mg-source"><strong>Source:</strong> {selectedNode.sourceConversation}</p>
                  ) : null}
                  <div className="mg-detail-actions">
                    <button type="button" onClick={() => void handleExpandNode()}>Expand 2-hop</button>
                    <button type="button" className="mg-secondary" onClick={() => startEditNode(selectedNode)}>Edit</button>
                    <button type="button" className="mg-danger" onClick={() => void handleDeleteNode(selectedNode.id)}>Delete</button>
                  </div>
                  {nodeDetails?.observations?.length ? (
                    <div className="mg-sublist">
                      <h4>Evidence &amp; observations ({nodeDetails.observations.length})</h4>
                      {nodeDetails.observations.slice(0, 5).map((o) => (
                        <p key={o.id}>• {o.content} <small>({Math.round(o.confidence * 100)}% · {fmtDate(o.createdAt)})</small></p>
                      ))}
                    </div>
                  ) : null}
                  {nodeDetails?.history?.length ? (
                    <div className="mg-sublist">
                      <h4>Version history ({nodeDetails.history.length})</h4>
                      {nodeDetails.history.slice(0, 5).map((h) => (
                        <p key={h.id}><strong>{h.operation}</strong> · {h.snapshot?.description || "—"} <small>({fmtDate(h.createdAt)})</small></p>
                      ))}
                    </div>
                  ) : null}
                </div>
              ) : selectedEdge ? (
                <form className="mg-detail" onSubmit={(e) => void handleUpdateEdge(e)}>
                  <h3>Edit relationship</h3>
                  <p className="hint">{nodeNameById.get(selectedEdge.source) || selectedEdge.source} → {nodeNameById.get(selectedEdge.target) || selectedEdge.target}</p>
                  <label>Relationship <input value={editEdgeRel} onChange={(e) => setEditEdgeRel(e.target.value)} /></label>
                  <label>Confidence <input type="number" min="0" max="1" step="0.05" value={editEdgeConfidence} onChange={(e) => setEditEdgeConfidence(e.target.value)} /></label>
                  <label>Evidence ref <input value={editEdgeEvidence} onChange={(e) => setEditEdgeEvidence(e.target.value)} placeholder="Conversation or note ID" /></label>
                  <label className="mg-toggle"><input type="checkbox" checked={editEdgeBidir} onChange={(e) => setEditEdgeBidir(e.target.checked)} /> Bidirectional</label>
                  <div className="mg-detail-actions">
                    <button type="submit">Save link</button>
                    <button type="button" className="mg-danger" onClick={() => void handleDeleteEdge(selectedEdge.id)}>Delete link</button>
                  </div>
                </form>
              ) : (
                <p className="hint">Select any glowing 3D node or relationship link to inspect evidence, history, and editing controls.</p>
              )}
            </aside>
          </div>

          <div className="mg-forms-grid">
            <form onSubmit={(e) => void handleSaveNode(e)} className="mg-form-card">
              <h3>{editingNodeId ? "Edit memory node" : "Create memory node"}</h3>
              <input value={nodeName} onChange={(e) => setNodeName(e.target.value)} placeholder="Memory name" required />
              <select value={nodeCategory} onChange={(e) => setNodeCategory(e.target.value)}>
                {CATEGORIES.map((c) => <option key={c} value={c}>{c}</option>)}
              </select>
              <input value={nodeDescription} onChange={(e) => setNodeDescription(e.target.value)} placeholder="Description / fact" />
              <div className="mg-row">
                <label>Confidence <input type="number" min="0" max="1" step="0.05" value={nodeConfidence} onChange={(e) => setNodeConfidence(e.target.value)} /></label>
                <label>Importance <input type="number" min="0" max="1" step="0.05" value={nodeImportance} onChange={(e) => setNodeImportance(e.target.value)} /></label>
              </div>
              <div className="mg-detail-actions">
                <button type="submit">{editingNodeId ? "Save update" : "Add memory"}</button>
                {editingNodeId ? <button type="button" className="mg-secondary" onClick={resetNodeForm}>Cancel</button> : null}
              </div>
            </form>

            <form onSubmit={(e) => void handleAddEdge(e)} className="mg-form-card">
              <h3>Create relationship</h3>
              <select value={edgeSource} onChange={(e) => setEdgeSource(e.target.value)} required>
                <option value="">Source memory…</option>
                {allNodes.map((n) => <option key={n.id} value={n.id}>{n.name} ({n.category})</option>)}
              </select>
              <select value={edgeTarget} onChange={(e) => setEdgeTarget(e.target.value)} required>
                <option value="">Target memory…</option>
                {allNodes.map((n) => <option key={n.id} value={n.id}>{n.name} ({n.category})</option>)}
              </select>
              <input value={edgeRel} onChange={(e) => setEdgeRel(e.target.value)} placeholder="USES, BUILT_WITH, DECIDED…" required />
              <div className="mg-row">
                <label>Confidence <input type="number" min="0" max="1" step="0.05" value={edgeConfidence} onChange={(e) => setEdgeConfidence(e.target.value)} /></label>
                <label className="mg-toggle"><input type="checkbox" checked={edgeBidir} onChange={(e) => setEdgeBidir(e.target.checked)} /> Bidirectional</label>
              </div>
              <input value={edgeEvidence} onChange={(e) => setEdgeEvidence(e.target.value)} placeholder="Evidence / source reference (optional)" />
              <button type="submit">Link memories</button>
            </form>
          </div>
        </>
      ) : null}

      {tab === "profile" ? <MemoryProfilePanel onNotify={setStatus} onError={setError} /> : null}
      {tab === "projects" ? <MemoryProjectsPanel onNotify={setStatus} onError={setError} /> : null}
      {tab === "timeline" ? <MemoryTimelinePanel onNotify={setStatus} onError={setError} /> : null}
      {tab === "routines" ? <MemoryRoutinesPanel onNotify={setStatus} onError={setError} /> : null}
      {tab === "proactive" ? <MemoryProactivePanel onNotify={setStatus} onError={setError} onRefreshParent={() => refresh("")} /> : null}

      {tab === "approvals" ? (
        <div className="mg-two-col">
          <div className="mg-card">
            <h3>Pending memory approvals ({pending.length})</h3>
            {pending.length === 0 ? <p className="hint">No pending approvals. Sensitive facts and conflicts always wait here before storage.</p> : pending.map((item) => (
              <article key={item.id} className="mg-queue-item">
                <strong>{item.node?.name || "Memory"} <small>({item.kind})</small></strong>
                <p>{item.node?.description}</p>
                <p className="hint">{item.reason}</p>
                {item.sourceConversation ? <p className="hint">Source: {item.sourceConversation}</p> : null}
                <div className="mg-detail-actions">
                  <button type="button" onClick={() => void handleApprovePending(item.id)}>Approve</button>
                  <button type="button" className="mg-danger" onClick={() => void handleRejectPending(item.id)}>Reject</button>
                </div>
              </article>
            ))}
          </div>

          <div className="mg-card">
            <h3>Open contradictions &amp; conflicts ({conflicts.length})</h3>
            {conflicts.length === 0 ? <p className="hint">No unresolved memory contradictions.</p> : conflicts.map((c) => (
              <article key={c.id} className="mg-queue-item">
                <strong>{nodeNameById.get(c.nodeId) || c.nodeId}</strong>
                <p className="hint">{c.reason}</p>
                <p><strong>Existing:</strong> {c.existingValue || "—"}</p>
                <p><strong>Proposed:</strong> {c.proposedValue || "—"}</p>
                <div className="mg-detail-actions">
                  <button type="button" className="mg-secondary" onClick={() => void handleResolveConflict(c.id, "keep_existing")}>Keep existing</button>
                  <button type="button" onClick={() => void handleResolveConflict(c.id, "replace")}>Replace</button>
                  <button type="button" onClick={() => void handleResolveConflict(c.id, "merge")}>Merge</button>
                </div>
              </article>
            ))}
          </div>
        </div>
      ) : null}

      {tab === "insights" ? (
        <div className="mg-two-col">
          <div className="mg-card">
            <h3>Recent memory updates</h3>
            {(dashboard?.recentUpdates ?? []).length === 0 ? <p className="hint">No memory updates recorded yet.</p> : (dashboard?.recentUpdates ?? []).map((n) => (
              <button key={n.id} type="button" className="mg-insight-row" onClick={() => { setTab("graph"); void loadNodeDetails(n); }}>
                <span><strong>{n.name}</strong> ({n.category})</span>
                <small>v{n.version ?? 1} · {fmtDate(n.updatedAt)}</small>
              </button>
            ))}
          </div>
          <div className="mg-card">
            <h3>Frequently accessed memories</h3>
            {(dashboard?.frequentlyAccessed ?? []).length === 0 ? <p className="hint">No memories accessed in conversation yet.</p> : (dashboard?.frequentlyAccessed ?? []).map((n) => (
              <button key={n.id} type="button" className="mg-insight-row" onClick={() => { setTab("graph"); void loadNodeDetails(n); }}>
                <span><strong>{n.name}</strong> ({n.category})</span>
                <small>{n.accessCount ?? 0} accesses · imp {Math.round(n.importance * 100)}%</small>
              </button>
            ))}
          </div>
        </div>
      ) : null}

      {tab === "settings" ? (
        <form className="mg-card mg-settings-form" onSubmit={(e) => void handleSaveSettings(e)}>
          <h3>Automatic memory &amp; privacy controls</h3>
          <label className="mg-toggle">
            <input type="checkbox" checked={autoLearn} onChange={(e) => setAutoLearn(e.target.checked)} />
            Enable automatic learning from non-sensitive conversations
          </label>
          <p className="hint">Credentials and authentication secrets are always rejected. Sensitive facts (health, financial, emails, phone numbers, IDs, addresses) always require explicit approval before entering the active graph.</p>
          <div className="mg-row">
            <label>Max retrieval context chars
              <input type="number" min="400" max="8000" step="100" value={maxContextChars} onChange={(e) => setMaxContextChars(e.target.value)} />
            </label>
            <label>Mark outdated after (days)
              <input type="number" min="7" max="3650" value={staleDays} onChange={(e) => setStaleDays(e.target.value)} />
            </label>
          </div>
          <div className="mg-detail-actions">
            <button type="submit">Save privacy settings</button>
            <button type="button" className="mg-danger" onClick={() => void handleDeleteAll()}>
              {confirmClearAll ? "Confirm delete ALL memories" : "Delete all memories"}
            </button>
            {confirmClearAll ? <button type="button" className="mg-secondary" onClick={() => setConfirmClearAll(false)}>Cancel</button> : null}
          </div>
        </form>
      ) : null}
    </section>
  );
}
