// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { useSealStepUp } from '../hooks/useSeal';

/** Opens the step-up window seal changes need; onConfirmed receives when it expires. */
export function StepUpDialog({
  open: isOpen,
  onOpenChange,
  onConfirmed,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onConfirmed: (expiresAt: number) => void;
}) {
  const { t } = useTranslation('unseal');
  const stepUp = useSealStepUp();
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const passwordId = useId();
  const totpId = useId();
  // The password must not linger in state for the next open.
  const handleOpenChange = (next: boolean) => {
    if (!next) {
      setPassword('');
      setTotpCode('');
      stepUp.reset();
    }
    onOpenChange(next);
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    stepUp.mutate(
      { password: password || undefined, totpCode: totpCode || undefined },
      {
        onSuccess: (res) => {
          setPassword('');
          setTotpCode('');
          onConfirmed(Date.parse(res.expiresAt));
        },
      },
    );
  };

  return (
    <Dialog open={isOpen} onOpenChange={handleOpenChange}>
      <DialogContent className="max-w-md">
        <form onSubmit={submit}>
          <DialogHeader>
            <DialogTitle>{t('stepUp.title')}</DialogTitle>
            <DialogDescription>{t('stepUp.description')}</DialogDescription>
          </DialogHeader>
          <div className="flex flex-col gap-4 py-4">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor={passwordId}>{t('stepUp.password')}</Label>
              <PasswordInput
                id={passwordId}
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor={totpId}>{t('stepUp.totp')}</Label>
              <Input
                id={totpId}
                inputMode="numeric"
                autoComplete="one-time-code"
                value={totpCode}
                onChange={(e) => setTotpCode(e.target.value)}
              />
            </div>
            {stepUp.isError && <Alert variant="destructive" description={stepUp.error.message} />}
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => handleOpenChange(false)}>
              {t('actions.cancel', { ns: 'common' })}
            </Button>
            <Button
              type="submit"
              permission={PERM.SEAL_MANAGE}
              disabled={(password === '' && totpCode === '') || stepUp.isPending}
            >
              {t('stepUp.submit')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
