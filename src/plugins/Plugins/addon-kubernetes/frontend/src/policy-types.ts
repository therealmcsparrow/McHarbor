// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export type PssLevel = 'privileged' | 'baseline' | 'restricted';
export type PolicyKind = 'pss' | 'netpol';
export type PolicyRecordState = 'applying' | 'applied' | 'failed';

export type PolicyCheck = { reason: string; detail?: string };
export type PodViolation = { pod: string; checks: PolicyCheck[] };

export type PssLabels = {
  enforce?: string;
  enforceVersion?: string;
  audit?: string;
  auditVersion?: string;
  warn?: string;
  warnVersion?: string;
};

export type Coverage = { ingressDefaultDeny: boolean; egressDefaultDeny: boolean };

export type NamespacePolicy = {
  name: string;
  system: boolean;
  labels: PssLabels;
  pods: number;
  level: PssLevel;
  currentLevel: PssLevel;
  currentViolations: PodViolation[];
  targetViolations: PodViolation[];
  coverage: Coverage;
  packs: string[];
  drift: string[];
  state?: PolicyRecordState;
};

export type CniInfo = { name: string; enforcesPolicy: boolean };

export type NetpolTemplate = { pack: string; params?: Record<string, string> };

export type PolicyAssignment = {
  id: string;
  clusterId: string;
  namespace: string;
  kind: PolicyKind;
  pack: string;
  state: PolicyRecordState;
  labels?: Record<string, string>;
  templates?: NetpolTemplate[];
  appliedBy: string;
  appliedAt: string;
  updatedAt: string;
};

export type PolicyOverview = {
  clusterId: string;
  version: string;
  target: PssLevel;
  cni: CniInfo[];
  cniUnknown: boolean;
  truncated: boolean;
  namespaces: NamespacePolicy[];
  assignments: PolicyAssignment[];
  checkedAt: string;
};

export type PolicyPackInfo = {
  key: string;
  kind: PolicyKind;
  recommended: boolean;
  enforces?: PssLevel;
  denies: boolean;
  params: string[];
};

export type PolicyRequest = {
  namespace: string;
  pack: string;
  params?: Record<string, string>;
  acknowledgeViolations?: boolean;
  confirmNamespace?: string;
  previewToken?: string;
};

export type PolicyPreview = {
  namespace: string;
  pack: string;
  kind: PolicyKind;
  enforces?: PssLevel;
  denies: boolean;
  labels?: Record<string, string>;
  objects?: string[];
  warnings: string[];
  violations: PodViolation[];
  pods: number;
  truncated: boolean;
  cni: CniInfo[];
  cniUnknown: boolean;
  refused: boolean;
  needsAcknowledge: boolean;
  version?: string;
  token: string;
};

export type RevertRequest = { namespace: string; kind: PolicyKind; pack?: string };
