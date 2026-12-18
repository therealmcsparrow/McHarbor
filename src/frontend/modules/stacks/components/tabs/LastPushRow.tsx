// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { StatusError } from '@resources/components/ui/StatusError';
import { formatDate } from '@resources/utils/format';
import { shortSha, type StackLastPush } from '../../hooks/useStackGitSource';

const VARIANT: Record<string, 'success' | 'destructive' | 'info' | 'secondary'> = {
  succeeded: 'success',
  failed: 'destructive',
  queued: 'info',
  running: 'info',
};

/** The newest push redeploy of the stack; a failed one keeps its message behind the error icon. */
export function LastPushRow({ lastPush }: { lastPush: StackLastPush }) {
  const { t } = useTranslation('gitops');
  return (
    <>
      <dt className="text-muted-foreground">{t('push.lastPush')}</dt>
      <dd className="flex flex-wrap items-center gap-2">
        <Badge variant={VARIANT[lastPush.status] ?? 'secondary'}>{t(`push.result.${lastPush.status}`)}</Badge>
        <span className="font-mono">{shortSha(lastPush.commit)}</span>
        {lastPush.finishedAt && <span className="text-muted-foreground">{formatDate(lastPush.finishedAt)}</span>}
        <StatusError error={lastPush.message} />
      </dd>
    </>
  );
}
