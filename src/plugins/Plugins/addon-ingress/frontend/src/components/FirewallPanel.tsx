// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Select } from '@resources/components/ui/Select';
import { Spinner } from '@resources/components/ui/Spinner';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { formatDate } from '@resources/utils/format';
import { useWaf, useWafEvents } from '../hooks/useWaf';
import { INGRESS_PERM } from '../permissions';
import type { WafEvent } from '../types';
import { WafEventDialog } from './WafEventDialog';
import { WafRoutesTable } from './WafRoutesTable';
import { WafSettingsCard } from './WafSettingsCard';

const ALL = '__all__';

export function FirewallPanel() {
  const { t } = useTranslation('ingress');
  const view = usePermissionGate(INGRESS_PERM.WAF_VIEW);
  const waf = useWaf(!view.denied);
  const [routeFilter, setRouteFilter] = useState(ALL);
  const events = useWafEvents(!view.denied, routeFilter === ALL ? '' : routeFilter);
  const [selected, setSelected] = useState<WafEvent | null>(null);

  if (view.denied) return <p className="p-4 text-sm text-muted-foreground">{view.reason}</p>;
  if (waf.isLoading) return <Spinner />;
  if (waf.error || !waf.data) {
    return <ErrorState variant="inline" title={t('waf.title')} error={waf.error} onRetry={() => void waf.refetch()} />;
  }
  const overview = waf.data;
  const s = overview.settings;

  return (
    <div className="flex flex-col gap-4">
      <WafSettingsCard key={`${s.paranoiaLevel}-${s.inboundThreshold}-${s.requestBodyLimitMiB}`} overview={overview} />
      <Card>
        <CardHeader>
          <CardTitle>{t('waf.routes.title')}</CardTitle>
        </CardHeader>
        <CardContent>
          <WafRoutesTable overview={overview} />
        </CardContent>
      </Card>
      <Card>
        <CardHeader className="flex flex-row items-start justify-between gap-4">
          <div>
            <CardTitle>{t('waf.events.title')}</CardTitle>
            <CardDescription>{t('waf.events.retention')}</CardDescription>
          </div>
          <div className="w-64">
            <Select
              ariaLabel={t('waf.events.route')}
              value={routeFilter}
              onChange={setRouteFilter}
              options={[
                { value: ALL, label: t('waf.events.allRoutes') },
                ...overview.routes.map((r) => ({ value: r.routeId, label: r.host + r.pathPrefix })),
              ]}
            />
          </div>
        </CardHeader>
        <CardContent>
          {events.error && <ErrorState variant="inline" title={t('waf.events.title')} error={events.error} />}
          {!events.error && (events.data ?? []).length === 0 && (
            <p className="text-sm text-muted-foreground">{t('waf.events.empty')}</p>
          )}
          {(events.data ?? []).length > 0 && (
            <table className="w-full text-sm">
              <thead className="text-left text-xs text-muted-foreground">
                <tr className="border-b border-border">
                  <th className="py-2 pr-3 font-medium">{t('waf.events.time')}</th>
                  <th className="py-2 pr-3 font-medium">{t('waf.events.host')}</th>
                  <th className="py-2 pr-3 font-medium">{t('waf.events.path')}</th>
                  <th className="py-2 pr-3 font-medium">{t('waf.events.rule')}</th>
                  <th className="py-2 pr-3 font-medium">{t('waf.events.message')}</th>
                  <th className="py-2 font-medium">{t('waf.events.action')}</th>
                </tr>
              </thead>
              <tbody>
                {(events.data ?? []).map((ev) => (
                  <tr key={ev.id} className="border-b border-border last:border-0">
                    <td className="whitespace-nowrap py-2 pr-3 text-xs">{formatDate(ev.at)}</td>
                    <td className="py-2 pr-3">{ev.host}</td>
                    <td className="max-w-[16rem] truncate py-2 pr-3 font-mono text-xs" title={ev.path}>
                      {ev.path}
                    </td>
                    <td className="py-2 pr-3">
                      <Button
                        variant="link"
                        size="sm"
                        aria-label={t('waf.events.open', { rule: ev.ruleId })}
                        onClick={() => setSelected(ev)}
                      >
                        {ev.ruleId}
                      </Button>
                    </td>
                    <td className="py-2 pr-3">{ev.message}</td>
                    <td className="py-2">
                      <Badge variant={ev.action === 'blocked' ? 'destructive' : 'warning'}>
                        {t(ev.action === 'blocked' ? 'waf.events.blocked' : 'waf.events.detected')}
                      </Badge>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </CardContent>
      </Card>
      <WafEventDialog wafEvent={selected} onOpenChange={(next) => !next && setSelected(null)} />
    </div>
  );
}
