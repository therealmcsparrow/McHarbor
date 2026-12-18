// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export type TriggerType = 'auto' | 'manual' | 'pr_preview';
export type DeployMode = 'auto' | 'manual' | 'pr_preview';
export type PromotionStatus = 'pending' | 'succeeded' | 'failed' | 'rolled_back' | 'skipped';
export type ApprovalStatus = 'pending' | 'approved' | 'rejected' | 'expired';
export type TriggerKind = 'auto' | 'manual' | 'pr_preview' | 'webhook';
export type PreviewStatus = 'active' | 'demolishing' | 'demolished' | 'failed' | 'expired' | 'refused';

export type GitOpsStage = {
  id: string;
  pipelineId: string;
  stageName: string;
  stageIndex: number;
  targetEnvironmentId: string;
  deployMode: DeployMode;
  branch: string;
  composePath: string;
  requiresApproval: boolean;
  createdAt: string;
  updatedAt: string;
};

export type GitOpsPipeline = {
  id: string;
  name: string;
  repoId: string;
  description: string;
  enabled: boolean;
  triggerType: TriggerType;
  stages: GitOpsStage[];
  createdAt: string;
  updatedAt: string;
  previewBaseDomain: string;
  previewHostnameTemplate: string;
  previewOwnerUserId: string;
  previewRouteProvider: string;
  previewRouteEnvironmentId: string;
  previewRouteTarget: string;
  previewRoutePort: number;
};

export type GitOpsPromotion = {
  id: string;
  pipelineId: string;
  stageId: string;
  deploymentId: string;
  commitSha: string;
  fromStageId: string;
  status: PromotionStatus;
  triggerKind: TriggerKind;
  prNumber: string;
  triggeredBy: string;
  note: string;
  startedAt: string;
  finishedAt: string;
  createdAt: string;
  updatedAt: string;
  environmentId: string;
  stackName: string;
  lastError: string;
};

export type GitOpsApproval = {
  id: string;
  pipelineId: string;
  stageId: string;
  commitSha: string;
  requestedBy: string;
  requestedAt: string;
  resolvedBy: string;
  resolvedAt: string;
  status: ApprovalStatus;
  note: string;
  createdAt: string;
  updatedAt: string;
};

export type GitOpsPRPreview = {
  id: string;
  pipelineId: string;
  repoId: string;
  prNumber: string;
  prTitle: string;
  sourceBranch: string;
  targetBranch: string;
  commitSha: string;
  previewEnvironmentId: string;
  stackName: string;
  status: PreviewStatus;
  url: string;
  expiresAt: string;
  tornDownBy: string;
  lastError: string;
  commentError: string;
  openedAt: string;
  closedAt: string;
  routeProvider: string;
  routeEnvironmentId: string;
  routeHostname: string;
  routeStatus: string;
  routeWarning: string;
};

export type HostnameProvider = {
  plugin: string;
};

export type PreviewPolicyInput = {
  baseDomain?: string;
  hostnameTemplate?: string;
  ownerUserId?: string;
  routeProvider?: string;
  routeEnvironmentId?: string;
  routeTarget?: string;
  routePort?: number;
};

export type StageInput = {
  stageName: string;
  stageIndex: number;
  targetEnvironmentId: string;
  deployMode: DeployMode;
  branch: string;
  composePath: string;
  requiresApproval: boolean;
};

export type CreatePipelineInput = {
  name: string;
  repoId: string;
  description: string;
  triggerType: TriggerType;
  stages: StageInput[];
  preview?: PreviewPolicyInput;
};

export type UpdatePipelineInput = {
  name?: string;
  description?: string;
  enabled?: boolean;
  triggerType?: TriggerType;
  // When present, UpdatePipeline deletes every stage and reinserts these with fresh ids.
  stages?: StageInput[];
  preview?: PreviewPolicyInput;
};

export type PromoteInput = {
  stageId: string;
  commitSha: string;
  note: string;
  triggeredBy: string;
  prNumber: string;
};

export type ApprovalInput = {
  note: string;
  resolvedBy: string;
};

export type WebhookSecretStatus = {
  repoId: string;
  configured: boolean;
};

/** The only response that carries a secret; it exists at generation time and never again. */
export type WebhookSecretGenerated = {
  repoId: string;
  secret: string;
};
