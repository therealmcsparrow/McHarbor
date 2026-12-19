// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { api, type PaginatedData } from '@core/api/client';
import { usePermission } from '@core/auth/usePermission';
import { PERM } from '@core/auth/permissionKeys';
import { Badge } from '@resources/components/ui/Badge';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { assertSuccess } from '@resources/utils/api-mutation';
import { formatDate } from '@resources/utils/format';

// The leak scan's own module owns the full finding type; the tab reads the few fields it shows.
type SecretLeak = {
  id: string;
  kind: string;
  class: 'leak' | 'delivered' | 'old_value';
  status: 'open' | 'acknowledged' | 'resolved';
  resourceName: string;
  secretVersion: number;
  lastSeen: string;
};

function useSecretLeaks(secretId: string | null, enabled: boolean) {
  return useQuery({
    queryKey: ['leakscan-findings', 'secret', secretId],
    queryFn: () =>
      api
        .get<PaginatedData<SecretLeak>>('/leakscan/findings', { secretId: secretId ?? '', per_page: '200' })
        .then((r) => assertSuccess(r)?.items ?? []),
    enabled: enabled && secretId !== null,
  });
}

/** The detail sheet's Leaks tab: where the leak scan saw this secret's value. */
export function SecretLeaksTab({ secretId }: { secretId: string | null }) {
  const { t } = useTranslation('secrets');
  const canView = usePermission(PERM.LEAKSCAN_VIEW);
  const leaks = useSecretLeaks(secretId, canView);

  if (!canView) {
    return (
      <p className="text-sm text-muted-foreground">
        {t('permission.requires', { ns: 'common', permission: PERM.LEAKSCAN_VIEW })}
      </p>
    );
  }
  if (leaks.isError) return <ErrorState error={leaks.error} onRetry={() => void leaks.refetch()} />;
  if (leaks.isLoading) {
    return (
      <div className="flex justify-center py-4">
        <Spinner />
      </div>
    );
  }
  const rows = leaks.data ?? [];
  return (
    <div className="space-y-3">
      {rows.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('vaultUx.detail.leaksEmpty')}</p>
      ) : (
        <ul className="divide-y divide-border text-sm">
          {rows.map((leak) => (
            <li key={leak.id} className="flex items-center justify-between gap-3 py-2">
              <span className="flex flex-col">
                <span className="text-foreground">{leak.resourceName}</span>
                <span className="text-xs text-muted-foreground">
                  {t(`kind.${leak.kind}`, { ns: 'leakscan' })} · {formatDate(leak.lastSeen)}
                </span>
              </span>
              <span className="flex gap-2">
                <Badge variant={leak.class === 'leak' ? 'destructive' : 'secondary'}>
                  {t(`class.${leak.class}`, { ns: 'leakscan' })}
                </Badge>
                <Badge variant="outline">{t(`status.${leak.status}`, { ns: 'leakscan' })}</Badge>
              </span>
            </li>
          ))}
        </ul>
      )}
      <Link to="/security/leaks" className="text-sm text-primary underline-offset-4 hover:underline">
        {t('vaultUx.detail.leaksOpen')}
      </Link>
    </div>
  );
}
