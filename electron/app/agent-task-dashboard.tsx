"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

type DashboardSnapshot = NonNullable<AgentDashboardResponse["data"]>;

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : "Unknown dashboard error.";
}

export default function AgentTaskDashboard() {
  const [snapshot, setSnapshot] = useState<DashboardSnapshot>({});
  const [status, setStatus] = useState("Loading task state…");
  const refreshing = useRef(false);
  const [canceling, setCanceling] = useState<string | null>(null);
  const [portalRoot, setPortalRoot] = useState<HTMLElement | null>(null);

  useEffect(() => {
    setPortalRoot(document.getElementById("agent-task-dashboard-root"));
  }, []);

  const refresh = useCallback(async () => {
    if (refreshing.current) return;
    refreshing.current = true;
    try {
      const response = await window.lisa.getAgentDashboard();
      if (response.error) throw new Error(response.error);
      const next = response.data ?? {};
      setSnapshot(next);
      const tasks = next.tasks ?? [];
      const active = tasks.filter((task) => ["queued", "running"].includes(task.status ?? "")).length;
      const approvals = tasks.filter((task) => task.status === "waiting_for_approval").length;
      const failed = tasks.filter((task) => ["failed", "timed_out", "interrupted"].includes(task.status ?? "")).length;
      setStatus(`${active} active · ${approvals} awaiting approval · ${failed} failed or interrupted · ${tasks.length} in history`);
    } catch (error) {
      setStatus(`Task history unavailable: ${errorMessage(error)}`);
    } finally {
      refreshing.current = false;
    }
  }, []);

  useEffect(() => {
    void refresh();
    const unsubscribe = window.lisa.onTaskEvent?.(() => void refresh());
    const timer = window.setInterval(() => void refresh(), 15_000);
    return () => {
      window.clearInterval(timer);
      unsubscribe?.();
    };
  }, [refresh]);

  const cancelTask = async (taskId: string) => {
    setCanceling(taskId);
    try {
      const response = await window.lisa.cancelAgentTask(taskId);
      if (response.error) throw new Error(response.error);
      await refresh();
    } catch (error) {
      setStatus(`Could not cancel task: ${errorMessage(error)}`);
    } finally {
      setCanceling(null);
    }
  };

  const tasks = snapshot.tasks ?? [];
  const approvals = (snapshot.approvals ?? []).filter((item) => ["pending", "reconfirmation_required"].includes(item.state));
  const tools = snapshot.tools ?? [];

  if (!portalRoot) return null;

  return createPortal((
    <section className="tasks-panel inner-panel agent-task-dashboard" aria-labelledby="agent-task-dashboard-title">
      <div className="section-heading">
        <h2 id="agent-task-dashboard-title">Agent task history</h2>
        <span className="hint" role="status">{status}</span>
      </div>

      {!tasks.length ? <p className="empty-state">No persisted agent tasks yet.</p> : null}
      {tasks.map((task) => {
        const plannedSteps = Array.isArray(task.plan) ? task.plan : task.plan?.steps ?? [];
        const executionSteps = (task.steps ?? []).filter((step) => Boolean(step.id));
        const displaySteps: AgentDashboardStep[] = plannedSteps.length ? plannedSteps : executionSteps.map((step) => ({
          id: step.id ?? "",
          tool: step.tool,
          summary: step.name,
        }));
        const totalSteps = plannedSteps.length || executionSteps.length;
        const completedSteps = executionSteps.filter((step) => step.status === "completed").length;
        const cancellable = ["queued", "running", "waiting_for_approval"].includes(task.status ?? "");

        return (
          <article className="background-task agent-task-card" key={task.id}>
            <div>
              <strong>{task.summary || "Assistant request"}</strong>
              <p>{task.status || "unknown"}{task.route ? ` · ${task.route}` : ""}{task.errorCode ? ` · ${task.errorCode}` : ""}</p>
              {plannedSteps.length ? <p className="hint">Execution plan: {plannedSteps.length} step(s)</p> : null}
              {totalSteps > 0 ? (
                <>
                  <ol className="agent-plan-steps">
                    {displaySteps.map((planned) => {
                      const execution = executionSteps.find((step) => step.id && step.id === planned.id);
                      const evidence = execution?.evidence;
                      const dependencies = planned.dependsOn?.length ? `after ${planned.dependsOn.join(", ")}` : "";
                      const details = [planned.agent, planned.tool, dependencies, execution?.status ?? "queued", evidence?.verification,
                        evidence?.verificationDetails?.method, evidence?.verificationDetails?.summary, evidence?.errorCode,
                        Number.isFinite(evidence?.durationMs) ? `${evidence?.durationMs} ms` : ""]
                        .filter(Boolean).join(" · ");
                      const label = planned.summary || planned.tool?.replaceAll("_", " ") || execution?.name || "Execution step";
                      return <li key={planned.id || label}>{label}{details ? ` · ${details}` : ""}</li>;
                    })}
                  </ol>
                  <progress max={totalSteps} value={completedSteps} aria-label={`Task progress: ${completedSteps} of ${totalSteps} steps completed`} />
                  <span className="hint"> {completedSteps}/{totalSteps} steps completed</span>
                </>
              ) : <p className="hint">Structured plan not available for this task.</p>}
            </div>
            {cancellable ? (
              <button type="button" disabled={canceling === task.id} onClick={() => void cancelTask(task.id)}>
                {canceling === task.id ? "Cancelling…" : "Cancel task"}
              </button>
            ) : null}
          </article>
        );
      })}

      <h3>Pending approvals</h3>
      {!approvals.length ? <p className="empty-state">No pending approvals.</p> : approvals.map((approval) => (
        <p key={approval.id}>{approval.summary || "Sensitive action"} · {approval.state === "pending" ? "waiting for confirmation" : "request again to create a fresh confirmation"}</p>
      ))}

      <h3>Tool registry health</h3>
      {!tools.length ? <p className="empty-state">Tool health is unavailable.</p> : (
        <ul>{tools.map((tool) => <li key={tool.name}>{tool.name}: {tool.healthy ? "healthy" : (tool.lastErrorCode || "degraded")} · {tool.calls ?? 0} call(s)</li>)}</ul>
      )}
    </section>
  ), portalRoot);
}
