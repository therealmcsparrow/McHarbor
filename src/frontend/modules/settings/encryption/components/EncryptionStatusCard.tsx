// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import type { EncryptionStatus } from '../hooks/useEncryption';
import { useEncryptionLabels } from '../hooks/useEncryptionLabels';

export function EncryptionStatusCard({ enc }: { enc: EncryptionStatus }) {
  const { t } = useTranslation('encryption');
  const labels = useEncryptionLabels();
  return (
    <section aria-labelledby="encryption-status-title" className="space-y-3">
      <h3 id="encryption-status-title" className="text-sm font-semibold text-foreground">
        {t('status.title')}
      </h3>
      <dl className="grid gap-x-6 gap-y-2 text-sm sm:grid-cols-[max-content_1fr]">
        <dt className="text-muted-foreground">{t('status.ring')}</dt>
        <dd>
          <Badge variant={enc.ringLoaded ? 'success' : 'warning'}>
            {enc.ringLoaded ? t('status.ringActive') : t('status.ringInactive')}
          </Badge>
        </dd>
        <dt className="text-muted-foreground">{t('status.activeKey')}</dt>
        <dd className="font-mono break-all">{enc.activeKid || t('status.noActiveKey')}</dd>
        <dt className="text-muted-foreground">{t('status.masterSource')}</dt>
        <dd>{labels.source(enc.masterSource)}</dd>
      </dl>
      {enc.ringReason && (
        <Alert variant={enc.ringReason === 'key_check_failed' ? 'destructive' : 'info'}>
          {labels.ringReason(enc.ringReason)}
        </Alert>
      )}
      {enc.masterSource === 'datadir' && (
        <Alert variant="warning" title={t('keyFile.title')}>
          <p>{t('keyFile.body')}</p>
          <p className="mt-2">{t('keyFile.how')}</p>
        </Alert>
      )}
    </section>
  );
}
