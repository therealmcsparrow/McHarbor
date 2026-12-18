// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ArgoApplication } from '../../gitops-types';

export type BadgeTone = 'success' | 'warning' | 'destructive' | 'info' | 'secondary';

export function syncTone(syncStatus: string): BadgeTone {
  if (syncStatus === 'Synced') return 'success';
  if (syncStatus === 'OutOfSync') return 'warning';
  return 'secondary';
}

export function healthTone(healthStatus: string): BadgeTone {
  switch (healthStatus) {
    case 'Healthy':
      return 'success';
    case 'Progressing':
      return 'info';
    case 'Degraded':
    case 'Missing':
      return 'destructive';
    case 'Suspended':
      return 'warning';
    default:
      return 'secondary';
  }
}

export function readyTone(ready: string): BadgeTone {
  if (ready === 'True') return 'success';
  if (ready === 'False') return 'destructive';
  return 'secondary';
}

/** A commit SHA is shortened; a branch, tag or chart version is kept whole. */
export function shortRevision(revision: string | undefined): string {
  if (!revision) return '';
  const sha = /^([0-9a-f]{40})$/i.exec(revision);
  if (sha) return revision.slice(0, 7);
  const ref = /^(.*@sha(?:1|256):)([0-9a-f]{12,})$/i.exec(revision);
  if (ref?.[1] && ref[2]) return `${ref[1]}${ref[2].slice(0, 7)}`;
  return revision;
}

/** The repository, then the path or chart within it. */
export function argoSource(app: ArgoApplication): string {
  const inRepo = app.chart || app.path || '';
  return inRepo ? `${app.repoUrl} · ${inRepo}` : app.repoUrl;
}

/** The phases Argo CD records for a failed operation. */
export function operationFailed(phase: string | undefined): boolean {
  return phase === 'Failed' || phase === 'Error';
}
