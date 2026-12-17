// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { IconLock, IconTimeline } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { useEnvironmentStore } from '@resources/stores/environment';
import { ErrorState } from '@resources/components/ui/ErrorState';
import {
  useAvailabilitySubjects,
  useAvailabilityTimeline,
  type AvailabilitySubject,
} from '@modules/availability/hooks/useAvailability';
import { AvailabilityStrip } from '@modules/availability/components/AvailabilityStrip';
import type { WidgetTypeId } from '@modules/dashboard/widgets/registry';
import {
  ROW_HEIGHT,
  ToneDot,
  WidgetBadge,
  WidgetEmpty,
  WidgetFrame,
  WidgetList,
  WidgetLoading,
  WidgetRow,
  useFittedRows,
  type Tone,
} from '@modules/dashboard/components/widget-kit';

const TONE: Record<AvailabilitySubject['status'], Tone> = {
  up: 'success',
  degraded: 'warning',
  down: 'danger',
  unknown: 'neutral',
  gone: 'neutral',
};

/** Lowest 7-day availability first, so the subject worth a look is at the top; no data sorts last. */
function worstFirst(a: AvailabilitySubject, b: AvailabilitySubject): number {
  return (a.uptime7d ?? 101) - (b.uptime7d ?? 101);
}

function rounded(value: number): string {
  return String(Math.round(value * 10) / 10);
}

export default function StatusHistoryWidget({ typeId: _typeId }: { colSpan: number; typeId: WidgetTypeId }) {
  const { t } = useTranslation('dashboard');
  const envId = useEnvironmentStore((s) => s.currentId);
  const gate = usePermissionGate(PERM.AVAILABILITY_VIEW, envId ?? undefined);
  const subjects = useAvailabilitySubjects(envId, gate.allowed);
  const envTimeline = useAvailabilityTimeline(
    { envId, subjectType: 'environment', subjectId: envId ?? '' },
    '7d',
    gate.allowed,
  );
  const { ref, capacity } = useFittedRows(ROW_HEIGHT);

  const sorted = useMemo(
    () => (subjects.data?.items ?? []).filter((s) => s.subjectType !== 'environment').sort(worstFirst),
    [subjects.data],
  );
  const shown = sorted.slice(0, capacity);
  const remaining = sorted.length - shown.length;
  const down = sorted.filter((s) => s.status === 'down').length;

  return (
    <WidgetFrame
      title={t('statusHistoryWidget.title')}
      badge={
        down > 0 ? (
          <WidgetBadge tone="danger">{t('statusHistoryWidget.downCount', { count: down })}</WidgetBadge>
        ) : undefined
      }
      footer={remaining > 0 ? <span>{t('statusHistoryWidget.more', { count: remaining })}</span> : undefined}
    >
      {gate.denied ? (
        <WidgetEmpty icon={<IconLock className="size-5" aria-hidden="true" />} title={gate.reason} />
      ) : subjects.isLoading ? (
        <WidgetLoading label={t('loading')} />
      ) : subjects.isError ? (
        <ErrorState title={t('statusHistoryWidget.loadFailed')} error={subjects.error} variant="banner" />
      ) : sorted.length === 0 ? (
        <WidgetEmpty
          icon={<IconTimeline className="size-5" aria-hidden="true" />}
          title={t('statusHistoryWidget.noData')}
          hint={t('statusHistoryWidget.noDataHint')}
        />
      ) : (
        <>
          {envTimeline.data && (
            <div className="px-4 pb-2">
              <p className="mb-1 text-xs text-muted-foreground">{t('statusHistoryWidget.environment')}</p>
              <AvailabilityStrip buckets={envTimeline.data.buckets} range="7d" />
            </div>
          )}
          <WidgetList listRef={ref}>
            {shown.map((s) => (
              <li key={`${s.subjectType}:${s.subjectId}`}>
                <WidgetRow
                  leading={<ToneDot tone={TONE[s.status]} />}
                  title={s.subjectName || s.subjectId}
                  subtitle={s.groupKey || s.subjectType}
                  trailing={
                    <span className="text-sm font-semibold tabular-nums">
                      {s.uptime7d === null
                        ? t('statusHistoryWidget.noFigure')
                        : t('statusHistoryWidget.percent7d', { percent: rounded(s.uptime7d) })}
                    </span>
                  }
                />
              </li>
            ))}
          </WidgetList>
        </>
      )}
    </WidgetFrame>
  );
}
