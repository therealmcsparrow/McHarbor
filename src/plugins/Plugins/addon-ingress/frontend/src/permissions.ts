// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** Must stay in step with adds_permissions in plugin.yaml and AddsPerms in backend/main.go. */
export const INGRESS_PERM = {
  VIEW: 'ingress.view',
  MANAGE: 'ingress.manage',
  DELETE: 'ingress.delete',
  WAF_VIEW: 'ingress.waf.view',
  WAF_MANAGE: 'ingress.waf.manage',
} as const;
