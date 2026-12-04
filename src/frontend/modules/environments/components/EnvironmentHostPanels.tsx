// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo } from 'react';
import { IconDatabase, IconDeviceDesktop, IconTrash } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Tooltip, TooltipContent, TooltipTrigger } from '@resources/components/ui/Tooltip';
import { TooltipFocusTarget } from '@resources/components/ui/TooltipFocusTarget';
import { useEnvironmentCapabilities } from '@resources/hooks/useEnvironmentCapabilities';
import { HostDiskStatus } from '@resources/components/host/HostDiskStatus';
import { HostMountList } from '@resources/components/host/HostMountList';
import type { HostMetrics, PruneType } from '@core/types/docker';
import { cssVars } from '@resources/utils/cssVars';
import { splitBytes } from '@resources/utils/format';
import { PERM } from '@core/auth/permissionKeys';

const PRUNE_TYPES: PruneType[] = ['system', 'builder', 'volumes', 'images', 'containers', 'networks'];

export function DockerDiskPanel({
  metrics,
  t,
}: {
  metrics: HostMetrics;
  t: (key: string, options?: Record<string, unknown>) => string;
}) {
  const { disk } = metrics;
  const split = useMemo(() => splitBytes(disk.total), [disk.total]);

  const rows = useMemo(() => {
    const base = [
      { key: 'images', label: t('detail.host.disk.images'), value: disk.imagesSize },
      { key: 'volumes', label: t('detail.host.disk.volumes'), value: disk.volumesSize },
      { key: 'containers', label: t('detail.host.disk.containers'), value: disk.containersSize },
      { key: 'buildCache', label: t('detail.host.disk.buildCache'), value: disk.buildCacheSize },
    ];
    return base.sort((a, b) => b.value - a.value);
  }, [disk, t]);

  return (
    <div className="mc-glass rounded-xl p-4">
      <div className="mb-3 flex items-center justify-between">
        <div className="flex items-center gap-2 text-sm font-medium text-foreground">
          <IconDatabase className="h-4 w-4 text-muted-foreground" />
          {t('detail.host.disk.title')}
        </div>
        <div className="text-sm text-foreground tabular-nums">
          {parseFloat(split.value).toFixed(1)} <span className="text-xs text-muted-foreground">{split.unit}</span>
        </div>
      </div>
      <ul className="space-y-1.5 text-xs">
        {rows.map((r) => {
          const s = splitBytes(r.value);
          const pct = disk.total > 0 ? (r.value / disk.total) * 100 : 0;
          return (
            <li key={r.key} className="space-y-0.5">
              <div className="flex items-center justify-between text-muted-foreground">
                <span>{r.label}</span>
                <span className="text-foreground tabular-nums">
                  {parseFloat(s.value).toFixed(1)} {s.unit} · {pct.toFixed(1)}%
                </span>
              </div>
              <div className="h-1 overflow-hidden rounded-full bg-muted">
                <div className="h-full w-(--w) bg-primary/60" style={cssVars({ w: `${Math.min(100, pct)}%` })} />
              </div>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

export function HostFSPanel({
  envId,
  metrics,
  t,
}: {
  envId: string;
  metrics: HostMetrics;
  t: (key: string, options?: Record<string, unknown>) => string;
}) {
  const { hostFs } = metrics;

  return (
    <div className="mc-glass rounded-xl p-4">
      <div className="mb-3 flex items-center gap-2 text-sm font-medium text-foreground">
        <IconDeviceDesktop className="h-4 w-4 text-muted-foreground" />
        {t('detail.host.hostFs.title')}
      </div>
      {hostFs.path && (
        <div className="mb-2 text-xs text-muted-foreground">{t('detail.host.hostFs.path', { path: hostFs.path })}</div>
      )}
      <HostDiskStatus envId={envId} />
      <HostMountList envId={envId} className="mt-4" />
    </div>
  );
}

export function PrunePanel({
  envId,
  onPrune,
  busy,
  agentLimited,
  t,
}: {
  envId?: string;
  onPrune: (target: { type: PruneType; volumes: boolean }) => void;
  busy: boolean;
  agentLimited: boolean;
  t: (key: string, options?: Record<string, unknown>) => string;
}) {
  const capabilities = useEnvironmentCapabilities(envId);
  return (
    <div className="mc-glass rounded-xl p-4">
      <div className="mb-3 flex items-center gap-2 text-sm font-medium text-foreground">
        <IconTrash className="h-4 w-4 text-muted-foreground" />
        {t('detail.host.prune.title')}
      </div>
      <p className="mb-3 text-xs text-muted-foreground">
        {agentLimited ? t('detail.host.prune.agentLimited') : t('detail.host.prune.description')}
      </p>
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
        {PRUNE_TYPES.map((type) => {
          const destructive = type === 'volumes';
          if (type === 'builder' && !capabilities.buildCachePrune) {
            return (
              <Tooltip key={type}>
                <TooltipTrigger asChild>
                  <TooltipFocusTarget className="flex">
                    <Button variant="outline" size="sm" disabled aria-disabled="true" className="w-full justify-start">
                      <IconTrash className="mr-2 h-3.5 w-3.5 text-destructive" />
                      {t(`detail.host.prune.${type}.label`)}
                    </Button>
                  </TooltipFocusTarget>
                </TooltipTrigger>
                <TooltipContent>{t('runtime.buildPruneUnsupported')}</TooltipContent>
              </Tooltip>
            );
          }
          return (
            <Button
              permission={PERM.HOST_MANAGE}
              key={type}
              variant="outline"
              size="sm"
              disabled={busy || agentLimited}
              onClick={() => onPrune({ type, volumes: false })}
              className="justify-start"
            >
              <IconTrash className="mr-2 h-3.5 w-3.5 text-destructive" />
              {t(`detail.host.prune.${type}.label`)}
              {destructive && (
                <span className="ml-auto text-[10px] tracking-wide text-destructive uppercase">
                  {t('detail.host.prune.destructiveTag')}
                </span>
              )}
            </Button>
          );
        })}
        <Button
          permission={PERM.HOST_MANAGE}
          variant="destructive"
          size="sm"
          disabled={busy || agentLimited}
          onClick={() => onPrune({ type: 'system', volumes: true })}
          className="justify-start"
        >
          <IconTrash className="mr-2 h-3.5 w-3.5" />
          {t('detail.host.prune.system.withVolumesLabel')}
          <span className="ml-auto text-[10px] tracking-wide uppercase opacity-80">
            {t('detail.host.prune.destructiveTag')}
          </span>
        </Button>
      </div>
    </div>
  );
}
