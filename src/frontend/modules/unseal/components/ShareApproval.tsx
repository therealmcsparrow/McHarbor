// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { useCancelShareSession, useSealStatus, useStartShareSession } from '../hooks/useSeal';

/**
 * The proof of a seal change in share mode: the holders are asked for their shares, and once enough were
 * entered `onSession` receives the id the server accepts once, from this administrator only.
 */
export function ShareApproval({ need, onSession }: { need: number; onSession: (id: string) => void }) {
  const { t } = useTranslation('unseal');
  const start = useStartShareSession();
  const cancel = useCancelShareSession();
  const { data: seal } = useSealStatus();
  const progress = seal?.shares?.purpose === 'approve' ? seal.shares : undefined;
  const failed = start.error ?? cancel.error;

  if (!progress) {
    return (
      <div className="flex flex-col gap-3">
        <p className="text-sm text-muted-foreground">{t('fields.askHint', { need })}</p>
        {failed && <Alert variant="destructive" description={failed.message} />}
        <Button
          type="button"
          variant="outline"
          className="self-start"
          permission={PERM.SEAL_MANAGE}
          disabled={start.isPending}
          onClick={() => start.mutate(undefined, { onSuccess: (session) => onSession(session.id ?? '') })}
        >
          {t('fields.askHolders')}
        </Button>
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-3">
      {progress.complete ? (
        <Alert variant="success" description={t('fields.complete')} />
      ) : (
        <Alert variant="info" description={t('fields.progress', { have: progress.have, need: progress.need })} />
      )}
      {failed && <Alert variant="destructive" description={failed.message} />}
      <Button
        type="button"
        variant="link"
        size="sm"
        className="self-start px-0"
        permission={PERM.SEAL_MANAGE}
        disabled={cancel.isPending}
        onClick={() => cancel.mutate(undefined, { onSuccess: () => onSession('') })}
      >
        {t('fields.cancelRequest')}
      </Button>
    </div>
  );
}
