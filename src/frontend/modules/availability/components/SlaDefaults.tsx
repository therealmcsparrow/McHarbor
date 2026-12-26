// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { ALLOWANCE_FIGURES, percentText } from '@resources/utils/allowance';
import type { AvailabilitySubjectType } from '../hooks/useAvailability';
import type { SlaTarget } from '@resources/hooks/useSla';

type SlaDefaultsProps = {
  types: AvailabilitySubjectType[];
  targets: SlaTarget[];
  typeLabel: (type: string) => string;
  envId: string;
  onEdit: (subjectType: string) => void;
};

/** One default per workload type, which is the only target a pod can keep once it is replaced. */
export function SlaDefaults({ types, targets, typeLabel, envId, onEdit }: SlaDefaultsProps) {
  const { t } = useTranslation('availability');
  return (
    <section>
      <h2 className="text-lg font-semibold text-foreground">{t('sla.defaults')}</h2>
      <p className="mt-1 max-w-3xl text-sm text-muted-foreground">{t('sla.defaultsHint')}</p>
      <ul className="mt-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        {types.map(({ type }) => {
          const target = targets.find((x) => x.subjectType === type && x.subjectId === '');
          const figures = ALLOWANCE_FIGURES.map((key) => ({ key, value: target?.[`${key}Target`] })).filter(
            (f) => f.value !== null && f.value !== undefined,
          );
          return (
            <li key={type} className="mc-glass flex items-center justify-between gap-3 rounded-lg px-4 py-3">
              <div className="min-w-0">
                <p className="truncate font-medium text-foreground">{typeLabel(type)}</p>
                <p className="text-sm text-muted-foreground tabular-nums">
                  {figures.length === 0
                    ? t('sla.noDefault')
                    : figures
                        .map((f) => `${t(`allowance.${f.key}`, { ns: 'common' })} ${percentText(f.value ?? 0)}%`)
                        .join(', ')}
                </p>
              </div>
              <Button
                variant="outline"
                size="sm"
                permission={PERM.AVAILABILITY_MANAGE}
                permissionEnvironmentId={envId}
                aria-label={t('sla.setFor', { name: typeLabel(type) })}
                onClick={() => onEdit(type)}
              >
                {target ? t('sla.edit') : t('sla.set')}
              </Button>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
