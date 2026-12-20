// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { useSecretVersions } from '@resources/hooks/useSecrets';
import { formatDate } from '@resources/utils/format';
import type { Secret } from '../types';

/**
 * The secret's version history, metadata only: the current version, then each archived one with
 * the time a rotation replaced it. No value is fetched; revealing stays behind the reveal dialog.
 */
export function SecretVersionsTab({ secret }: { secret: Secret }) {
  const { t } = useTranslation('secrets');
  const { data: versions = [], isLoading, isError, error, refetch } = useSecretVersions(secret.id);

  if (isLoading) {
    return (
      <div className="flex justify-center py-4">
        <Spinner />
      </div>
    );
  }
  if (isError) {
    return <ErrorState error={error} onRetry={() => void refetch()} />;
  }
  return (
    <ul
      className="max-h-60 space-y-1 overflow-auto rounded border border-border p-2 text-xs"
      aria-label={t('vaultUx.detail.versions')}
    >
      <li className="font-medium text-foreground">{t('vaultUx.detail.versionCurrent', { version: secret.version })}</li>
      {versions.map((v) => (
        <li key={v.id} className="text-muted-foreground">
          {t('vaultUx.detail.versionReplaced', { version: v.version, date: formatDate(v.createdAt) })}
        </li>
      ))}
      {versions.length === 0 && <li className="text-muted-foreground">{t('vaultUx.detail.versionsEmpty')}</li>}
    </ul>
  );
}
