// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { AllowanceBar, AllowanceTargetText } from '@resources/components/AllowanceRow';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { ALLOWANCE_FIGURES, remainingText, usedText } from '@resources/utils/allowance';
import { cn } from '@resources/utils/cn';
import { allowancesOf, useSlaStatuses, useSlaTargets } from '../hooks/useSla';
import { SlaTargetDialog } from './SlaTargetDialog';

type SubjectSlaPanelProps = { envId: string; subjectType: string; subjectId: string };

/** The targets of the subject on screen and what is left of them, under its availability strip. */
export function SubjectSlaPanel({ envId, subjectType, subjectId }: SubjectSlaPanelProps) {
  const { t } = useTranslation('availability');
  const [editing, setEditing] = useState(false);
  const statuses = useSlaStatuses(envId, { type: subjectType, subjectId });
  const targets = useSlaTargets(envId);
  const standing = statuses.data?.items[0];
  const own = targets.data?.find((x) => x.subjectType === subjectType && x.subjectId === subjectId);
  const figures = standing ? allowancesOf(standing) : null;

  if (statuses.isError || targets.isError) {
    return <ErrorState title={t('sla.loadFailed')} error={statuses.error ?? targets.error} variant="inline" />;
  }

  return (
    <div className="border-t border-border pt-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm font-medium text-foreground">
          {t('sla.title')}{' '}
          <span className="font-normal text-muted-foreground">
            {standing?.source ? t(`sla.source.${standing.source}`) : t('sla.noTarget')}
          </span>
        </p>
        <Button
          variant="outline"
          size="sm"
          permission={PERM.AVAILABILITY_MANAGE}
          permissionEnvironmentId={envId}
          disabled={!targets.data}
          onClick={() => setEditing(true)}
        >
          {own ? t('sla.edit') : t('sla.set')}
        </Button>
      </div>
      {figures && (figures.uptime || figures.availability) && (
        <div className="mt-3 grid gap-x-8 gap-y-4 sm:grid-cols-2">
          {ALLOWANCE_FIGURES.map((figure) => {
            const allowance = figures[figure];
            return (
              allowance && (
                <div key={figure} className="space-y-1.5">
                  <div className="flex justify-between gap-3 text-sm">
                    <span className="text-muted-foreground">
                      <AllowanceTargetText allowance={allowance} figure={figure} />
                    </span>
                    <span className={cn('font-medium', allowance.met ? 'text-foreground' : 'text-destructive')}>
                      {remainingText(t, allowance)}
                    </span>
                  </div>
                  <AllowanceBar allowance={allowance} className="h-5" />
                  <p className="text-xs text-muted-foreground">{usedText(t, allowance)}</p>
                </div>
              )
            );
          })}
        </div>
      )}
      {editing && (
        <SlaTargetDialog
          target={own ?? { environmentId: envId, subjectType, subjectId, uptimeTarget: null, availabilityTarget: null }}
          exists={own !== undefined}
          title={t('sla.dialogTitle', { name: standing?.subjectName || subjectId })}
          onClose={() => setEditing(false)}
        />
      )}
    </div>
  );
}
