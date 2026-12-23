// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { usePermission } from '@core/auth/usePermission';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { CardSkeleton } from '@resources/components/ui/Skeleton';
import { useEncryptionStatus } from '../hooks/useEncryption';
import { EncryptionKeysTable } from './EncryptionKeysTable';
import { EncryptionRunCard } from './EncryptionRunCard';
import { EncryptionStatusCard } from './EncryptionStatusCard';
import { MasterKeyCard } from './MasterKeyCard';
import { PendingSwitchPanel } from './PendingSwitchPanel';
import { PreviousMasterCard } from './PreviousMasterCard';

export function EncryptionPanel() {
  const { t } = useTranslation('encryption');
  const canView = usePermission(PERM.SETTINGS_VIEW);
  const { data: enc, isPending, isError, error, refetch, isFetching } = useEncryptionStatus();

  return (
    <div className="space-y-6">
      <header className="space-y-1">
        <h2 className="text-base font-semibold text-foreground">{t('panel.title')}</h2>
        <p className="text-sm text-muted-foreground">{t('panel.intro')}</p>
      </header>
      {isPending && <CardSkeleton lines={5} />}
      {isError && (
        <ErrorState
          variant="card"
          title={t('panel.loadFailed')}
          error={error}
          onRetry={() => void refetch()}
          retrying={isFetching}
        />
      )}
      {enc && canView && (
        <>
          <EncryptionStatusCard enc={enc} />
          {(enc.pendingSwitch || enc.switch) && <PendingSwitchPanel enc={enc} />}
          <MasterKeyCard enc={enc} />
          <EncryptionKeysTable keys={enc.keys} />
          <EncryptionRunCard enc={enc} />
          <PreviousMasterCard enc={enc} />
        </>
      )}
    </div>
  );
}
