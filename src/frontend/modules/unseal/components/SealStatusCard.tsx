// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { Card, CardContent, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { InfoRow } from '@resources/components/ui/InfoRow';
import { formatDate } from '@resources/utils/format';
import type { SealConfig } from '../hooks/useSeal';

export const STATE_VARIANT = { disabled: 'secondary', sealed: 'warning', unsealed: 'success' } as const;

export function SealStatusCard({ config }: { config: SealConfig }) {
  const { t } = useTranslation('unseal');
  const w = config.warnings;
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          {t('panel.status')}
          <Badge variant={STATE_VARIANT[config.state]}>{t(`state.${config.state}`)}</Badge>
        </CardTitle>
      </CardHeader>
      <CardContent className="space-y-4">
        {config.enabled ? (
          <>
            <InfoRow label={t('panel.mode')}>
              {config.mode === 'shamir'
                ? t('panel.sharesOf', { threshold: config.shareThreshold, count: config.shareCount })
                : t(`mode.${config.mode ?? 'passphrase'}`)}
            </InfoRow>
            <InfoRow label={t('panel.recoveryKey')}>
              {config.hasRecoveryKey ? t('panel.recoveryKeySet') : t('panel.recoveryKeyNone')}
            </InfoRow>
            <InfoRow label={t('panel.failedAttempts')}>{config.failedAttempts}</InfoRow>
            <ul className="space-y-1 text-sm text-muted-foreground">
              {config.envelopes
                .filter((e) => e.kind !== 'auto_file')
                .map((e) => (
                  <li key={`${e.kind}-${e.createdAt}`}>
                    {t('panel.envelope', {
                      kind: t(`kind.${e.kind}`),
                      created: formatDate(e.createdAt),
                      used: e.lastUsedAt ? formatDate(e.lastUsedAt) : t('panel.never'),
                    })}
                  </li>
                ))}
            </ul>
          </>
        ) : (
          <p className="text-sm text-muted-foreground">{t('panel.offDescription')}</p>
        )}
        {config.enabled && w.autoUnsealProblem && (
          <Alert
            variant="destructive"
            title={t('warning.autoTitle')}
            description={t(`warning.auto.${w.autoUnsealProblem}`)}
          />
        )}
        {config.enabled && w.autoUnsealUnchecked && <Alert variant="info" description={t('warning.autoUnchecked')} />}
        {config.enabled && w.keyMaterialConfigured && (
          <Alert variant="warning" description={t('warning.keyMaterial')} />
        )}
        {config.enabled && w.currentKeyExposed && <Alert variant="destructive" description={t('warning.currentKey')} />}
        {config.enabled && w.keyFilePresent && <Alert variant="warning" description={t('warning.keyFile')} />}
        {config.enabled && w.previousMasterHeld && <Alert variant="info" description={t('warning.previousMaster')} />}
        {config.enabled && w.dsnOutsideSeal && <Alert variant="info" description={t('warning.dsn')} />}
      </CardContent>
    </Card>
  );
}
