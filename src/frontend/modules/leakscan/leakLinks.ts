// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { LeakFinding } from './hooks/useLeakscan';

/** The vault route that opens one secret's rotation dialog (the vault page reads `rotate`). */
export function rotateLink(secretId: string) {
  return `/security?tab=secrets&rotate=${encodeURIComponent(secretId)}`;
}

/**
 * The log viewer at a container log finding: that container (by id, which the viewer's selector
 * uses), opened on the window around the hit's timestamp with that line marked (`at`). The caller
 * switches to the finding's environment first. The viewer and its API keep their own gate
 * (containers.view).
 */
export function logLink(finding: LeakFinding) {
  const params = new URLSearchParams({ container: finding.resourceId || finding.resourceName });
  if (finding.location.timestamp) params.set('at', finding.location.timestamp);
  return `/logs?${params.toString()}`;
}
