// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { hostDiskLevel, useHostDiskStatus, type HostDiskLevel } from '@resources/hooks/useHostDiskStatus';
import { cn } from '@resources/utils/cn';
import { cssVars } from '@resources/utils/cssVars';
import { formatBytes } from '@resources/utils/format';

const BAR_TONE: Record<HostDiskLevel, string> = {
  normal: 'bg-primary',
  warning: 'bg-warning',
  critical: 'bg-danger',
};

const TEXT_TONE: Record<HostDiskLevel, string> = {
  normal: 'text-foreground',
  warning: 'text-warning',
  critical: 'text-danger',
};

type HostMountListProps = {
  envId: string;
  className?: string;
};

/**
 * Shares HostDiskStatus's query, so the list adds no request; each mount is coloured with
 * the same thresholds the host_fs_percent rules apply to it.
 */
export function HostMountList({ envId, className }: HostMountListProps) {
  const { t } = useTranslation('host');
  const { data, allowed } = useHostDiskStatus(envId);
  if (!allowed || !data || data.state !== 'ok') return null;

  const mounts = data.mounts ?? [];
  return (
    <section aria-label={t('diskStatus.mounts.label')} className={cn('space-y-2', className)}>
      <h4 className="text-xs font-medium text-muted-foreground">{t('diskStatus.mounts.title')}</h4>
      {mounts.length === 0 ? (
        <p className="text-xs text-muted-foreground">{t('diskStatus.mounts.empty')}</p>
      ) : (
        <ul className="space-y-2 text-xs">
          {mounts.map((m) => {
            const level = hostDiskLevel({ percent: m.percent, thresholds: data.thresholds });
            const percent = Math.max(0, Math.min(100, m.percent));
            return (
              <li key={m.path} className="space-y-0.5">
                <div className="flex items-baseline justify-between gap-2">
                  <span className="truncate font-mono text-foreground" title={m.path}>
                    {m.path} <span className="text-muted-foreground">{m.fstype}</span>
                  </span>
                  <span className={cn('shrink-0 tabular-nums', TEXT_TONE[level])}>
                    {t('diskStatus.usage', { percent: m.percent.toFixed(1), total: formatBytes(m.total) })}
                  </span>
                </div>
                <meter className="sr-only" aria-label={m.path} min={0} max={100} value={Math.round(percent)} />
                <div aria-hidden="true" className="h-1 overflow-hidden rounded-full bg-muted">
                  <div className={cn('h-full w-(--w)', BAR_TONE[level])} style={cssVars({ w: `${percent}%` })} />
                </div>
                {m.inodesTotal ? (
                  <div className="text-muted-foreground tabular-nums">
                    {t('diskStatus.mounts.inodes', { used: m.inodesUsed ?? 0, total: m.inodesTotal })}
                  </div>
                ) : null}
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
