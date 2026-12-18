// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** Must stay in step with adds_permissions in plugin.yaml and AddsPerms in backend/main.go. */
export const LOKI_PERM = {
  VIEW: 'loki.view',
  QUERY: 'loki.query',
  MANAGE: 'loki.manage',
  DELETE: 'loki.delete',
} as const;

/** Host keys the plugin consumes: the connect credential comes from the vault by name. */
export const VAULT_PERM = {
  VIEW: 'secrets.view',
  REVEAL: 'secrets.reveal',
} as const;
