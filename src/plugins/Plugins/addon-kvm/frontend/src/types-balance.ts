// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export type BalanceMode = 'recommend' | 'approval' | 'automatic';

/** Mirrors `BalancePool` in the plugin's backend `balance_pools.go`. */
export interface BalancePool {
  id: string;
  backend: string;
  target: string;
}

/** Mirrors `BalanceGroup` in the plugin's backend `balance_store.go`. */
export interface BalanceGroup {
  id: string;
  name: string;
  environmentIds: string[];
  mode: BalanceMode;
  windowCron: string;
  enabled: boolean;
  imbalanceThreshold: number;
  maxMoves: number;
  cpuWeightPct: number;
  requireApproval: boolean;
  defaultPool?: BalancePool;
  hostPools?: Record<string, BalancePool>;
  bridgeMap?: Record<string, string>;
  hostBridgeMaps?: Record<string, Record<string, string>>;
  lastRunAt?: string;
  nextRunAt?: string;
  lastError?: string;
  createdAt: string;
  updatedAt: string;
}

export interface BalanceGroupInput {
  name: string;
  environmentIds: string[];
  mode: BalanceMode;
  windowCron: string;
  enabled: boolean;
  imbalanceThreshold: number;
  maxMoves: number;
  cpuWeightPct: number;
  requireApproval: boolean;
  defaultPool?: BalancePool;
  hostPools?: Record<string, BalancePool>;
  bridgeMap?: Record<string, string>;
  hostBridgeMaps?: Record<string, Record<string, string>>;
}

export type BalanceRuleKind = 'affinity' | 'anti_affinity';

export interface BalanceRule {
  id: string;
  groupId: string;
  name: string;
  kind: BalanceRuleKind;
  vmIds: string[];
}

export interface BalanceRuleInput {
  name: string;
  kind: BalanceRuleKind;
  vmIds: string[];
}

export interface BalanceMove {
  vmId: string;
  vmName: string;
  from: string;
  to: string;
  live: boolean;
  reason: 'balance' | 'anti_affinity' | 'maintenance';
  scoreBefore: number;
  scoreAfter: number;
  /** Host links of the guest's macvlan interfaces, which the plan could not check on the target. */
  unverified?: string[];
}

export interface BalanceSkip {
  vmId: string;
  vmName: string;
  reason: string;
  detail?: string;
}

export interface BalanceViolation {
  ruleId: string;
  ruleName: string;
  kind: BalanceRuleKind;
  hostId?: string;
  vmIds: string[];
}

export interface BalanceHostLoad {
  hostId: string;
  cpuPercent: number;
  memoryPercent: number;
  load: number;
}

export interface BalanceHost {
  id: string;
  name: string;
  cpuThreads: number;
  memoryMb: number;
  eligible: boolean;
  noTarget: boolean;
  reason?: string;
}

/** Mirrors `BalancePlanView` in `balance_service.go`. */
export interface BalancePlan {
  groupId: string;
  mode: BalanceMode;
  hosts: BalanceHost[];
  scoreBefore: number;
  scoreAfter: number;
  moves: BalanceMove[];
  skipped: BalanceSkip[];
  violations: BalanceViolation[];
  hostsBefore: BalanceHostLoad[];
  hostsAfter: BalanceHostLoad[];
  noHistory: string[];
}

export interface BalanceApplyResult {
  accepted: BalanceMove[];
  stale: { vmId: string; to: string }[];
  proposalId?: string;
}

export interface BalanceHistoryMove {
  id: string;
  groupId: string;
  vmId: string;
  vmName: string;
  from: string;
  to: string;
  trigger: 'manual' | 'automatic' | 'maintenance';
  reason: string;
  status: 'queued' | 'running' | 'completed' | 'failed';
  error?: string;
  scoreBefore: number;
  scoreAfter: number;
  createdAt: string;
}
