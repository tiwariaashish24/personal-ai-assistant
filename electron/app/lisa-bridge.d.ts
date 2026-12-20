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

  interface Window {
    lisa: {
      getAgentDashboard: () => Promise<AgentDashboardResponse>;
      getMemoryGraph: (query?: string) => Promise<{data?: unknown;error?:string}>;
      saveMemoryNode: (node: Record<string,unknown>) => Promise<{data?:unknown;error?:string}>;
      saveMemoryEdge: (edge: Record<string,unknown>) => Promise<{data?:unknown;error?:string}>;
      deleteMemoryNode: (id: string) => Promise<{error?:string}>;
      getRelatedMemories: (id: string) => Promise<{data?:unknown;error?:string}>;
      cancelAgentTask: (taskId: string) => Promise<AgentDashboardResponse>;
      onTaskEvent?: (listener: (task: { id: string; status: string }) => void) => () => void;
    };
  }
}
