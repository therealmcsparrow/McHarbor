// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/**
 * Mirrors `modules/secrets/model.go`. Note what is absent: there is no value
 * field on `Secret`, because there is none on the Go type either. A list or
 * detail response structurally cannot carry a credential, and this type says
 * so on the client side too.
 */
export type Secret = {
  id: string;
  name: string;
  description?: string;
  kind: SecretKind;
  group?: string;
  scope: SecretScope;
  environmentId?: string;
  stackName?: string;
  version: number;
  generated: boolean;
  system: boolean;
  originModule?: string;
  lastUsedAt?: string;
  lastRevealedAt?: string;
  createdBy?: string;
  createdByName?: string;
  environmentName?: string;
  createdAt: string;
  updatedAt: string;
  referenceCount: number;
  autoApply: boolean;
  staleCount: number;
  /** Nothing references it and nothing has read it for 90 days (core/secrets UnusedAfter). */
  unused?: boolean;
  tags?: string[];
  /** The credential's own end date, RFC 3339. */
  expiresAt?: string;
  rotateEveryDays?: number;
  /** When the current value took over: the last rotation or rollback, else creation. */
  rotatedAt?: string;
  /** rotatedAt plus rotateEveryDays; computed by the server. */
  rotationDueAt?: string;
  /** Present only when the secret has a policy of its own (core/secrets PolicySummary). */
  policy?: SecretPolicySummary;
  /** Moved to another folder while in use and not reviewed since (core/secrets MoveReview). */
  moveReview?: boolean;
};

/** The open flag of a secret moved to another folder while resources referenced it. */
export type SecretMoveReview = {
  secretId: string;
  fromFolder: string;
  toFolder: string;
  referenceCount: number;
  movedBy: string;
  movedAt: string;
};

/** How a secret may be revealed: as RBAC allows, never, or with a second person's approval. */
export type SecretRevealMode = 'default' | 'never' | 'two_person';

export type SecretOnExpiry = 'warn' | 'block';

export type SecretPolicyPrincipal = { type: 'role' | 'user'; id: string };

/** The settable half of a per-secret policy; a null principal list does not narrow. */
export type SecretPolicySpec = {
  revealMode: SecretRevealMode;
  revealApprovers: number;
  revealPrincipals: SecretPolicyPrincipal[] | null;
  usePrincipals: SecretPolicyPrincipal[] | null;
  onExpiry: SecretOnExpiry;
};

/** GET /api/secrets/{id}/policy: the policy in force and any loosening held for approval. */
export type SecretPolicy = SecretPolicySpec & {
  secretId: string;
  pending?: SecretPolicySpec;
  pendingApprovalId?: string;
  updatedBy?: string;
  updatedAt?: string;
};

/** What a list row says about a non-default policy: counts, never principal ids. */
export type SecretPolicySummary = {
  revealMode: SecretRevealMode;
  revealApprovers: number;
  onExpiry: SecretOnExpiry;
  revealPrincipals: number;
  usePrincipals: number;
  pending: boolean;
};

/** PUT /api/secrets/{id}/policy: applied at once, or held with an approval id. */
export type SecretPolicyResult = {
  policy: SecretPolicy;
  applied: boolean;
  approvalId?: string;
  expiresAt?: string;
};

/** POST /api/secrets/{id}/reveal-requests (202). */
export type RevealRequestResult = { approvalId: string; expiresAt: string };

/** One node of the folder tree (GET /api/secrets/folders). */
export type SecretFolder = {
  path: string;
  explicit: boolean;
  hasGrants: boolean;
  restricted: boolean;
  secretCount: number;
  canManage: boolean;
};

export type SecretFolderAction = 'view' | 'use' | 'manage' | 'reveal';

export const SECRET_FOLDER_ACTIONS: SecretFolderAction[] = ['view', 'use', 'manage', 'reveal'];

/** One folder grant: a role or a user may take one action in the folder. */
export type SecretFolderGrant = {
  principalType: 'role' | 'user';
  principalId: string;
  action: SecretFolderAction;
  principalName?: string;
};

export type SecretBulkInput = {
  ids: string[];
  folder?: string;
  addTags?: string[];
  removeTags?: string[];
};

export type SecretBulkResult = {
  updated: string[];
  skipped: { id: string; reason: string }[];
};

/** One secret a resource uses, seen from the resource. Names only. */
export type SecretUsage = {
  secretId: string;
  name: string;
  scope: SecretScope;
  field?: string;
  appliedVersion: number;
  currentVersion: number;
  stale: boolean;
};

/** Installation-wide vault settings (GET/PUT /api/secrets/settings). */
export type VaultSettings = {
  soloReveal: boolean;
};

export type SecretScope = 'global' | 'environment' | 'stack' | 'application';

export type PatchSecretInput = {
  id: string;
  description?: string;
  kind?: SecretKind;
  group?: string;
  autoApply?: boolean;
  /** A date (YYYY-MM-DD); "" clears it. */
  expiresAt?: string;
  /** 0 clears it. */
  rotateEveryDays?: number;
  tags?: string[];
};

export const SECRET_SCOPES: SecretScope[] = ['global', 'environment', 'stack', 'application'];

/** Scopes that also need secrets.manage_global; requireGlobalAuthority in core/secrets/service.go refuses them otherwise. */
export const SECRET_ELEVATED_SCOPES: SecretScope[] = ['global', 'application'];

export type SecretKind = 'env' | 'password' | 'token' | 'cert' | 'private_key' | 'kubeconfig' | 'ssh_key' | 'json';

export const SECRET_KINDS: SecretKind[] = [
  'env',
  'password',
  'token',
  'cert',
  'private_key',
  'kubeconfig',
  'ssh_key',
  'json',
];

export type SecretReference = {
  id: string;
  secretId: string;
  resourceType: string;
  resourceId: string;
  resourceName?: string;
  environmentId?: string;
  field?: string;
  appliedVersion: number;
  createdAt: string;
};

/** One archived value of a secret, metadata only: the version it was and when a rotation replaced it. */
export type SecretVersion = {
  id: string;
  secretId: string;
  version: number;
  rotatedBy?: string;
  createdAt: string;
};

export type SecretImpactResource = {
  resourceType: string;
  resourceId: string;
  resourceName: string;
  environmentId?: string;
  fields: string[];
  appliedVersion: number;
  stale: boolean;
  missing: boolean;
  supersededIds?: string[];
  supported: boolean;
};

export type SecretImpact = {
  secretId: string;
  secretName: string;
  version: number;
  autoApply: boolean;
  resources: SecretImpactResource[];
  staleCount: number;
  missingCount: number;
  prunableCount: number;
};

export type SecretApplyResult = {
  resourceType: string;
  resourceId: string;
  resourceName: string;
  status: SecretApplyStatus;
};

export type SecretApplyStatus = 'applied' | 'failed' | 'unsupported';

/** The response shape of the four endpoints that return a plaintext value. */
export type SecretValueResponse = {
  secret?: Secret;
  value: string;
};

export type CreateSecretInput = {
  name: string;
  description?: string;
  kind: SecretKind;
  group?: string;
  scope: SecretScope;
  environmentId?: string | null;
  stackName?: string | null;
  value?: string;
  generate?: boolean;
  generateLength?: number;
  autoApply?: boolean;
  expiresAt?: string;
  rotateEveryDays?: number;
  tags?: string[];
};

export type ApplySecretInput = {
  id: string;
  resources?: { resourceType: string; resourceId: string }[];
};

export type RotateSecretInput = {
  id: string;
  value?: string;
  generate?: boolean;
  generateLength?: number;
};

/** Builds the `${secret:NAME}` reference text for a secret. */
export function secretReference(itemName: string): string {
  return `\${secret:${itemName}}`;
}
