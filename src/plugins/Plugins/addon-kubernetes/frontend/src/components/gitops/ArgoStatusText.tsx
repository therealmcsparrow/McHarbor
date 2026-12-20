// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';

const KNOWN = {
  sync: ['Synced', 'OutOfSync', 'Unknown'],
  health: ['Healthy', 'Progressing', 'Degraded', 'Suspended', 'Missing', 'Unknown'],
  phase: ['Running', 'Succeeded', 'Failed', 'Error', 'Terminating'],
} as const;

type Props = { group: keyof typeof KNOWN; value: string };

/** An Argo CD status in the operator's language; a value Argo CD adds later shows as it arrived. */
export function ArgoStatusText({ group, value }: Props) {
  const { t } = useTranslation('kubernetes');
  const known: readonly string[] = KNOWN[group];
  return <>{known.includes(value) ? t(`gitops.argo.${group}.${value}`) : value}</>;
}
