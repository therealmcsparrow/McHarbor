// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export const HOOK_ON_FAILURE_MODES = ['refuse', 'warn'] as const;
export type HookOnFailure = (typeof HOOK_ON_FAILURE_MODES)[number];

export const HOOK_AFTER_WHEN = ['success', 'failure', 'always'] as const;
export type HookAfterWhen = (typeof HOOK_AFTER_WHEN)[number];

/** The longest a before-deploy hook may be waited for; the server enforces the same bound. */
export const HOOK_MAX_TIMEOUT_SECONDS = 3600;
export const HOOK_DEFAULT_TIMEOUT_SECONDS = 300;

/** The 202 a deploy answers when the stack's before-deploy hook runs it in the background. */
export type AcceptedDeploy = { async: true; deployId: string };

export function isAcceptedDeploy(data: unknown): data is AcceptedDeploy {
  return typeof data === 'object' && data !== null && (data as { async?: unknown }).async === true;
}

export type DeployHooks = {
  beforeWorkflowId: string;
  beforeTimeoutSeconds: number;
  beforeOnFailure: HookOnFailure;
  afterWorkflowId: string;
  afterWhen: HookAfterWhen;
};

export type DeployHooksView = DeployHooks & {
  beforeWorkflowName: string;
  afterWorkflowName: string;
  /** False when the instance has no workflows module, so hooks cannot run. */
  available: boolean;
};

export type DeployStatus = 'before_hook' | 'deploying' | 'succeeded' | 'failed' | 'refused' | 'cancelled';

/** What a viewer knows about a running or recent deploy besides its output. */
export type DeployRunState = {
  deployId: string;
  status: DeployStatus;
  cancelled: boolean;
  cancelledBy?: string;
  /** A note the panel translates, such as `agent_no_stream` for an agent too old to stream. */
  notice?: string;
  finished: boolean;
};

/** One read of a deploy's live output; `next` is the offset a reconnect resumes at. */
export type DeployOutputChunk = {
  offset: number;
  next: number;
  data: string;
  /** Bytes before `offset` were dropped: the server keeps only the newest output. */
  truncated: boolean;
  done: boolean;
  state: DeployRunState;
};

export type DeployRecord = {
  id: string;
  action: string;
  actor: string;
  status: DeployStatus;
  errorCode: string;
  /** The reason a failed or refused deploy gives; compose output is already scrubbed of secrets. */
  errorDetail: string;
  /** `hook` or `event` for a deploy a hook or deploy-event workflow started, empty otherwise. */
  origin: string;
  composeHash: string;
  beforeWorkflowId: string;
  beforeWorkflowName: string;
  beforeRunId: string;
  beforeOutcome: string;
  hookWarning: boolean;
  afterWorkflowId: string;
  afterWorkflowName: string;
  afterRunId: string;
  startedAt: string;
  finishedAt: string;
  /** The note of a scale: the service, its replica change and why. Empty for a deploy. */
  detail?: string;
};

/** A workflow a hook can be pointed at. */
export type HookWorkflowChoice = { id: string; name: string };
