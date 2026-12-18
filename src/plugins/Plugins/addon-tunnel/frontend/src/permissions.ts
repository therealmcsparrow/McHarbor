// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** Must stay in step with adds_permissions in plugin.yaml and AddsPerms in backend/main.go. */
export const TUNNEL_PERM = {
  VIEW: 'tunnel.view',
  MANAGE: 'tunnel.manage',
  DELETE: 'tunnel.delete',
} as const;

/** Host keys the plugin consumes: listing vault names, and having a value copied into a connector. */
export const SECRETS_PERM = {
  VIEW: 'secrets.view',
  REVEAL: 'secrets.reveal',
} as const;
