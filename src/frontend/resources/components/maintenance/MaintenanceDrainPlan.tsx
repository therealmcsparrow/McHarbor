// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { useDrainPlan } from '@resources/hooks/useMaintenance';
import { useSubjectLabel } from './MaintenanceDrainReport';

/** Previews what every plugin that can drain would move, before the operator commits to it. */
export function MaintenanceDrainPlan({ envId }: { envId: string }) {
  const { t } = useTranslation('environments');
  const label = useSubjectLabel();
  const plan = useDrainPlan(envId, true);

  if (plan.isPending) {
    return (
      <p className="flex items-center gap-2 text-xs text-muted-foreground">
        <Spinner decorative className="size-3.5" /> {t('maintenance.plan.loading')}
      </p>
    );
  }
  if (plan.isError) {
    return (
      <p role="alert" className="flex items-center gap-2 text-xs text-destructive">
        {t('maintenance.plan.failed')}
        <StatusError error={plan.error.message} />
      </p>
    );
  }
  const subjects = plan.data.subjects;
  if (subjects.length === 0) {
    return <p className="text-xs text-muted-foreground">{t('maintenance.plan.nothing')}</p>;
  }
  return (
    <div className="max-h-48 space-y-2 overflow-y-auto">
      {subjects.map((subject) => (
        <div key={subject.plugin + subject.subjectType} className="rounded-md border border-border p-2 text-xs">
          <div className="flex items-center gap-2 font-medium text-foreground">
            {label(subject.subjectType, subject.labelKey, subject.labelNs)}
            <StatusError error={subject.error} />
          </div>
          {subject.items.length === 0 && !subject.error && (
            <p className="text-muted-foreground">{t('maintenance.plan.empty')}</p>
          )}
          <ul className="mt-1 space-y-1">
            {subject.items.map((item) => (
              <li key={item.id} className="flex items-center gap-2 text-foreground">
                {item.name}
                {item.movable ? (
                  <Badge variant="success">{t('maintenance.plan.movable')}</Badge>
                ) : (
                  <>
                    <Badge variant="warning">{t('maintenance.plan.stays')}</Badge>
                    <StatusError error={item.reason} />
                  </>
                )}
              </li>
            ))}
          </ul>
        </div>
      ))}
    </div>
  );
}
