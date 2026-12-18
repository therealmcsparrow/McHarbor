// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconKey, IconRefresh } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { ProgressBar } from '@resources/components/ui/ProgressBar';
import { StatusError } from '@resources/components/ui/StatusError';
import { formatDate } from '@resources/utils/format';
import { blockKeyFor } from '../hooks/encryptionBlock';
import { useReencrypt, type EncryptionRun, type EncryptionStatus } from '../hooks/useEncryption';
import { useEncryptionLabels } from '../hooks/useEncryptionLabels';
import { RotateKeyDialog } from './RotateKeyDialog';

const BLOCKED_ID = 'encryption-actions-blocked';

function runVariant(run: EncryptionRun) {
  if (run.status === 'running') return 'info';
  return run.status === 'done' ? 'success' : 'destructive';
}

function RunDetails({ run, failedCount }: { run: EncryptionRun; failedCount: number }) {
  const { t } = useTranslation('encryption');
  const labels = useEncryptionLabels();
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <Badge variant={runVariant(run)}>{labels.runStatus(run.status)}</Badge>
        <span className="text-muted-foreground">{labels.runReason(run.reason)}</span>
        <span className="text-muted-foreground">{t('run.started', { when: formatDate(run.startedAt) })}</span>
        {run.finishedAt && (
          <span className="text-muted-foreground">{t('run.finished', { when: formatDate(run.finishedAt) })}</span>
        )}
      </div>
      <ProgressBar value={run.done} max={Math.max(run.total, 1)} aria-label={t('run.title')} />
      <p className="text-xs text-muted-foreground">{t('run.progress', { done: run.done, total: run.total })}</p>
      {failedCount > 0 && (
        <p className="flex items-center gap-1 text-sm text-destructive">
          {t('run.failures', { count: failedCount })}
          <StatusError
            error={run.firstFailedColumn ? t('run.firstFailure', { column: run.firstFailedColumn }) : undefined}
            title={t('run.failureTitle')}
            description={t('run.failureDescription')}
          />
        </p>
      )}
      {run.pluginUnconverted > 0 && (
        <p className="text-sm text-muted-foreground">{t('run.pluginUnconverted', { count: run.pluginUnconverted })}</p>
      )}
      {run.skippedTables > 0 && (
        <p className="text-sm text-muted-foreground">{t('run.skippedTables', { count: run.skippedTables })}</p>
      )}
    </div>
  );
}

export function EncryptionRunCard({ enc }: { enc: EncryptionStatus }) {
  const { t } = useTranslation('encryption');
  const [rotating, setRotating] = useState(false);
  const reencrypt = useReencrypt();
  const blockKey = blockKeyFor(enc);
  const describedBy = blockKey ? BLOCKED_ID : undefined;
  return (
    <section aria-labelledby="encryption-run-title" className="space-y-3">
      <h3 id="encryption-run-title" className="text-sm font-semibold text-foreground">
        {t('run.title')}
      </h3>
      {enc.latestRun ? (
        <RunDetails run={enc.latestRun} failedCount={enc.failedCount} />
      ) : (
        <p className="text-sm text-muted-foreground">{t('run.none')}</p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          variant="destructive"
          permission={PERM.ENCRYPTION_ROTATE}
          disabled={blockKey !== null}
          aria-describedby={describedBy}
          onClick={() => setRotating(true)}
        >
          <IconKey className="size-4" aria-hidden="true" />
          {t('actions.rotate')}
        </Button>
        <Button
          variant="outline"
          permission={PERM.ENCRYPTION_ROTATE}
          disabled={blockKey !== null || reencrypt.isPending}
          aria-describedby={describedBy}
          onClick={() => reencrypt.mutate()}
        >
          <IconRefresh className="size-4" aria-hidden="true" />
          {t('actions.reencrypt')}
        </Button>
      </div>
      {blockKey && (
        <p id={BLOCKED_ID} className="text-sm text-muted-foreground">
          {t(blockKey)}
        </p>
      )}
      <RotateKeyDialog open={rotating} onOpenChange={setRotating} />
    </section>
  );
}
