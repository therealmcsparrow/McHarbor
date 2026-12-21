// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Spinner } from '@resources/components/ui/Spinner';
import { Switch } from '@resources/components/ui/Switch';
import { Tooltip, TooltipContent, TooltipTrigger } from '@resources/components/ui/Tooltip';
import { PERM } from '@core/auth/permissionKeys';
import { BackupKeyPanel } from '@resources/components/secrets/BackupKeyPanel';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { useSecretSettings, useStepUp, useUpdateSecretSettings } from '@resources/hooks/useSecrets';

/**
 * Security → Secrets → Settings: the solo-reveal switch. Turning it on asks for a step-up first,
 * because it removes the second person from a reveal; turning it off needs none.
 */
export function SecretSettingsTab() {
  const { t } = useTranslation('secrets');
  const gate = usePermissionGate(PERM.SECRETS_MANAGE_GLOBAL);
  const { data: settings, isLoading, isError, error, refetch } = useSecretSettings();
  const update = useUpdateSecretSettings();
  const stepUp = useStepUp();
  const ids = useId();
  const [confirming, setConfirming] = useState(false);
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');

  const closeConfirm = () => {
    setConfirming(false);
    setPassword('');
    setTotpCode('');
    stepUp.reset();
    update.reset();
  };

  const turnOn = () => {
    if (stepUp.isPending || update.isPending) return;
    stepUp.mutate(
      { password: password || undefined, totpCode: totpCode || undefined },
      { onSuccess: () => update.mutate({ soloReveal: true }, { onSuccess: closeConfirm }) },
    );
  };

  if (isLoading) {
    return (
      <div className="flex justify-center py-8">
        <Spinner />
      </div>
    );
  }
  if (isError) return <ErrorState error={error} onRetry={() => void refetch()} />;

  const solo = settings?.soloReveal === true;
  const failure = stepUp.error ?? update.error;

  return (
    <div className="max-w-2xl space-y-4">
      <div className="flex items-start justify-between gap-6 rounded-lg border border-border bg-card p-4">
        <div className="space-y-1">
          <p className="text-sm font-medium text-foreground">{t('vaultUx.settings.soloTitle')}</p>
          <p className="text-sm text-muted-foreground">{t('vaultUx.settings.soloSentence')}</p>
          <p className="text-xs text-muted-foreground">{t('vaultUx.settings.soloDetail')}</p>
        </div>
        <Tooltip>
          <TooltipTrigger asChild>
            <span>
              <Switch
                checked={solo}
                disabled={gate.denied || update.isPending}
                aria-label={t('vaultUx.settings.soloTitle')}
                onCheckedChange={(next) => (next ? setConfirming(true) : update.mutate({ soloReveal: false }))}
              />
            </span>
          </TooltipTrigger>
          {gate.denied && <TooltipContent>{gate.reason}</TooltipContent>}
        </Tooltip>
      </div>
      {gate.denied && <p className="text-xs text-muted-foreground">{gate.reason}</p>}
      <BackupKeyPanel />
      {!confirming && update.isError && (
        <p role="alert" className="text-xs text-destructive">
          {update.error.message}
        </p>
      )}

      <Dialog open={confirming} onOpenChange={(next) => !next && closeConfirm()}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('vaultUx.settings.confirmTitle')}</DialogTitle>
            <DialogDescription>{t('vaultUx.settings.soloSentence')}</DialogDescription>
          </DialogHeader>
          <div className="space-y-3">
            <FormField label={t('reveal.password')} description={t('reveal.stepUpHint')} htmlFor={`${ids}-pw`}>
              <PasswordInput id={`${ids}-pw`} value={password} onChange={(e) => setPassword(e.target.value)} />
            </FormField>
            <FormField label={t('reveal.totp')} htmlFor={`${ids}-totp`}>
              <Input
                id={`${ids}-totp`}
                variant="outline"
                value={totpCode}
                onChange={(e) => setTotpCode(e.target.value)}
                inputMode="numeric"
                autoComplete="one-time-code"
              />
            </FormField>
            {failure && (
              <p role="alert" className="text-xs break-words text-destructive">
                {failure.message}
              </p>
            )}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={closeConfirm}>
              {t('actions.cancel', { ns: 'common' })}
            </Button>
            <Button
              permission={PERM.SECRETS_MANAGE_GLOBAL}
              variant="destructive"
              disabled={(password === '' && totpCode === '') || stepUp.isPending || update.isPending}
              onClick={turnOn}
            >
              {t('vaultUx.settings.turnOn')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
