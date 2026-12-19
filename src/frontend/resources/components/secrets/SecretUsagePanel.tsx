// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconKey } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { PERM } from '@core/auth/permissionKeys';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { useSecretUsage } from '@resources/hooks/useSecrets';

type SecretUsagePanelProps = {
  resourceType: 'stack' | 'container' | 'workflow';
  resourceId: string;
  environmentId?: string | null;
};

/**
 * The resource-side view of the vault: which secrets this resource resolves, by name and field,
 * and which still run an older version. Names only; the route never returns a value.
 */
export function SecretUsagePanel({ resourceType, resourceId, environmentId }: SecretUsagePanelProps) {
  const { t } = useTranslation('secrets');
  const gate = usePermissionGate(PERM.SECRETS_VIEW, environmentId ?? undefined);
  const { data: usage = [], isError, error } = useSecretUsage(
    resourceType,
    gate.allowed ? resourceId : null,
    environmentId,
  );

  if (gate.denied) {
    return <p className="text-xs text-muted-foreground">{gate.reason}</p>;
  }
  if (isError) {
    return (
      <p role="alert" className="text-xs text-destructive">
        {error.message}
      </p>
    );
  }
  if (usage.length === 0) return null;

  const names = new Set(usage.map((u) => u.name));
  const stale = new Set(usage.filter((u) => u.stale).map((u) => u.name));

  return (
    <section className="space-y-2 rounded-lg border border-border bg-card p-3" aria-label={t('vaultUx.usage.label')}>
      <p className="flex items-center gap-2 text-sm text-foreground">
        <IconKey className="size-4 text-muted-foreground" aria-hidden="true" />
        {t(`vaultUx.usage.summary.${resourceType}`, { count: names.size })}
        {stale.size > 0 && <span className="text-warning">{t('vaultUx.usage.stale', { count: stale.size })}</span>}
      </p>
      <ul className="flex flex-wrap gap-1.5">
        {usage.map((u) => (
          <li key={`${u.secretId}/${u.field ?? ''}`}>
            <Badge variant={u.stale ? 'warning' : 'secondary'} className="font-mono">
              {u.field && u.field !== u.name ? `${u.field} → ${u.name}` : u.name}
            </Badge>
          </li>
        ))}
      </ul>
    </section>
  );
}
