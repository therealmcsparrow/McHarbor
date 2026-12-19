// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconX } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Select } from '@resources/components/ui/Select';
import { StatusError } from '@resources/components/ui/StatusError';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { modeChangeConfirm, useSetRouteWafMode } from '../hooks/useWaf';
import { INGRESS_PERM } from '../permissions';
import type { WafExclusion, WafMode, WafOverview, WafRouteState } from '../types';
import { RemoveExclusionDialog } from './RemoveExclusionDialog';
import { WafModeDialog } from './WafModeDialog';
import { useExclusionLabel } from './wafLabels';

const MODES: WafMode[] = ['off', 'detect', 'block'];

type PendingMode = { route: WafRouteState; mode: WafMode; kind: 'switch' | 'down' };
type PendingRemoval = { exclusion: WafExclusion; address: string };

export function WafRoutesTable({ overview }: { overview: WafOverview }) {
  const { t } = useTranslation('ingress');
  const gate = usePermissionGate(INGRESS_PERM.WAF_MANAGE);
  const setMode = useSetRouteWafMode();
  const label = useExclusionLabel();
  const [pendingMode, setPendingMode] = useState<PendingMode | null>(null);
  const [pendingRemoval, setPendingRemoval] = useState<PendingRemoval | null>(null);
  const switchRequired = overview.installed && !overview.active;
  const canEnable = overview.imageAvailable || overview.active;

  const choose = (route: WafRouteState, mode: WafMode) => {
    if (mode === route.mode) return;
    const kind = modeChangeConfirm(route.mode, mode, switchRequired);
    if (kind) setPendingMode({ route, mode, kind });
    else setMode.mutate({ routeId: route.routeId, mode, confirm: false });
  };

  if (overview.routes.length === 0) {
    return <p className="text-sm text-muted-foreground">{t('waf.routes.empty')}</p>;
  }

  return (
    <>
      <table className="w-full text-sm">
        <thead className="text-left text-xs text-muted-foreground">
          <tr className="border-b border-border">
            <th className="py-2 pr-4 font-medium">{t('waf.routes.address')}</th>
            <th className="w-48 py-2 pr-4 font-medium">{t('waf.routes.mode')}</th>
            <th className="py-2 font-medium">{t('waf.routes.exclusions')}</th>
          </tr>
        </thead>
        <tbody>
          {overview.routes.map((route) => {
            const address = route.host + route.pathPrefix;
            return (
              <tr key={route.routeId} className="border-b border-border align-top last:border-0">
                <td className="py-2 pr-4 font-medium">
                  <div className="flex items-center gap-2">
                    {address}
                    <StatusError error={route.prefixConflict ? t('waf.routes.prefixConflict') : ''} title={address} />
                  </div>
                </td>
                <td className="py-2 pr-4">
                  <div title={gate.denied ? gate.reason : undefined}>
                    <Select
                      ariaLabel={t('waf.routes.modeLabel', { address })}
                      value={route.mode}
                      onChange={(v) => choose(route, v as WafMode)}
                      searchable={false}
                      disabled={gate.denied || setMode.isPending}
                      options={MODES.map((m) => ({
                        value: m,
                        label: t(`waf.mode.${m}`),
                        disabled: m !== 'off' && !canEnable,
                        disabledReason: m !== 'off' && !canEnable ? t('waf.imageUnavailable') : undefined,
                      }))}
                    />
                  </div>
                </td>
                <td className="py-2">
                  {route.exclusions.length === 0 ? (
                    <span className="text-muted-foreground">{t('waf.routes.none')}</span>
                  ) : (
                    <div className="flex flex-wrap gap-1">
                      {route.exclusions.map((ex) => (
                        <Badge key={ex.id} variant="outline" className="gap-1 pr-1">
                          {label(ex)}
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label={t('waf.exclusion.remove', { label: label(ex) })}
                            permission={INGRESS_PERM.WAF_MANAGE}
                            onClick={() => setPendingRemoval({ exclusion: ex, address })}
                          >
                            <IconX className="size-3" />
                          </Button>
                        </Badge>
                      ))}
                    </div>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      {pendingMode && (
        <WafModeDialog
          route={pendingMode.route}
          mode={pendingMode.mode}
          kind={pendingMode.kind}
          open
          onOpenChange={(next) => !next && setPendingMode(null)}
          onSuccess={() => setPendingMode(null)}
        />
      )}
      {pendingRemoval && (
        <RemoveExclusionDialog
          exclusion={pendingRemoval.exclusion}
          address={pendingRemoval.address}
          open
          onOpenChange={(next) => !next && setPendingRemoval(null)}
          onSuccess={() => setPendingRemoval(null)}
        />
      )}
    </>
  );
}
