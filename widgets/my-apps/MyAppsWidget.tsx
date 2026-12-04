// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { IconApps } from '@tabler/icons-react';
import { parseHealth } from '@modules/containers/components/container-utils';
import { ContainerIcon } from '@resources/components/ContainerIcon';
import { useLinkedContainers, type LinkedContainer } from '@resources/hooks/useServiceLinks';
import type { WidgetTypeId } from '@modules/dashboard/widgets/registry';
import {
  ToneDot,
  WidgetBadge,
  WidgetEmpty,
  WidgetFooterLink,
  WidgetFrame,
  WidgetLoading,
  type Tone,
} from '@modules/dashboard/components/widget-kit';

const STATE_TONE: Record<string, Tone> = {
  running: 'success',
  restarting: 'warning',
  paused: 'warning',
  created: 'info',
  exited: 'danger',
  dead: 'critical',
};

const HEALTH_TONE: Record<string, Tone> = { healthy: 'success', starting: 'warning', unhealthy: 'danger' };

/** The health dot: a failing healthcheck outranks a running state; no healthcheck falls back to the state. */
export function appTone(app: Pick<LinkedContainer, 'state' | 'status'>): Tone {
  if (app.state === 'running') {
    const health = parseHealth(app.status);
    return health ? (HEALTH_TONE[health] ?? 'success') : 'success';
  }
  return STATE_TONE[app.state] ?? 'neutral';
}

export default function MyAppsWidget({ typeId: _typeId }: { colSpan: number; typeId: WidgetTypeId }) {
  const { t } = useTranslation('dashboard');
  const navigate = useNavigate();
  const { data: apps, isLoading } = useLinkedContainers();
  const tiles = apps.flatMap((app) => app.links.map((link) => ({ app, link })));
  const containerApps = apps.filter((app) => !app.source);
  const up = containerApps.filter((app) => appTone(app) === 'success').length;

  return (
    <WidgetFrame
      title={t('myAppsWidget.title')}
      badge={
        containerApps.length > 0 ? (
          <WidgetBadge tone={up === containerApps.length ? 'success' : 'neutral'}>
            {t('myAppsWidget.healthy', { up, total: containerApps.length })}
          </WidgetBadge>
        ) : undefined
      }
      footer={
        <>
          <span />
          <WidgetFooterLink label={t('myAppsWidget.viewAll')} onClick={() => void navigate('/containers')} />
        </>
      }
    >
      {isLoading ? (
        <WidgetLoading label={t('myAppsWidget.loading')} />
      ) : tiles.length === 0 ? (
        <WidgetEmpty
          icon={<IconApps className="size-5" aria-hidden="true" />}
          title={t('myAppsWidget.empty')}
          hint={t('myAppsWidget.emptyHint')}
        />
      ) : (
        <ul className="grid grid-cols-[repeat(auto-fill,minmax(5.5rem,1fr))] gap-2 overflow-y-auto p-1">
          {tiles.map(({ app, link }) => (
            <li key={`${app.id}-${link.url}`}>
              <a
                href={link.url}
                target="_blank"
                rel="noopener noreferrer"
                aria-label={
                  app.source
                    ? t('myAppsWidget.openLink', { name: link.name })
                    : t('myAppsWidget.open', { name: link.name, state: app.state })
                }
                className="flex flex-col items-center gap-1 rounded-md border border-border bg-card p-2 text-center hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring"
              >
                <span className="relative">
                  <ContainerIcon image={app.image} />
                  {!app.source && (
                    <span className="absolute -right-1 -bottom-1">
                      <ToneDot tone={appTone(app)} />
                    </span>
                  )}
                </span>
                <span className="w-full truncate text-xs font-medium">{link.name}</span>
                <span className="w-full truncate text-[10px] text-muted-foreground">
                  {app.source ? t(app.source.labelKey, { ns: app.source.labelNs }) : app.name}
                </span>
              </a>
            </li>
          ))}
        </ul>
      )}
    </WidgetFrame>
  );
}
