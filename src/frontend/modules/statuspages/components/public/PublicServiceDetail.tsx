// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PlainButton } from '@resources/components/ui/PlainButton';
import { minutesText } from '@resources/utils/allowance';
import { cn } from '@resources/utils/cn';
import { cssVars } from '@resources/utils/cssVars';
import { formatDateCustom } from '@resources/utils/format';
import type { PublicComponent, PublicDay, PublicState } from '../../hooks/useStatusPages';

export const STATE_FILL: Record<PublicState, string> = {
  operational: 'bg-success',
  degraded: 'bg-warning',
  outage: 'bg-destructive',
  unknown: 'bg-muted',
};

/** Shape as well as colour tells a bad day apart, for anyone who cannot separate the two. */
const STATE_HEIGHT: Record<PublicState, string> = {
  operational: 'h-full',
  degraded: 'h-3/5',
  outage: 'h-1/4',
  unknown: 'h-full',
};

const dayLabel = (day: PublicDay) => formatDateCustom(`${day.date}T00:00:00`, { day: 'numeric', month: 'short' });

export function DayStrip({ days, className }: { days: PublicDay[]; className?: string }) {
  return (
    <span aria-hidden="true" className={cn('flex h-9 items-end gap-0.5', className)}>
      {days.map((day) => (
        <span key={day.date} className={cn('flex-1 rounded-xs', STATE_FILL[day.state], STATE_HEIGHT[day.state])} />
      ))}
    </span>
  );
}

function useDayText() {
  const { t } = useTranslation('statuspages');
  return (day: PublicDay): string => {
    if (day.state === 'unknown') return t('public.dayNoData');
    const parts = [
      day.downMinutes ? t('public.dayDown', { time: minutesText(t, day.downMinutes) }) : '',
      day.degradedMinutes ? t('public.dayDegraded', { time: minutesText(t, day.degradedMinutes) }) : '',
    ].filter(Boolean);
    if (parts.length > 0) return parts.join(', ');
    return day.state === 'operational' ? t('public.dayClean') : t(`public.status.${day.state}`);
  };
}

/** What a service row opens into: its thirty days, each selectable, and the days that had a disruption. */
export function PublicServiceDetail({ component }: { component: PublicComponent }) {
  const { t } = useTranslation('statuspages');
  const dayText = useDayText();
  // A few minutes offline leave a day "operational", but they still count against a target.
  const disrupted = component.days
    .filter(
      (day) =>
        day.state === 'degraded' || day.state === 'outage' || (day.downMinutes ?? 0) + (day.degradedMinutes ?? 0) > 0,
    )
    .reverse();
  const [picked, setPicked] = useState(() => disrupted[0]?.date ?? component.days.at(-1)?.date ?? '');
  const day = component.days.find((d) => d.date === picked);
  const most = Math.max(1, ...disrupted.map((d) => (d.downMinutes ?? 0) + (d.degradedMinutes ?? 0)));

  return (
    <div className="space-y-4">
      <div>
        <fieldset className="flex h-12 items-end gap-0.5" aria-label={t('public.window')}>
          {component.days.map((d) => (
            <PlainButton
              key={d.date}
              aria-pressed={d.date === picked}
              aria-label={`${dayLabel(d)}: ${dayText(d)}`}
              title={`${dayLabel(d)}: ${dayText(d)}`}
              onClick={() => setPicked(d.date)}
              className={cn(
                'flex h-full flex-1 items-end rounded-xs hover:bg-accent',
                d.date === picked && 'bg-accent ring-1 ring-foreground',
              )}
            >
              <span className={cn('w-full rounded-xs', STATE_FILL[d.state], STATE_HEIGHT[d.state])} />
            </PlainButton>
          ))}
        </fieldset>
        <p className="mt-2 text-sm text-foreground" aria-live="polite">
          {day && (
            <>
              <span className="font-medium">{dayLabel(day)}</span>{' '}
              <span className="text-muted-foreground">{dayText(day)}</span>
            </>
          )}
        </p>
      </div>
      {disrupted.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('public.noDisruptions')}</p>
      ) : (
        <div>
          <h3 className="text-sm font-medium text-foreground">{t('public.disruptedDays')}</h3>
          <ul className="mt-2 space-y-1">
            {disrupted.map((d) => (
              <li key={d.date} className="grid grid-cols-[4.5rem_minmax(0,1fr)] items-center gap-3 text-sm">
                <span className="text-muted-foreground tabular-nums">{dayLabel(d)}</span>
                <span className="flex items-center gap-3">
                  <DisruptionBar day={d} most={most} />
                  <span className="text-foreground tabular-nums">{dayText(d)}</span>
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

function DisruptionBar({ day, most }: { day: PublicDay; most: number }) {
  if (day.downMinutes === null || day.degradedMinutes === null) return null;
  const share = (day.downMinutes + day.degradedMinutes) / most;
  return (
    <span
      aria-hidden="true"
      style={cssVars({ w: `${Math.max(share * 10, 0.5)}rem` })}
      className={cn('hidden h-2 w-(--w) shrink-0 rounded-full sm:block', day.downMinutes > 0 ? 'bg-destructive' : 'bg-warning')}
    />
  );
}
