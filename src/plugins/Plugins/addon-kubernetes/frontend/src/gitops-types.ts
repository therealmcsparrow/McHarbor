// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Mirrors of the GitOps payloads in backend/gitops.go, gitops_diff.go and
// gitops_argocd_store.go.

export type GitOpsDenied = { verb: string; resource: string };

export type ArgoOperation = {
  phase: string;
  message?: string;
  startedAt?: string;
  finishedAt?: string;
};

export type ArgoApplication = {
  namespace: string;
  name: string;
  project: string;
  repoUrl: string;
  path?: string;
  chart?: string;
  targetRevision?: string;
  sourceCount: number;
  syncStatus: string;
  syncRevision?: string;
  healthStatus: string;
  healthMessage?: string;
  autoSync: boolean;
  operationRunning: boolean;
  deleting?: boolean;
  lastOperation?: ArgoOperation;
  driftCount: number;
  pruneCount: number;
};

export type ArgoResource = {
  group: string;
  version: string;
  kind: string;
  namespace: string;
  name: string;
  status: string;
  health?: string;
  healthMessage?: string;
  requiresPruning?: boolean;
};

export type ArgoApplicationDetail = ArgoApplication & { drift: ArgoResource[] };

export type ArgoList = {
  cluster: string;
  installed: boolean;
  denied?: GitOpsDenied;
  applications: ArgoApplication[];
};

export type ArgoFieldDiff = { path: string; target: string; live: string; inLive: boolean; redacted?: boolean };

export type ArgoResourceDiff = {
  group: string;
  kind: string;
  namespace: string;
  name: string;
  state: 'modified' | 'missing' | 'extra';
  redacted?: boolean;
  truncated?: boolean;
  fields: ArgoFieldDiff[];
};

export type ArgoDiff = { available: boolean; resources: ArgoResourceDiff[]; truncated?: boolean };

export type SyncVia = 'kubernetes' | 'argocd';

export type ArgoSettings = {
  clusterId: string;
  serverUrl: string;
  hasToken: boolean;
  hasCaCert: boolean;
  defaultSyncVia: SyncVia;
  updatedAt?: string;
};

export type ArgoSettingsInput = {
  serverUrl?: string;
  apiToken?: string;
  caCert?: string;
  defaultSyncVia?: SyncVia;
};

export type FluxKind = 'kustomizations' | 'helmreleases';

export type FluxDriftReason = 'not_ready' | 'revision_behind' | 'helm_drifted';

export type FluxObject = {
  kind: FluxKind;
  namespace: string;
  name: string;
  suspended: boolean;
  ready: string;
  readyReason?: string;
  readyMessage?: string;
  reconciling: boolean;
  lastAppliedRevision?: string;
  lastAttemptedRevision?: string;
  sourceKind?: string;
  sourceNamespace?: string;
  sourceName?: string;
  sourceRevision?: string;
  drifted?: string;
  drift: boolean;
  driftReasons: FluxDriftReason[];
};

export type FluxList = {
  cluster: string;
  installed: boolean;
  kustomizeInstalled: boolean;
  helmInstalled: boolean;
  denied?: GitOpsDenied;
  items: FluxObject[];
};

export type ArgoRef = { namespace: string; name: string };
export type FluxRef = ArgoRef & { kind: FluxKind };
export type ArgoSyncVars = ArgoRef & { via: SyncVia; revision: string; prune: boolean };
