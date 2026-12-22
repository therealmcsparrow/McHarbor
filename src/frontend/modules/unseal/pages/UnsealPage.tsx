// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useState, type FormEvent } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { IconLock, IconLockOpen } from '@tabler/icons-react';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Spinner } from '@resources/components/ui/Spinner';
import { PERM } from '@core/auth/permissionKeys';
import { useAuth } from '@core/auth/useAuth';
import { usePermission } from '@core/auth/usePermission';
import { ShareForm } from '../components/ShareForm';
import { useSealStatus, useUnseal } from '../hooks/useSeal';

/** Seconds until `until`, never negative; the countdown re-renders it every second. */
function secondsLeft(until: string | undefined, now: number): number {
  if (!until) return 0;
  return Math.max(0, Math.ceil((Date.parse(until) - now) / 1000));
}

function formatCountdown(seconds: number): string {
  const m = Math.floor(seconds / 60);
  const s = seconds % 60;
  return `${m}:${String(s).padStart(2, '0')}`;
}

function useNow(active: boolean): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!active) return undefined;
    const id = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, [active]);
  return now;
}

export default function UnsealPage() {
  const { t } = useTranslation('unseal');
  const sealStatus = useSealStatus();
  const signedIn = useAuth((s) => s.isAuthenticated);
  const canManage = usePermission(PERM.SEAL_MANAGE);
  const asAdmin = signedIn && canManage;
  const unseal = useUnseal(asAdmin);
  const [useRecovery, setUseRecovery] = useState(false);
  const [value, setValue] = useState('');
  const lockedUntil = sealStatus.data?.lockedUntil;
  const now = useNow(Boolean(lockedUntil));
  // The anonymous lockout does not apply to a signed-in seal.manage user, so their form never counts down.
  const locked = asAdmin ? 0 : secondsLeft(lockedUntil, now);

  function submit(e: FormEvent) {
    e.preventDefault();
    if (!value || locked > 0) return;
    unseal.mutate(useRecovery ? { recoveryKey: value } : { passphrase: value }, {
      onSuccess: () => setValue(''),
    });
  }

  const sealed = sealStatus.data?.sealed === true;
  const shareMode = sealStatus.data?.mode === 'shamir';
  const shares = sealStatus.data?.shares;
  const lockNotice = locked > 0 && (
    <Alert variant="warning" description={t('page.locked', { time: formatCountdown(locked) })} />
  );
  // On an unsealed node an administrator may have asked the holders to approve a change.
  const approving = !sealed && shares?.purpose === 'approve' && !shares.complete;

  return (
    <div className="flex min-h-screen items-center justify-center overflow-y-auto bg-background">
      <div className="w-full max-w-md rounded-lg border border-border bg-card p-8 shadow-lg">
        <div className="mb-6 flex flex-col items-center text-center">
          {sealed ? (
            <IconLock className="mb-3 h-12 w-12 text-warning" aria-hidden="true" />
          ) : (
            <IconLockOpen className="mb-3 h-12 w-12 text-primary" aria-hidden="true" />
          )}
          <h1 className="text-xl font-semibold text-foreground">{t('page.title')}</h1>
          <p className="mt-2 text-sm text-muted-foreground">
            {sealed
              ? t('page.sealedDescription')
              : approving
                ? t('page.approveDescription')
                : t('page.notSealedDescription')}
          </p>
        </div>

        {sealStatus.isPending && (
          <div className="flex justify-center">
            <Spinner />
          </div>
        )}
        {sealStatus.isError && <Alert variant="destructive" description={sealStatus.error.message} />}

        {((sealed && shareMode && !useRecovery) || approving) && (
          <div className="space-y-4">
            {lockNotice}
            <ShareForm progress={shares} locked={locked > 0} />
            {sealed && (
              <Button type="button" variant="link" className="w-full" onClick={() => setUseRecovery(true)}>
                {t('page.useRecoveryKey')}
              </Button>
            )}
          </div>
        )}

        {sealed && (!shareMode || useRecovery) && (
          <form onSubmit={submit} className="space-y-4">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="unseal-credential">{useRecovery ? t('page.recoveryKey') : t('page.passphrase')}</Label>
              {useRecovery ? (
                <Input
                  id="unseal-credential"
                  variant="outline"
                  autoComplete="off"
                  spellCheck={false}
                  placeholder={t('page.recoveryPlaceholder')}
                  value={value}
                  onChange={(e) => setValue(e.target.value)}
                />
              ) : (
                <PasswordInput
                  id="unseal-credential"
                  autoComplete="current-password"
                  value={value}
                  onChange={(e) => setValue(e.target.value)}
                />
              )}
            </div>
            {lockNotice}
            {unseal.isError && <Alert variant="destructive" description={unseal.error.message} />}
            <Button type="submit" className="w-full" disabled={!value || locked > 0 || unseal.isPending}>
              {unseal.isPending ? t('page.unsealing') : t('page.submit')}
            </Button>
            <Button
              type="button"
              variant="link"
              className="w-full"
              onClick={() => {
                setUseRecovery((v) => !v);
                setValue('');
                unseal.reset();
              }}
            >
              {!useRecovery ? t('page.useRecoveryKey') : shareMode ? t('page.useShare') : t('page.usePassphrase')}
            </Button>
          </form>
        )}

        {sealStatus.data?.pairingCode && (
          <p className="mt-6 text-center text-sm text-muted-foreground">
            {t('nodes.yours', { code: sealStatus.data.pairingCode })}
          </p>
        )}

        {sealStatus.data && !sealed && (
          <div className="space-y-4">
            {unseal.isSuccess && <Alert variant="success" description={t('page.unsealed')} />}
            <Button asChild className="w-full">
              <Link to="/login">{t('page.signIn')}</Link>
            </Button>
          </div>
        )}
      </div>
    </div>
  );
}
