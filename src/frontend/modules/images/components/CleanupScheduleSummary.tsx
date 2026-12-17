// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { StatusError } from '@resources/components/ui/StatusError';
import { useLocaleFormat } from '@resources/hooks/useLocaleFormat';
import { describeCron } from '@resources/utils/schedule';
import { formatBytes, formatDate } from '@resources/utils/format';
import type { CleanupSchedule } from '@resources/hooks/useImageCleanup';

type CleanupScheduleSummaryProps = {
  schedule: CleanupSchedule;
};

/** The saved schedule as an operator reads it: when it runs, when next, and what the last run did. */
export function CleanupScheduleSummary({ schedule }: CleanupScheduleSummaryProps) {
  const { t } = useTranslation('images');
  const { t: tc } = useTranslation('common');
  const prefs = useLocaleFormat();
  const result = schedule.lastResult;
  const failure = [result?.error ?? '', ...(result?.errors ?? [])].filter((line) => line !== '').join('\n');

  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 rounded-lg border border-border bg-background p-3 text-xs">
      <dt className="text-muted-foreground">{t('cleanup.summary.schedule')}</dt>
      <dd className="text-foreground">
        {schedule.enabled ? describeCron(schedule.cron, tc) : t('cleanup.summary.disabled')}
      </dd>
      <dt className="text-muted-foreground">{t('cleanup.summary.nextRun')}</dt>
      <dd className="text-foreground">
        {schedule.enabled && schedule.nextRunAt ? formatDate(schedule.nextRunAt, prefs) : '-'}
      </dd>
      <dt className="text-muted-foreground">{t('cleanup.summary.lastRun')}</dt>
      <dd className="flex items-center gap-1 text-foreground">
        {schedule.lastRunAt && result?.skipped === 'maintenance' ? (
          <span>
            {formatDate(schedule.lastRunAt, prefs)}
            {' - '}
            {t('cleanup.skipped.maintenance')}
          </span>
        ) : schedule.lastRunAt && result ? (
          <>
            <span>
              {formatDate(schedule.lastRunAt, prefs)}
              {' - '}
              {t('cleanup.summary.lastResult', { count: result.removed, size: formatBytes(result.bytesFreed) })}
            </span>
            <StatusError error={failure} title={t('cleanup.summary.errorTitle')} />
          </>
        ) : (
          t('cleanup.summary.never')
        )}
      </dd>
    </dl>
  );
}
