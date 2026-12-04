// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { MouseEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { useEnvironmentList } from '@resources/hooks/useEnvironmentList';
import type { WidgetTypeId } from '@modules/dashboard/widgets/registry';
import { cn } from '@resources/utils/cn';
import { MAP_HEIGHT, MAP_WIDTH, WORLD_PATH, partitionSites, type SiteHealth } from './siteMapModel';

const DOT_FILL: Record<SiteHealth, string> = {
  online: 'fill-success',
  offline: 'fill-danger',
  inactive: 'fill-neutral',
};

const DOT_BG: Record<SiteHealth, string> = {
  online: 'bg-success',
  offline: 'bg-danger',
  inactive: 'bg-neutral',
};

const HEALTH_ORDER: SiteHealth[] = ['online', 'offline', 'inactive'];

export default function SiteMapWidget({ typeId: _typeId }: { colSpan: number; typeId: WidgetTypeId }) {
  const { t } = useTranslation('dashboard');
  const navigate = useNavigate();
  const { data, isLoading, isError } = useEnvironmentList();

  if (isError) {
    return (
      <div className="flex h-full items-center justify-center px-4 text-sm text-muted-foreground">
        {t('siteMapWidget.unavailable')}
      </div>
    );
  }
  if (isLoading || !data) {
    return (
      <div className="flex h-full items-center justify-center px-4 text-sm text-muted-foreground">
        {t('siteMapWidget.loading')}
      </div>
    );
  }

  const { placed, unplaced } = partitionSites(data);

  return (
    <div className="flex h-full min-h-0 flex-col gap-2 px-3 pt-2 pb-2">
      <svg
        viewBox={`0 0 ${MAP_WIDTH} ${MAP_HEIGHT}`}
        className="min-h-0 w-full flex-1 rounded-md bg-muted/30"
        preserveAspectRatio="xMidYMid meet"
        aria-label={t('siteMapWidget.mapLabel', { count: placed.length })}
      >
        <path d={WORLD_PATH} className="fill-muted stroke-border" strokeWidth={0.4} />
        {placed.map((site) => {
          const healthText = t(`siteMapWidget.status.${site.health}`);
          const where = site.label ? ` (${site.label})` : '';
          const label = `${site.name}${where}: ${healthText}`;
          const href = `/environments/${site.id}`;
          return (
            <a
              key={site.id}
              href={href}
              aria-label={label}
              className="cursor-pointer outline-none [&:focus-visible>circle:last-child]:stroke-ring"
              onClick={(e: MouseEvent) => {
                e.preventDefault();
                void navigate(href);
              }}
            >
              <title>{label}</title>
              <circle cx={site.x} cy={site.y} r={5} className="fill-transparent" />
              <circle
                cx={site.x}
                cy={site.y}
                r={2.6}
                strokeWidth={0.8}
                className={cn('stroke-background', DOT_FILL[site.health])}
              />
            </a>
          );
        })}
      </svg>

      <div className="flex shrink-0 flex-wrap items-center justify-between gap-x-3 gap-y-1 text-xs text-muted-foreground">
        <ul className="flex flex-wrap gap-x-3" aria-label={t('siteMapWidget.legend')}>
          {HEALTH_ORDER.map((health) => (
            <li key={health} className="flex items-center gap-1">
              <span
                aria-hidden="true"
                className={cn('size-2 rounded-full', DOT_BG[health])}
              />
              {t(`siteMapWidget.status.${health}`)}
            </li>
          ))}
        </ul>
        {unplaced.length > 0 && (
          <p data-testid="site-map-unplaced">
            {t('siteMapWidget.unplaced', { count: unplaced.length })}: {unplaced.map((env) => env.name).join(', ')}
          </p>
        )}
        {placed.length === 0 && unplaced.length === 0 && <p>{t('siteMapWidget.empty')}</p>}
      </div>
    </div>
  );
}
