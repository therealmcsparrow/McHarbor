// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import {
  CONFIRM_DISABLE,
  CONFIRM_RESET,
  useChangeSealPassphrase,
  useDisableSeal,
  useResetSealCredentials,
  useSealNow,
} from '../hooks/useSeal';
import {
  CredentialFields,
  credentialOf,
  credentialReady,
  emptyCredential,
  emptyNewPassphrase,
  newPassphraseValid,
  NewPassphraseFields,
  TypedConfirm,
  type SealAccess,
} from './SealFields';

type DialogProps<T = unknown> = {
  /** How the seal opens now; the default asks for the passphrase. */
  access?: SealAccess;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: (data: T) => void;
};

/** Clears a dialog's own fields when it closes, so a secret never lingers for the next open. */
export function closingWith(onOpenChange: (open: boolean) => void, clearFields: () => void) {
  return (next: boolean) => {
    if (!next) clearFields();
    onOpenChange(next);
  };
}

export function SealNowDialog({ open: isOpen, onOpenChange, onSuccess }: DialogProps) {
  const { t } = useTranslation('unseal');
  const seal = useSealNow();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('sealNow.title')}
      description={t('sealNow.description')}
      confirmLabel={t('sealNow.confirm')}
      variant="destructive"
      permission={PERM.SEAL_MANAGE}
      mutation={seal}
      variables={undefined}
      onSuccess={onSuccess}
    />
  );
}

export function DisableSealDialog({
  open: isOpen,
  onOpenChange,
  onSuccess,
  access,
}: DialogProps<{ masterKey?: string }>) {
  const { t } = useTranslation('unseal');
  const disable = useDisableSeal();
  const [credential, setCredential] = useState(emptyCredential);
  const [confirmWord, setConfirmWord] = useState('');
  const handleOpenChange = closingWith(onOpenChange, () => {
    setCredential(emptyCredential);
    setConfirmWord('');
  });
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={handleOpenChange}
      title={t('disable.title')}
      description={t('disable.description')}
      confirmLabel={t('disable.confirm')}
      variant="destructive"
      permission={PERM.SEAL_MANAGE}
      mutation={disable}
      variables={{ ...credentialOf(credential), confirm: confirmWord }}
      disabled={!credentialReady(credential) || confirmWord !== CONFIRM_DISABLE}
      onSuccess={onSuccess}
    >
      <div className="flex flex-col gap-4">
        <CredentialFields value={credential} onChange={setCredential} access={access} />
        <TypedConfirm word={CONFIRM_DISABLE} value={confirmWord} onChange={setConfirmWord} />
      </div>
    </MutationConfirmDialog>
  );
}

export function ResetCredentialsDialog({
  open: isOpen,
  onOpenChange,
  onSuccess,
}: DialogProps<{ recoveryKey: string }>) {
  const { t } = useTranslation('unseal');
  const reset = useResetSealCredentials();
  const [passphrase, setPassphrase] = useState(emptyNewPassphrase);
  const [confirmWord, setConfirmWord] = useState('');
  const handleOpenChange = closingWith(onOpenChange, () => {
    setPassphrase(emptyNewPassphrase);
    setConfirmWord('');
  });
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={handleOpenChange}
      title={t('reset.title')}
      description={t('reset.description')}
      confirmLabel={t('reset.confirm')}
      variant="destructive"
      permission={PERM.SEAL_MANAGE}
      mutation={reset}
      variables={{ newPassphrase: passphrase.first, confirm: confirmWord }}
      disabled={!newPassphraseValid(passphrase) || confirmWord !== CONFIRM_RESET}
      onSuccess={onSuccess}
    >
      <div className="flex flex-col gap-4">
        <Alert variant="warning" description={t('reset.warning')} />
        <NewPassphraseFields value={passphrase} onChange={setPassphrase} />
        <TypedConfirm word={CONFIRM_RESET} value={confirmWord} onChange={setConfirmWord} />
      </div>
    </MutationConfirmDialog>
  );
}

export function ChangePassphraseDialog({ open: isOpen, onOpenChange, onSuccess }: DialogProps) {
  const { t } = useTranslation('unseal');
  const change = useChangeSealPassphrase();
  const [credential, setCredential] = useState(emptyCredential);
  const [passphrase, setPassphrase] = useState(emptyNewPassphrase);
  const handleOpenChange = closingWith(onOpenChange, () => {
    setCredential(emptyCredential);
    setPassphrase(emptyNewPassphrase);
  });
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={handleOpenChange}
      title={t('passphrase.title')}
      description={t('passphrase.description')}
      confirmLabel={t('passphrase.confirm')}
      variant="default"
      permission={PERM.SEAL_MANAGE}
      mutation={change}
      variables={{ ...credentialOf(credential), newPassphrase: passphrase.first }}
      disabled={!credentialReady(credential) || !newPassphraseValid(passphrase)}
      onSuccess={onSuccess}
    >
      <div className="flex flex-col gap-4">
        <CredentialFields value={credential} onChange={setCredential} />
        <NewPassphraseFields value={passphrase} onChange={setPassphrase} />
      </div>
    </MutationConfirmDialog>
  );
}
