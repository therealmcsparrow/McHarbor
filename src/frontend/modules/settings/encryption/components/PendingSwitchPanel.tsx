// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import type { EncryptionStatus } from '../hooks/useEncryption';
import { SwitchBackupDialog } from './SwitchBackupDialog';
import { SwitchJobCard } from './SwitchJobCard';
import { SwitchWithoutBackupDialog } from './SwitchWithoutBackupDialog';

export function PendingSwitchPanel({ enc }: { enc: EncryptionStatus }) {
  const { t } = useTranslation('encryption');
  const [dialog, setDialog] = useState<'backup' | 'noBackup' | null>(null);
  const job = enc.switch;
  const busy = job?.status === 'running' || enc.runActive;
  return (
    <section aria-labelledby="encryption-pending-title" className="space-y-3">
      {enc.pendingSwitch && (
        <>
          <h3 id="encryption-pending-title" className="text-sm font-semibold text-foreground">
            {t('pending.title')}
          </h3>
          <Alert variant="warning">
            <p>{t('pending.body')}</p>
            <p className="mt-2 font-medium">{t('pending.recommended')}</p>
          </Alert>
          <div className="flex flex-wrap gap-2">
            <Button permission={PERM.ENCRYPTION_ROTATE} disabled={busy} onClick={() => setDialog('backup')}>
              {t('pending.backupAction')}
            </Button>
            <Button
              variant="outline"
              permission={PERM.ENCRYPTION_ROTATE}
              disabled={busy}
              onClick={() => setDialog('noBackup')}
            >
              {t('pending.noBackupAction')}
            </Button>
          </div>
        </>
      )}
      {job && <SwitchJobCard job={job} pendingSwitch={enc.pendingSwitch} />}
      <SwitchBackupDialog open={dialog === 'backup'} onOpenChange={(next) => setDialog(next ? 'backup' : null)} />
      <SwitchWithoutBackupDialog
        open={dialog === 'noBackup'}
        onOpenChange={(next) => setDialog(next ? 'noBackup' : null)}
      />
    </section>
  );
}
