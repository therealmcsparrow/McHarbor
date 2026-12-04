// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import type { BalanceHostLoad, BalancePlan } from '../types-balance';

const pct = (value: number) => `${value.toFixed(0)}%`;

/** Why a host or a machine was left out, as the page words it; unknown codes show as is. */
export function useReasonText() {
  const { t } = useTranslation('vm');
  return (code: string, bridges?: string) => t(`balancing.reasons.${code}`, { bridges });
}

export function HostLoadTable({ plan, hostName }: { plan: BalancePlan; hostName: (id: string) => string }) {
  const { t } = useTranslation('vm');
  const reasonText = useReasonText();
  const after = new Map<string, BalanceHostLoad>(plan.hostsAfter.map((load) => [load.hostId, load]));

  return (
    <div className="overflow-x-auto">
      <table className="w-full text-sm">
        <thead className="text-left text-xs text-muted-foreground">
          <tr>
            <th className="py-1.5 pr-3 font-medium">{t('balancing.plan.hostColumns.host')}</th>
            <th className="py-1.5 pr-3 font-medium">{t('balancing.plan.hostColumns.cpu')}</th>
            <th className="py-1.5 pr-3 font-medium">{t('balancing.plan.hostColumns.memory')}</th>
            <th className="py-1.5 font-medium">{t('balancing.plan.hostColumns.load')}</th>
          </tr>
        </thead>
        <tbody>
          {plan.hosts.map((host) => {
            const now = plan.hostsBefore.find((load) => load.hostId === host.id);
            const next = after.get(host.id);
            return (
              <tr key={host.id} className="border-t border-border">
                <td className="py-1.5 pr-3">
                  {host.name || hostName(host.id)}
                  {!host.eligible && host.reason && (
                    <p className="text-xs text-muted-foreground">
                      {t('balancing.plan.hostLeftOut', { reason: reasonText(host.reason) })}
                    </p>
                  )}
                  {host.eligible && host.noTarget && host.reason && (
                    <p className="text-xs text-muted-foreground">
                      {t('balancing.plan.hostNoTarget', { reason: reasonText(host.reason) })}
                    </p>
                  )}
                </td>
                {now && next ? (
                  <>
                    <td className="py-1.5 pr-3">{pct(now.cpuPercent)}</td>
                    <td className="py-1.5 pr-3">{pct(now.memoryPercent)}</td>
                    <td className="py-1.5">
                      {pct(now.load)}
                      {next.load.toFixed(0) !== now.load.toFixed(0) && ` → ${pct(next.load)}`}
                    </td>
                  </>
                ) : (
                  <td colSpan={3} className="py-1.5 text-muted-foreground">
                    -
                  </td>
                )}
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

export function PlanNotes({ plan, vmName }: { plan: BalancePlan; vmName: (id: string) => string }) {
  const { t } = useTranslation('vm');
  const reasonText = useReasonText();

  return (
    <div className="space-y-4">
      {plan.noHistory.length > 0 && (
        <p className="text-xs text-muted-foreground">
          {t('balancing.plan.noHistory', { names: plan.noHistory.join(', ') })}
        </p>
      )}

      {plan.violations.length > 0 && (
        <section aria-label={t('balancing.plan.violations')} className="space-y-1">
          <h3 className="text-sm font-medium">{t('balancing.plan.violations')}</h3>
          <ul className="space-y-1 text-sm">
            {plan.violations.map((violation) => (
              <li key={`${violation.ruleId}-${violation.hostId ?? 'split'}`}>
                <Badge variant="warning">{violation.ruleName}</Badge>{' '}
                <span className="text-muted-foreground">
                  {t(`balancing.plan.violation.${violation.kind}`)} {violation.vmIds.map(vmName).join(', ')}
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}

      {plan.skipped.length > 0 && (
        <section aria-label={t('balancing.plan.skipped')} className="space-y-1">
          <h3 className="text-sm font-medium">{t('balancing.plan.skipped')}</h3>
          <ul className="space-y-1 text-sm text-muted-foreground">
            {plan.skipped.map((skip) => (
              <li key={skip.vmId}>
                {skip.vmName}:{' '}
                {/* The planner fills detail two ways: the missing bridge names for
                    network_missing, or the guest's own reason code for not_movable. */}
                {skip.reason === 'network_missing'
                  ? reasonText(skip.reason, skip.detail)
                  : reasonText(skip.detail || skip.reason)}
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
