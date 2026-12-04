// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** Must stay in step with adds_permissions in plugin.yaml and AddsPerms in backend/main.go. */
export const PODMAN_PERM = {
  PODS_VIEW: 'podman.pods.view',
  PODS_MANAGE: 'podman.pods.manage',
  PODS_DELETE: 'podman.pods.delete',
  KUBE_MANAGE: 'podman.kube.manage',
  KUBE_DELETE: 'podman.kube.delete',
  QUADLETS_MANAGE: 'podman.quadlets.manage',
} as const;
