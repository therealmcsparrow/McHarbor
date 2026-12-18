// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';

/** Shown before any write: a running container may hold these files open or overwrite them. */
export function RunningContainersWarning({ names }: { names: string[] }) {
  const { t } = useTranslation('volumes');
  if (names.length === 0) return null;
  return <Alert variant="warning">{t('files.runningWarning', { names: names.join(', ') })}</Alert>;
}
