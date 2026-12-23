// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { StatusError } from '@resources/components/ui/StatusError';
import { blockKeyFor } from '../hooks/encryptionBlock';
import { useReencrypt, type EncryptionStatus } from '../hooks/useEncryption';
import { useEncryptionLabels } from '../hooks/useEncryptionLabels';

const OLD_FORMAT_REASON = 'v1_values';
const BLOCKED_ID = 'encryption-previous-blocked';

export function PreviousMasterCard({ enc }: { enc: EncryptionStatus }) {
  const { t } = useTranslation('encryption');
  const labels = useEncryptionLabels();
  const reencrypt = useReencrypt();
  const previous = enc.previousMaster;
  const blockKey = blockKeyFor(enc);
  const counters = Object.entries(enc.legacyFingerprints).sort(([a], [b]) => a.localeCompare(b));
  return (
    <section aria-labelledby="encryption-previous-title" className="space-y-3">
      <h3 id="encryption-previous-title" className="text-sm font-semibold text-foreground">
        {t('previous.title')}
      </h3>
      <p className="text-sm text-muted-foreground">
        {previous.managed ? (
          t(previous.needed ? 'previous.managedNeeded' : 'previous.managedNotNeeded')
        ) : (
          <>
            {previous.configured ? t('previous.configured') : t('previous.notConfigured')}
            {' · '}
            {previous.needed ? t('previous.needed') : t('previous.notNeeded')}
          </>
        )}
      </p>
      {previous.reasons.includes(OLD_FORMAT_REASON) && blockKey && (
        <p id={BLOCKED_ID} className="text-sm text-muted-foreground">
          {t(blockKey)}
        </p>
      )}
      {previous.reasons.length > 0 && (
        <ul className="space-y-2 text-sm">
          {previous.reasons.map((reason) => (
            <li key={reason} className="flex flex-wrap items-center gap-2">
              <span>{labels.previousReason(reason)}</span>
              {reason === OLD_FORMAT_REASON && (
                <>
                  <StatusError
                    error={
                      previous.blockingColumn ? t('previous.blocking', { column: previous.blockingColumn }) : undefined
                    }
                    title={t('previous.blockingTitle')}
                    description={t('previous.blockingDescription')}
                  />
                  <Button
                    size="sm"
                    variant="outline"
                    permission={PERM.ENCRYPTION_ROTATE}
                    disabled={blockKey !== null || !previous.reencryptAvailable || reencrypt.isPending}
                    aria-describedby={blockKey ? BLOCKED_ID : undefined}
                    onClick={() => reencrypt.mutate()}
                  >
                    {t('actions.reencrypt')}
                  </Button>
                </>
              )}
            </li>
          ))}
        </ul>
      )}
      <div className="space-y-1">
        <h4 className="text-sm font-medium text-foreground">{t('legacy.title')}</h4>
        <p className="text-xs text-muted-foreground">{t('legacy.description')}</p>
        {counters.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('legacy.none')}</p>
        ) : (
          <ul className="space-y-1 text-sm">
            {counters.map(([column, count]) => (
              <li key={column} className="flex flex-wrap items-baseline gap-x-3">
                <span className="font-mono text-xs">{column}</span>
                <span className="text-muted-foreground">{t('legacy.count', { count })}</span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}
