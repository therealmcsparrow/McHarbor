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
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { StatusError } from '@resources/components/ui/StatusError';
import { PERM } from '@core/auth/permissionKeys';
import { StepUpFields } from '@resources/components/secrets/StepUpFields';
import {
  useSetupSealedStorage,
  useVerifySealedStorage,
  type SealedStorageState,
} from '@resources/hooks/useSealedSecrets';
import { useStepUp } from '@resources/hooks/useSecrets';

const DEFAULT_ROOT = '/var/lib/mcharbor-sealed';
const GIB = 1024 * 1024 * 1024;
const MAX_GIB = 64;

type SealedStorageSetupProps = {
  envId: string;
  state: SealedStorageState;
};

/** The failed checks of a verification, as one sentence's worth of text for the error dialog. */
function failedChecks(
  checks: NonNullable<SealedStorageState['verification']>['checks'],
  label: (check: string) => string,
): string {
  return Object.entries(checks ?? {})
    .filter(([, ok]) => ok === false)
    .map(([check]) => label(check))
    .join(', ');
}

/**
 * Sets up the TPM-protected folder through the environment's native agent (a new encrypted disk file
 * on the host, after a confirmation and a step-up) and shows whether the agent verified it. Verifying
 * again needs the permission only. A verification of another root than the current one is not shown.
 */
export function SealedStorageSetup({ envId, state }: SealedStorageSetupProps) {
  const { t } = useTranslation('secrets');
  const ids = useId();
  const setup = useSetupSealedStorage(envId);
  const verify = useVerifySealedStorage(envId);
  const stepUp = useStepUp();
  const [asking, setAsking] = useState(false);
  // One sealed root per host: the setup names its crypttab and fstab lines for it, so the folder is fixed.
  const root = state.defaultRoot || DEFAULT_ROOT;
  const [gib, setGib] = useState(1);
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');

  const canSetup = state.agentSetup === true;
  const currentRoot = state.root || state.defaultRoot || DEFAULT_ROOT;
  const verification = state.verification && state.verification.root === currentRoot ? state.verification : null;

  const dismiss = () => {
    setAsking(false);
    setPassword('');
    setTotpCode('');
    stepUp.reset();
    setup.reset();
  };

  const confirmSetup = () => {
    if (stepUp.isPending || setup.isPending) return;
    stepUp.mutate(
      { password: password || undefined, totpCode: totpCode || undefined },
      { onSuccess: () => setup.mutate({ root: root.trim(), sizeBytes: gib * GIB }, { onSuccess: dismiss }) },
    );
  };

  const checkLabel = (check: string) => {
    switch (check) {
      case 'tpm2Present':
        return t('sealedSetup.check.tpm2Present');
      case 'luksOpen':
        return t('sealedSetup.check.luksOpen');
      case 'tpmKeyslot':
        return t('sealedSetup.check.tpmKeyslot');
      case 'mounted':
        return t('sealedSetup.check.mounted');
      case 'beforeDocker':
        return t('sealedSetup.check.beforeDocker');
      default:
        return t('sealedSetup.check.marker');
    }
  };

  const failure = stepUp.error ?? setup.error;

  return (
    <div className="space-y-3 border-t border-border pt-3">
      <div className="flex flex-wrap items-center gap-2">
        <Button
          size="sm"
          permission={PERM.SECRETS_SEALED_STORAGE_MANAGE}
          disabled={!canSetup}
          onClick={() => setAsking(true)}
        >
          {t('sealedSetup.button')}
        </Button>
        <Button
          size="sm"
          variant="outline"
          permission={PERM.SECRETS_SEALED_STORAGE_MANAGE}
          disabled={verify.isPending}
          onClick={() => verify.mutate({})}
        >
          {t('sealedSetup.verify.button')}
        </Button>
        {verification?.state === 'verified' && (
          <span className="text-xs text-success">{t('sealedSetup.verification.verified')}</span>
        )}
        {verification?.state === 'manual' && (
          <span className="text-xs text-muted-foreground">{t('sealedSetup.verification.manual')}</span>
        )}
        {verification?.state === 'failed' && (
          <span className="flex items-center gap-1 text-xs text-destructive">
            {t('sealedSetup.verification.failed')}
            <StatusError
              error={failedChecks(verification.checks, checkLabel) || t('sealedSetup.verification.failed')}
            />
          </span>
        )}
        {verify.isError && (
          <span className="flex items-center gap-1 text-xs text-destructive">
            {t('sealedSetup.verify.failed')}
            <StatusError error={verify.error.message} />
          </span>
        )}
      </div>
      {!canSetup && (
        <p className="text-xs text-muted-foreground">
          {state.unsupportedReason === 'no_tpm2' ? t('sealedSetup.noTpm2') : t('sealedSetup.needsAgent')}
        </p>
      )}

      <Dialog open={asking} onOpenChange={(next) => !next && dismiss()}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('sealedSetup.title')}</DialogTitle>
            <DialogDescription>{t('sealedSetup.warning')}</DialogDescription>
          </DialogHeader>
          <div className="space-y-3">
            <FormField label={t('sealedSetup.root')} description={t('sealedSetup.rootHint')} htmlFor={`${ids}-root`}>
              <Input id={`${ids}-root`} variant="outline" value={root} readOnly />
            </FormField>
            <FormField label={t('sealedSetup.size')} description={t('sealedSetup.sizeHint')} htmlFor={`${ids}-size`}>
              <NumberInput id={`${ids}-size`} min={1} max={MAX_GIB} value={gib} onChange={setGib} suffix="GiB" />
            </FormField>
            <StepUpFields password={password} totpCode={totpCode} onPassword={setPassword} onTotpCode={setTotpCode} />
            {failure && (
              <p role="alert" className="text-xs break-words text-destructive">
                {failure.message}
              </p>
            )}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={dismiss}>
              {t('actions.cancel', { ns: 'common' })}
            </Button>
            <Button
              variant="destructive"
              permission={PERM.SECRETS_SEALED_STORAGE_MANAGE}
              disabled={
                root.trim() === '' || (password === '' && totpCode === '') || stepUp.isPending || setup.isPending
              }
              onClick={confirmSetup}
            >
              {t('sealedSetup.confirm')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
