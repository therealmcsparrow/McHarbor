// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export type VersionCheck = {
  currentVersion: string;
  currentBuild?: string;
  latestVersion: string;
  latestBuild?: string;
  updateAvailable: boolean;
  releaseUrl?: string;
  publishedAt?: string;
  releaseNotes?: string;
};

export type SelfUpdateState = VersionCheck & {
  lastCheckedAt?: string;
  lastError?: string;
  nextCheckAt?: string;
  intervalHours: number;
  notifiedVersion?: string;
  autoInstallVersion?: string;
  autoInstallAt?: string;
  autoInstallError?: string;
  latestAgentVersion?: string;
  agentsUpdatedAt?: string;
  nextInstallAt?: string;
  installDeferred?: 'maintenance' | 'backup_running' | 'export_running';
  installSkipped?: boolean;
};

export type SelfUpdateSettings = {
  intervalHours: number;
  channelIds: string[];
  lastSeenVersion: string;
  enabled: boolean;
  autoInstall: boolean;
  autoUpdateAgents: boolean;
  agentExcludedEnvIds: string[];
  checkCron: string;
  installCron: string;
  installWindowMinutes: number;
};

/**
 * POST /updates/agents/update starts the sweep and returns at once; per-agent progress is read
 * from the agent inventory as it moves. Must match the handler in modules/updates.
 */
export type AgentUpdateResponse = {
  message: string;
  code: string;
  queued: number;
  targetVersion: string;
};

export type NotificationChannel = {
  id: string;
  name: string;
  type: string;
  enabled: boolean;
};

export type UpdatePolicy = {
  id: string;
  name: string;
  containerMatch: string;
  imageMatch: string;
  schedule: string;
  strategy: string;
  autoRestart: boolean;
  enabled: boolean;
  lastRunAt: string;
  lastRunStatus: string;
  createdAt: string;
  updatedAt: string;
  minImageAgeHours: number;
  scanGate: ScanGate;
  rollbackOnUnhealthy: boolean;
  healthTimeoutSeconds: number;
  settleSeconds: number;
};

/** `no_new_high` also refuses a new critical; see scanGateRefuses in modules/updates/container_decide.go. */
export type ScanGate = 'off' | 'no_new_critical' | 'no_new_high';

export type CreatePolicyInput = {
  name: string;
  containerMatch: string;
  imageMatch: string;
  schedule: string;
  strategy: string;
  autoRestart: boolean;
  minImageAgeHours: number;
  scanGate: ScanGate;
  rollbackOnUnhealthy: boolean;
  healthTimeoutSeconds: number;
  settleSeconds: number;
};

/** Must match `RunnerSettings` in modules/updates/container_gates.go. */
export type ContainerUpdateRunner = {
  enabled: boolean;
  attached: boolean;
};

export type UpdateHistoryReason =
  | 'updated'
  | 'pulled'
  | 'override'
  | 'cooldown'
  | 'scan_gate'
  | 'scan_failed'
  | 'check_failed'
  | 'apply_failed'
  | 'health_failed'
  | 'rolled_back_previously';

/** How the health wait ended on a rolled-back update; `Health*` in modules/containers/health_gate.go. */
export type UpdateHealthOutcome = 'unhealthy' | 'exited' | 'restarting' | 'timeout' | 'cancelled';

/** Must match `HistoryDetail` in modules/updates/container_runner.go. */
export type UpdateHistoryDetail = {
  env?: string;
  envName?: string;
  reason: UpdateHistoryReason;
  image?: string;
  until?: string;
  base?: { critical: number; high: number; scanId?: string };
  cand?: { critical: number; high: number; scanId?: string };
  error?: string;
  actor?: string;
  trigger?: string;
  health?: UpdateHealthOutcome;
};

export type UpdateHistoryRow = {
  id: string;
  policyId: string;
  container: string;
  oldImage: string;
  newImage: string;
  status: 'success' | 'failure' | 'skipped' | 'rolled_back';
  message: string;
  executedAt: string;
  detail?: UpdateHistoryDetail;
};

export type RunStartResult = {
  started: boolean;
  alreadyRunning: boolean;
};

export type UpdatePolicyInput = {
  name?: string;
  containerMatch?: string;
  imageMatch?: string;
  schedule?: string;
  strategy?: string;
  autoRestart?: boolean;
  enabled?: boolean;
  minImageAgeHours?: number;
  scanGate?: ScanGate;
  rollbackOnUnhealthy?: boolean;
  healthTimeoutSeconds?: number;
  settleSeconds?: number;
};

export type FactoryResetResponse = {
  message: string;
  code: string;
  result: {
    containerId: string;
    containerName: string;
    scheduledAt: string;
  };
};

export type SelfUpdateApplyResponse = {
  message: string;
  code: string;
  result: {
    containerId: string;
    containerName: string;
    targetImage: string;
    output: string;
  };
};
