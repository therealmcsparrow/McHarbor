// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import type { BuildRunStatus } from '../hooks/useBuilds';

const variant: Record<BuildRunStatus, 'success' | 'destructive' | 'info' | 'secondary' | 'warning'> = {
  queued: 'secondary',
  running: 'info',
  succeeded: 'success',
  failed: 'destructive',
  cancelled: 'warning',
};

/** An empty state is a definition that has never run. */
export function BuildStatusBadge({ state }: { state: BuildRunStatus | '' }) {
  const { t } = useTranslation('images');
  if (state === '') return <Badge variant="secondary">{t('builds.status.never')}</Badge>;
  return <Badge variant={variant[state]}>{t(`builds.status.${state}`)}</Badge>;
}
