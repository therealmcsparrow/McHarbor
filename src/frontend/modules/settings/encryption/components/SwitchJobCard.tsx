// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Spinner } from '@resources/components/ui/Spinner';
import type { SwitchJob } from '../hooks/useEncryption';

function failureText(code: string | undefined, t: ReturnType<typeof useTranslation<'encryption'>>['t']): string {
  switch (code) {
    case 'err.encryption.not_pending_switch':
      return t('job.failure.not_pending_switch');
    case 'err.encryption.already_switched':
      return t('job.failure.already_switched');
    case 'err.encryption.switch_running':
      return t('job.failure.switch_running');
    case 'err.encryption.backup_unavailable':
      return t('job.failure.backup_unavailable');
    case 'err.encryption.backup_passphrase_required':
      return t('job.failure.backup_passphrase_required');
    case 'err.encryption.backup_passphrase_invalid':
      return t('job.failure.backup_passphrase_invalid');
    case 'err.encryption.backup_failed':
      return t('job.failure.backup_failed');
    default:
      return t('job.failure.generic');
  }
}

export function SwitchJobCard({ job }: { job: SwitchJob }) {
  const { t } = useTranslation('encryption');
  if (job.status === 'running') {
    return (
      <output className="flex items-center gap-2 text-sm text-foreground">
        <Spinner size="sm" decorative />
        {t('job.running')}
      </output>
    );
  }
  if (job.status === 'failed') {
    return (
      <Alert variant="destructive" title={t('job.failed')}>
        {failureText(job.code, t)}
      </Alert>
    );
  }
  return (
    <div className="space-y-2">
      <Alert variant="success">{job.backupId ? t('job.doneBackup', { id: job.backupId }) : t('job.done')}</Alert>
      {job.alreadySwitched && <Alert variant="info">{t('job.alreadySwitched')}</Alert>}
      {job.backupNotPreSwitch && <Alert variant="warning">{t('job.backupNotPreSwitch')}</Alert>}
    </div>
  );
}
