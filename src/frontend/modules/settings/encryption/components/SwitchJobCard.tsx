// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { IconAlertTriangle, IconCircleCheck } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import type { BackupCopy, SwitchJob } from '../hooks/useEncryption';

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

/** `pendingSwitch` says whether the install still waits for the switch, which tells what an interrupted job left behind. */
export function SwitchJobCard({ job, pendingSwitch }: { job: SwitchJob; pendingSwitch: boolean }) {
  const { t } = useTranslation('encryption');
  if (job.status === 'running') {
    return (
      <output className="flex items-center gap-2 text-sm text-foreground">
        <Spinner size="sm" decorative />
        {t('job.running')}
      </output>
    );
  }
  if (job.status === 'copying') {
    return (
      <output className="flex items-center gap-2 text-sm text-foreground">
        <Spinner size="sm" decorative />
        {t('job.copying', { id: job.backupId ?? '' })}
      </output>
    );
  }
  if (job.status === 'interrupted') {
    return (
      <Alert variant="warning" title={t('job.interrupted.title')}>
        {job.backupId
          ? t('job.interrupted.copying', { id: job.backupId })
          : pendingSwitch
            ? t('job.interrupted.notSwitched')
            : t('job.interrupted.switched')}
      </Alert>
    );
  }
  if (job.status === 'failed') {
    return (
      <Alert variant="destructive" title={t('job.failed')}>
        {failureText(job.code, t)}
      </Alert>
    );
  }
  const copies = job.backupId ? (job.copies ?? []) : [];
  return (
    <div className="space-y-2">
      <Alert variant="success">{job.backupId ? t('job.doneBackup', { id: job.backupId }) : t('job.done')}</Alert>
      {job.backupId && job.keptLocal && <Alert variant="warning">{t('job.keptLocal')}</Alert>}
      {copies.length > 0 && <BackupCopies copies={copies} />}
      {job.alreadySwitched && <Alert variant="info">{t('job.alreadySwitched')}</Alert>}
      {job.backupNotPreSwitch && <Alert variant="warning">{t('job.backupNotPreSwitch')}</Alert>}
    </div>
  );
}

function BackupCopies({ copies }: { copies: BackupCopy[] }) {
  const { t } = useTranslation('encryption');
  return (
    <ul aria-label={t('job.copies.label')} className="space-y-1 text-sm text-foreground">
      {copies.map((copy) => (
        <li key={copy.locationId} className="flex items-center gap-2">
          {copy.ok ? (
            <IconCircleCheck className="size-4 text-success" aria-hidden="true" />
          ) : (
            <IconAlertTriangle className="size-4 text-destructive" aria-hidden="true" />
          )}
          <span>{copy.ok ? t('job.copies.ok', { name: copy.name }) : t('job.copies.failed', { name: copy.name })}</span>
          {!copy.ok && <StatusError error={copy.error} title={t('job.copies.errorTitle', { name: copy.name })} />}
        </li>
      ))}
    </ul>
  );
}
