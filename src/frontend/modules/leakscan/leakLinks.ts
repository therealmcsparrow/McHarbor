// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { LeakFinding } from './hooks/useLeakscan';

/** The vault route that opens one secret's rotation dialog (the vault page reads `rotate`). */
export function rotateLink(secretId: string) {
  return `/security?tab=secrets&rotate=${encodeURIComponent(secretId)}`;
}

/**
 * The log viewer at a container log finding: that container (by id, which the viewer's selector
 * uses), filtered to the hit's second. The caller switches to the finding's environment first. The
 * viewer and its API keep their own gate (containers.view).
 */
export function logLink(finding: LeakFinding) {
  const params = new URLSearchParams({ container: finding.resourceId || finding.resourceName });
  if (finding.location.timestamp) params.set('q', finding.location.timestamp.slice(0, 19));
  return `/logs?${params.toString()}`;
}
