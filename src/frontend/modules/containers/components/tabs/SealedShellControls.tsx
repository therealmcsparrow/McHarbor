// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconLock, IconShieldExclamation } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { usePermission } from '@core/auth/usePermission';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { StepUpFields } from '@resources/components/secrets/StepUpFields';
import { useStepUp } from '@resources/hooks/useSecrets';

type SealedShellControlsProps = {
  environmentId?: string;
  disabled?: boolean;
  /** Called once the step-up window is open; the caller connects with root=true. */
  onRootShell: () => void;
};

/**
 * What the terminal says about a container that mounts a sealed secret volume: its shell runs as an
 * unprivileged user that cannot read the secrets, and root is a deliberate, audited step. The root
 * button is absent without secrets.mount.view; the server enforces the key and the step-up window anyway.
 */
export function SealedShellControls({ environmentId, disabled, onRootShell }: SealedShellControlsProps) {
  const { t } = useTranslation('secrets');
  const canRoot = usePermission(PERM.SECRETS_MOUNT_VIEW);
  const stepUp = useStepUp();
  const [asking, setAsking] = useState(false);
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');

  const dismiss = () => {
    setAsking(false);
    setPassword('');
    setTotpCode('');
    stepUp.reset();
  };

  const confirmStepUp = () => {
    if (stepUp.isPending) return;
    stepUp.mutate(
      { password: password || undefined, totpCode: totpCode || undefined },
      {
        onSuccess: () => {
          dismiss();
          onRootShell();
        },
      },
    );
  };

  return (
    <>
      <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
        <IconLock className="size-3.5" aria-hidden="true" />
        {t('sealed.terminal.unprivileged')}
      </span>
      {canRoot && (
        <Button
          variant="outline"
          disabled={disabled}
          permission={PERM.SECRETS_MOUNT_VIEW}
          permissionEnvironmentId={environmentId}
          onClick={() => setAsking(true)}
        >
          <IconShieldExclamation className="h-4 w-4" /> {t('sealed.terminal.openRoot')}
        </Button>
      )}
      <Dialog open={asking} onOpenChange={(next) => !next && dismiss()}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('sealed.terminal.rootTitle')}</DialogTitle>
            <DialogDescription>{t('sealed.terminal.rootDescription')}</DialogDescription>
          </DialogHeader>
          <StepUpFields password={password} totpCode={totpCode} onPassword={setPassword} onTotpCode={setTotpCode} />
          {stepUp.isError && (
            <p role="alert" className="text-xs break-words text-destructive">
              {stepUp.error.message}
            </p>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={dismiss}>
              {t('actions.cancel', { ns: 'common' })}
            </Button>
            <Button
              variant="destructive"
              disabled={(password === '' && totpCode === '') || stepUp.isPending}
              onClick={confirmStepUp}
            >
              {t('sealed.terminal.openRoot')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
