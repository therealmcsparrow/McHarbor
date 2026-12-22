// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconShieldLock } from '@tabler/icons-react';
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
import { Spinner } from '@resources/components/ui/Spinner';
import { PERM } from '@core/auth/permissionKeys';
import { SealedStorageSetup } from '@resources/components/secrets/SealedStorageSetup';
import { StepUpFields } from '@resources/components/secrets/StepUpFields';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { useSealedStorage, useSetSealedStorage, type SealedStorageState } from '@resources/hooks/useSealedSecrets';
import { useStepUp } from '@resources/hooks/useSecrets';
import { cn } from '@resources/utils/cn';

type Mode = SealedStorageState['mode'];

type SealedStoragePanelProps = {
  envId: string;
};

/** The server's machine reasons a host cannot hold TPM-protected storage, as literal keys. */
function reasonKey(reason: string | undefined) {
  switch (reason) {
    case 'not_linux':
      return 'sealed.storage.reason.notLinux' as const;
    case 'docker_desktop':
      return 'sealed.storage.reason.dockerDesktop' as const;
    case 'no_tpm2':
      return 'sealedSetup.noTpm2' as const;
    case 'unreachable':
      return 'sealed.storage.reason.unreachable' as const;
    default:
      return 'sealed.storage.reason.other' as const;
  }
}

/**
 * Where an environment keeps its sealed secret volumes: plain Docker volumes, or a TPM-protected
 * folder on a host that supports it. Switching asks for a step-up and marks every sealed volume
 * there for rematerialisation, so the new mode takes effect at its next deploy.
 */
export function SealedStoragePanel({ envId }: SealedStoragePanelProps) {
  const { t } = useTranslation('secrets');
  const gate = usePermissionGate(PERM.SECRETS_SEALED_STORAGE_MANAGE);
  const state = useSealedStorage(gate.allowed ? envId : undefined);
  const setStorage = useSetSealedStorage(envId);
  const stepUp = useStepUp();
  const [target, setTarget] = useState<Mode | null>(null);
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [redeploy, setRedeploy] = useState(false);

  const dismiss = () => {
    setTarget(null);
    setPassword('');
    setTotpCode('');
    stepUp.reset();
    setStorage.reset();
  };

  const apply = () => {
    if (!target || stepUp.isPending || setStorage.isPending) return;
    const mode = target;
    stepUp.mutate(
      { password: password || undefined, totpCode: totpCode || undefined },
      {
        onSuccess: () =>
          setStorage.mutate(
            { mode },
            {
              onSuccess: () => {
                setRedeploy(true);
                dismiss();
              },
            },
          ),
      },
    );
  };

  const header = (
    <div className="flex items-center gap-2">
      <IconShieldLock className="size-4 text-muted-foreground" aria-hidden="true" />
      <h3 className="text-sm font-medium text-foreground">{t('sealed.storage.title')}</h3>
    </div>
  );

  let body;
  if (gate.denied) {
    body = <p className="text-xs text-muted-foreground">{gate.reason}</p>;
  } else if (state.isPending) {
    body = <Spinner />;
  } else if (state.isError) {
    body = <ErrorState error={state.error} onRetry={() => void state.refetch()} />;
  } else {
    const current = state.data;
    const options: Array<{ mode: Mode; disabled: boolean }> = [
      { mode: 'plain', disabled: false },
      { mode: 'tpm', disabled: !current.tpmSupported },
    ];
    body = (
      <div className="space-y-3">
        <p className="text-sm text-muted-foreground">{t('sealed.storage.description')}</p>
        <fieldset className="grid gap-2 sm:grid-cols-2">
          <legend className="sr-only">{t('sealed.storage.title')}</legend>
          {options.map(({ mode, disabled }) => {
            const selected = current.mode === mode;
            return (
              <label
                key={mode}
                className={cn(
                  'relative flex flex-col gap-1 rounded-md border bg-background p-3 has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring',
                  selected ? 'border-primary' : 'border-border',
                  disabled ? 'cursor-not-allowed opacity-60' : 'cursor-pointer',
                )}
              >
                <input
                  type="radio"
                  name={`sealed-storage-${envId}`}
                  className="sr-only"
                  checked={selected}
                  disabled={disabled}
                  aria-describedby={disabled ? `sealed-storage-reason-${envId}` : undefined}
                  onChange={() => setTarget(mode)}
                />
                <span className="text-sm font-medium text-foreground">{t(`sealed.storage.mode.${mode}.title`)}</span>
                <span className="text-xs text-muted-foreground">{t(`sealed.storage.mode.${mode}.hint`)}</span>
              </label>
            );
          })}
        </fieldset>
        {!current.tpmSupported && (
          <p id={`sealed-storage-reason-${envId}`} className="text-xs text-muted-foreground">
            {t(reasonKey(current.unsupportedReason))}
          </p>
        )}
        <SealedStorageSetup envId={envId} state={current} />
        {redeploy && <output className="block text-xs text-warning">{t('sealed.storage.redeployNeeded')}</output>}
      </div>
    );
  }

  const failure = stepUp.error ?? setStorage.error;

  return (
    <section className="space-y-3 rounded-lg border border-border bg-card p-4">
      {header}
      {body}
      <Dialog open={target !== null} onOpenChange={(next) => !next && dismiss()}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('sealed.storage.confirmTitle')}</DialogTitle>
            <DialogDescription>{target ? t(`sealed.storage.confirm.${target}`) : ''}</DialogDescription>
          </DialogHeader>
          <StepUpFields password={password} totpCode={totpCode} onPassword={setPassword} onTotpCode={setTotpCode} />
          {failure && (
            <p role="alert" className="text-xs break-words text-destructive">
              {failure.message}
            </p>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={dismiss}>
              {t('actions.cancel', { ns: 'common' })}
            </Button>
            <Button
              permission={PERM.SECRETS_SEALED_STORAGE_MANAGE}
              disabled={(password === '' && totpCode === '') || stepUp.isPending || setStorage.isPending}
              onClick={apply}
            >
              {t('sealed.storage.apply')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  );
}
