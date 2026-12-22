// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { Label } from '@resources/components/ui/Label';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { formatTime } from '@resources/utils/format';
import { useSubmitShare, type ShareProgress } from '../hooks/useSeal';

/** One holder enters one share; the field is emptied at once so the next holder never sees it. */
export function ShareForm({ progress, locked }: { progress?: ShareProgress; locked: boolean }) {
  const { t } = useTranslation('unseal');
  const submitShare = useSubmitShare();
  const [share, setShare] = useState('');
  const id = useId();

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!share.trim() || locked) return;
    submitShare.mutate(share.trim(), { onSuccess: () => setShare('') });
  };

  return (
    <form onSubmit={submit} className="space-y-4">
      <div className="flex flex-col gap-1.5">
        <Label htmlFor={id}>{t('page.share')}</Label>
        <PasswordInput
          id={id}
          autoComplete="off"
          spellCheck={false}
          placeholder={t('page.sharePlaceholder')}
          value={share}
          onChange={(e) => setShare(e.target.value)}
        />
      </div>
      {progress && (
        <Alert
          variant="info"
          description={t('page.shareProgress', {
            have: progress.have,
            need: progress.need,
            until: formatTime(progress.expiresAt),
          })}
        />
      )}
      {submitShare.isSuccess && <Alert variant="success" description={t('page.shareAccepted')} />}
      {submitShare.isError && <Alert variant="destructive" description={submitShare.error.message} />}
      <Button type="submit" className="w-full" disabled={!share.trim() || locked || submitShare.isPending}>
        {t('page.submitShare')}
      </Button>
    </form>
  );
}
