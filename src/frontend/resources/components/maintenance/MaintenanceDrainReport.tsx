// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { StatusError } from '@resources/components/ui/StatusError';
import type { DrainReport } from '@resources/hooks/useMaintenance';

/** Names a plugin's drain subject in the plugin's own language, falling back to the raw subject type. */
export function useSubjectLabel() {
  const { i18n } = useTranslation('environments');
  return (subjectType: string, labelKey: string, labelNs: string) => {
    const ns = labelNs || undefined;
    return labelKey && i18n.exists(labelKey, { ns }) ? i18n.t(labelKey, { ns }) : subjectType;
  };
}

/** What a drain moved and what it could not; a failed row's reason sits behind the error icon. */
export function MaintenanceDrainReport({ report, restore = false }: { report: DrainReport; restore?: boolean }) {
  const { t } = useTranslation('environments');
  const label = useSubjectLabel();
  return (
    <div className="space-y-3">
      <h4 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
        {t(restore ? 'maintenance.restore.title' : 'maintenance.report.title')}
      </h4>
      {report.subjects.length === 0 && <p className="text-sm text-muted-foreground">{t('maintenance.report.none')}</p>}
      {report.subjects.map((subject) => (
        <div key={subject.plugin + subject.subjectType} className="rounded-md border border-border p-3">
          <div className="flex items-center gap-2">
            <span className="text-sm font-medium text-foreground">
              {label(subject.subjectType, subject.labelKey, subject.labelNs)}
            </span>
            <Badge variant="outline">
              {restore
                ? t('maintenance.restore.restored', { count: subject.moved.length })
                : t('maintenance.report.moved', { count: subject.moved.length })}
            </Badge>
            {subject.failed.length > 0 && (
              <Badge variant="destructive">
                {restore
                  ? t('maintenance.restore.failed', { count: subject.failed.length })
                  : t('maintenance.report.failed', { count: subject.failed.length })}
              </Badge>
            )}
            <StatusError error={subject.error} />
          </div>
          <ul className="mt-2 space-y-1 text-sm">
            {subject.moved.map((item) => (
              <li key={`m-${item.id}`} className="text-foreground">
                {item.name}{' '}
                <span className="text-muted-foreground">{t('maintenance.report.to', { target: item.target })}</span>
              </li>
            ))}
            {subject.failed.map((item) => (
              <li key={`f-${item.id}`} className="flex items-center gap-2 text-foreground">
                {item.name}
                <StatusError error={item.reason} />
              </li>
            ))}
          </ul>
        </div>
      ))}
    </div>
  );
}
