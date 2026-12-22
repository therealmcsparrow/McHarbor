// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { CardSkeleton } from '@resources/components/ui/Skeleton';
import { usePasskeyList, useRemoveUserPasskey, type Passkey } from '../hooks/useManagePasskeys';
import { PasskeyRows } from './PasskeyRows';

/** A user's passkeys for an administrator, who can remove one when a device is lost. */
export function UserPasskeysCard({ userId }: { userId: string }) {
  const { t } = useTranslation('passkeys');
  const { data: items, isPending, isError, error, refetch } = usePasskeyList(userId);
  const remove = useRemoveUserPasskey(userId);
  const [removing, setRemoving] = useState<Passkey | null>(null);

  return (
    <section className="mc-glass rounded-lg p-6">
      <h3 className="text-sm font-medium text-foreground">{t('user.title')}</h3>
      <p className="mt-1 mb-4 text-sm text-muted-foreground">{t('user.description')}</p>
      {isPending ? (
        <CardSkeleton />
      ) : isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : items.length > 0 ? (
        <PasskeyRows items={items} permission={PERM.USERS_MANAGE} onRemove={setRemoving} />
      ) : (
        <p className="text-sm text-muted-foreground">{t('user.empty')}</p>
      )}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(next) => !next && setRemoving(null)}
        title={t('remove.title', { name: removing?.name ?? '' })}
        description={t('user.removeDescription')}
        confirmLabel={t('remove.submit')}
        permission={PERM.USERS_MANAGE}
        loading={remove.isPending}
        onConfirm={() => removing && remove.mutate(removing.id, { onSuccess: () => setRemoving(null) })}
      />
    </section>
  );
}
