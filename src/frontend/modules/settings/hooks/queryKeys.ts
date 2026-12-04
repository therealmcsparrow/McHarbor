// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export const updatesKeys = {
  check: ['updates', 'check'] as const,
  self: ['updates', 'self'] as const,
  selfSettings: ['updates', 'self', 'settings'] as const,
  policies: ['updates', 'policies'] as const,
  runner: ['updates', 'runner'] as const,
  webhooks: ['updates', 'webhooks'] as const,
  // Nested under `policies` so every invalidation of updatesKeys.policies also refetches
  // open policy histories.
  history: (policyId: string) => ['updates', 'policies', policyId, 'history'] as const,
};
