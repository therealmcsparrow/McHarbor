// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPlus } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { CardSkeleton } from '@resources/components/ui/Skeleton';
import { usePasskeysAvailable } from '@resources/hooks/usePasskeys';
import { PasskeyCancelled } from '@resources/utils/webauthn';
import { useAddPasskey, usePasskeyList, useRemovePasskey, type Passkey } from '../hooks/useManagePasskeys';
import { PasskeyDialog } from './PasskeyDialog';
import { PasskeyRows } from './PasskeyRows';

const MAX_NAME = 64;

/** Profile → Security: sign in with a passkey instead of the password, and manage one's own. */
export function MyPasskeysSection() {
  const { t } = useTranslation('passkeys');
  const available = usePasskeysAvailable();
  const { data: items, isPending, isError, error, refetch } = usePasskeyList();
  const add = useAddPasskey();
  const remove = useRemovePasskey();
  const [adding, setAdding] = useState(false);
  const [label, setLabel] = useState('');
  const [removing, setRemoving] = useState<Passkey | null>(null);

  const messageOf = (err: Error | null) =>
    err ? (err instanceof PasskeyCancelled ? t('add.cancelled') : err.message) : undefined;
  const closeAdd = () => {
    setAdding(false);
    setLabel('');
    add.reset();
  };
  const closeRemove = () => {
    setRemoving(null);
    remove.reset();
  };

  return (
    <section className="mc-glass rounded-lg p-6">
      <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
        <div>
          <h3 className="text-sm font-semibold tracking-wider text-muted-foreground uppercase">{t('mine.title')}</h3>
          <p className="mt-1 text-sm text-muted-foreground">{t('mine.description')}</p>
        </div>
        <Button size="sm" disabled={!available} onClick={() => setAdding(true)}>
          <IconPlus className="size-4" aria-hidden="true" />
          {t('add.action')}
        </Button>
      </div>
      {!available && <p className="mb-4 text-sm text-muted-foreground">{t('mine.unavailable')}</p>}
      {isPending ? (
        <CardSkeleton />
      ) : isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : items.length > 0 ? (
        <PasskeyRows items={items} onRemove={setRemoving} />
      ) : (
        <p className="text-sm text-muted-foreground">{t('mine.empty')}</p>
      )}
      {adding && (
        <PasskeyDialog
          title={t('add.title')}
          description={t('add.description')}
          submitLabel={t('add.submit')}
          ready={label.trim() !== ''}
          busy={add.isPending}
          error={messageOf(add.error)}
          onClose={closeAdd}
          onSubmit={(proof) => add.mutate({ label: label.trim(), ...proof }, { onSuccess: closeAdd })}
        >
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="passkey-name">{t('add.name')}</Label>
            <Input
              id="passkey-name"
              autoComplete="off"
              maxLength={MAX_NAME}
              placeholder={t('add.namePlaceholder')}
              value={label}
              onChange={(e) => setLabel(e.target.value)}
            />
          </div>
        </PasskeyDialog>
      )}
      {removing && (
        <PasskeyDialog
          title={t('remove.title', { name: removing.name })}
          description={t('remove.description')}
          submitLabel={t('remove.submit')}
          destructive
          busy={remove.isPending}
          error={messageOf(remove.error)}
          onClose={closeRemove}
          onSubmit={(proof) => remove.mutate({ id: removing.id, ...proof }, { onSuccess: closeRemove })}
        />
      )}
    </section>
  );
}
