// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { CardSkeleton } from '@resources/components/ui/Skeleton';
import { usePasskeySettings, useSavePasskeySettings } from '../hooks/useManagePasskeys';

function hostOf(address: string): string {
  try {
    return new URL(address).hostname;
  } catch {
    return '';
  }
}

/** Security → Authentication: the web address passkeys are tied to. Empty turns them off. */
export function PasskeyAddressCard() {
  const { t } = useTranslation('passkeys');
  const { data: settings, isPending, isError, error, refetch } = usePasskeySettings();
  const save = useSavePasskeySettings();
  const [draft, setDraft] = useState<string | null>(null);

  if (isPending) return <CardSkeleton />;
  if (isError) return <ErrorState error={error} onRetry={() => void refetch()} />;

  const value = draft ?? settings.origin;
  const changed = value.trim() !== settings.origin;
  const strands = changed && settings.forHost > 0 && hostOf(value) !== settings.host;
  const here = window.location.origin;
  const offerHere = value !== here && window.location.protocol === 'https:';

  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate(value.trim(), { onSuccess: () => setDraft(null) });
  };

  return (
    <form className="mc-glass flex flex-col gap-4 rounded-lg p-6" onSubmit={submit}>
      <div>
        <h3 className="text-sm font-medium text-foreground">{t('address.title')}</h3>
        <p className="mt-1 text-sm text-muted-foreground">{t('address.description')}</p>
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="passkey-origin">{t('address.label')}</Label>
        <Input
          id="passkey-origin"
          type="url"
          autoComplete="off"
          placeholder={t('address.placeholder')}
          value={value}
          onChange={(e) => setDraft(e.target.value)}
        />
        <p className="text-xs text-muted-foreground">{t('address.help')}</p>
        {offerHere && (
          <Button type="button" variant="ghost" size="sm" className="self-start" onClick={() => setDraft(here)}>
            {t('address.useCurrent', { address: here })}
          </Button>
        )}
      </div>
      {strands && <Alert variant="warning">{t('address.strands', { count: settings.forHost })}</Alert>}
      {save.error && <Alert variant="destructive">{save.error.message}</Alert>}
      <Button
        type="submit"
        className="self-end"
        permission={PERM.SETTINGS_MANAGE}
        disabled={!changed || save.isPending}
      >
        {t('actions.save', { ns: 'common' })}
      </Button>
    </form>
  );
}
