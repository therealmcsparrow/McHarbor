// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { AllowanceFigurePicker, AllowanceRow, AllowanceTargetText } from '@resources/components/AllowanceRow';
import { StatusIndicator } from '@resources/components/ui/StatusIndicator';
import { pickAllowance, type AllowanceFigure } from '@resources/utils/allowance';
import { keyedByOccurrence } from '@resources/utils/listKeys';
import type { PublicComponent, PublicState, PublicStatus } from '../../hooks/useStatusPages';
import { DayStrip, PublicServiceDetail } from './PublicServiceDetail';

const TONE: Record<PublicState, 'success' | 'warning' | 'danger' | 'neutral'> = {
  operational: 'success',
  degraded: 'warning',
  outage: 'danger',
  unknown: 'neutral',
};

function useAllowanceHeadline(components: PublicComponent[], figure: AllowanceFigure): string | null {
  const { t } = useTranslation('statuspages');
  const withTarget = components.filter((c) => pickAllowance(c.sla, figure));
  if (withTarget.length === 0) return null;
  const over = withTarget.filter((c) => !pickAllowance(c.sla, figure)?.allowance.met);
  if (over.length === 0) return t('public.allWithin');
  return over.length === 1
    ? t('public.overOne', { name: over[0]?.name })
    : t('public.overMany', { n: over.length });
}

/** The services of a public page: allowances where targets are shown, thirty-day strips where they are not. */
export function PublicServices({ page }: { page: PublicStatus }) {
  const { t } = useTranslation('statuspages');
  const [figure, setFigure] = useState<AllowanceFigure>('uptime');
  const [openKey, setOpenKey] = useState<string | null>(null);
  const headline = useAllowanceHeadline(page.components, figure);
  const both =
    page.components.some((c) => c.sla?.uptime) && page.components.some((c) => c.sla?.availability);

  return (
    <section>
      {headline && (
        <div className="mb-4 flex flex-wrap items-end justify-between gap-x-10 gap-y-4">
          <div className="max-w-xl">
            <h2 className="text-lg font-semibold text-foreground">{headline}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{t('public.explain')}</p>
          </div>
          {both && <AllowanceFigurePicker value={figure} onChange={setFigure} />}
        </div>
      )}
      <ul className="mc-glass rounded-lg px-5">
        {keyedByOccurrence(page.components, (c) => c.name).map(({ key, item }) => {
          const picked = pickAllowance(item.sla, figure);
          return (
            <AllowanceRow
              key={key}
              name={item.name}
              meta={
                <>
                  <StatusIndicator tone={TONE[item.state]} label={t(`public.status.${item.state}`)} />
                  {picked && (
                    <span className="mt-0.5 block text-xs">
                      <AllowanceTargetText {...picked} />
                    </span>
                  )}
                </>
              }
              allowance={picked?.allowance ?? null}
              fallback={<DayStrip days={item.days} />}
              fallbackText={
                item.uptimePercent === null
                  ? t('public.noData')
                  : t('public.uptime', { percent: item.uptimePercent })
              }
              expanded={openKey === key}
              onToggle={() => setOpenKey((current) => (current === key ? null : key))}
            >
              <PublicServiceDetail component={item} />
            </AllowanceRow>
          );
        })}
      </ul>
    </section>
  );
}
