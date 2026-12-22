// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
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
import { PERM } from '@core/auth/permissionKeys';
import { useWorkloadPolicyStepUp } from '../hooks/useWorkloadPolicies';

type WorkloadStepUpDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Called once the server has opened the step-up window. */
  onConfirmed: () => void;
  /** The sudo scope to open; the workload policy scope by default. */
  scope?: string;
  /** Overrides the explanation, for another action that needs a step-up. */
  description?: string;
  /** The permission that gates the confirm button. */
  permission?: string | string[];
};

/** Asks for the password or an authenticator code before a trust policy may change. */
export function WorkloadStepUpDialog({
  open: isOpen,
  onOpenChange,
  onConfirmed,
  scope,
  description,
  permission = PERM.API_KEYS_WORKLOAD_MANAGE,
}: WorkloadStepUpDialogProps) {
  const { t } = useTranslation('security');
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const stepUp = useWorkloadPolicyStepUp(scope);

  const closeDialog = (next: boolean) => {
    if (!next) {
      setPassword('');
      setTotpCode('');
      stepUp.reset();
    }
    onOpenChange(next);
  };

  const submit = () => {
    stepUp.mutate(
      { password: password || undefined, totpCode: totpCode || undefined },
      {
        onSuccess: () => {
          closeDialog(false);
          onConfirmed();
        },
      },
    );
  };

  return (
    <Dialog open={isOpen} onOpenChange={closeDialog}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>{t('workloadIdentity.stepUp.title')}</DialogTitle>
          <DialogDescription>{description ?? t('workloadIdentity.stepUp.description')}</DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-4">
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="workload-stepup-password">{t('workloadIdentity.stepUp.password')}</Label>
            <PasswordInput
              id="workload-stepup-password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="workload-stepup-totp">{t('workloadIdentity.stepUp.totp')}</Label>
            <Input
              id="workload-stepup-totp"
              inputMode="numeric"
              autoComplete="one-time-code"
              value={totpCode}
              onChange={(e) => setTotpCode(e.target.value)}
            />
            <p className="text-xs text-muted-foreground">{t('workloadIdentity.stepUp.totpHint')}</p>
          </div>
          {stepUp.error && <Alert variant="destructive">{stepUp.error.message}</Alert>}
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => closeDialog(false)}>
            {t('actions.cancel', { ns: 'common' })}
          </Button>
          <Button
            permission={permission}
            disabled={(password === '' && totpCode === '') || stepUp.isPending}
            onClick={submit}
          >
            {t('workloadIdentity.stepUp.confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
