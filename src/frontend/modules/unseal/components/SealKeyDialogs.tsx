// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import {
  CONFIRM_REKEY,
  useCreateAutoUnsealKey,
  useRekeySeal,
  useReshareSeal,
  useRevokeAutoUnsealKey,
  type AutoUnsealKey,
  type NewSealCredentials,
} from '../hooks/useSeal';
import { emptyOpeners, OpenerFields, openersOf, openersValid } from './OpenerFields';
import { closingWith } from './SealActionDialogs';
import {
  CredentialFields,
  credentialOf,
  credentialReady,
  emptyCredential,
  TypedConfirm,
  type SealAccess,
} from './SealFields';

type KeyDialogProps<T> = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: (data: T) => void;
  access?: SealAccess;
};

export function ReshareDialog({ open: isOpen, onOpenChange, onSuccess, access }: KeyDialogProps<NewSealCredentials>) {
  const { t } = useTranslation('unseal');
  const reshare = useReshareSeal();
  const [credential, setCredential] = useState(emptyCredential);
  const [openers, setOpeners] = useState(emptyOpeners);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={closingWith(onOpenChange, () => {
        setCredential(emptyCredential);
        setOpeners(emptyOpeners);
      })}
      title={t('reshare.title')}
      description={t('reshare.description')}
      confirmLabel={t('reshare.confirm')}
      variant="caution"
      permission={PERM.SEAL_MANAGE}
      mutation={reshare}
      variables={{ ...credentialOf(credential), new: openersOf(openers) }}
      disabled={!credentialReady(credential) || !openersValid(openers)}
      onSuccess={onSuccess}
    >
      <div className="flex flex-col gap-4">
        <CredentialFields value={credential} onChange={setCredential} access={access} />
        <OpenerFields value={openers} onChange={setOpeners} />
      </div>
    </MutationConfirmDialog>
  );
}

export function RekeyDialog({ open: isOpen, onOpenChange, onSuccess, access }: KeyDialogProps<NewSealCredentials>) {
  const { t } = useTranslation('unseal');
  const rekey = useRekeySeal();
  const [credential, setCredential] = useState(emptyCredential);
  const [openers, setOpeners] = useState(emptyOpeners);
  const [confirmWord, setConfirmWord] = useState('');
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={closingWith(onOpenChange, () => {
        setCredential(emptyCredential);
        setOpeners(emptyOpeners);
        setConfirmWord('');
      })}
      title={t('rekey.title')}
      description={t('rekey.description')}
      confirmLabel={t('rekey.confirm')}
      variant="destructive"
      permission={PERM.SEAL_MANAGE}
      mutation={rekey}
      variables={{ ...credentialOf(credential), new: openersOf(openers), confirm: confirmWord }}
      disabled={!credentialReady(credential) || !openersValid(openers) || confirmWord !== CONFIRM_REKEY}
      onSuccess={onSuccess}
    >
      <div className="flex flex-col gap-4">
        <Alert variant="warning" description={t('rekey.warning')} />
        <CredentialFields value={credential} onChange={setCredential} access={access} />
        <OpenerFields value={openers} onChange={setOpeners} />
        <TypedConfirm word={CONFIRM_REKEY} value={confirmWord} onChange={setConfirmWord} />
      </div>
    </MutationConfirmDialog>
  );
}

export function CreateAutoUnsealDialog({
  open: isOpen,
  onOpenChange,
  onSuccess,
  access,
}: KeyDialogProps<AutoUnsealKey>) {
  const { t } = useTranslation('unseal');
  const create = useCreateAutoUnsealKey();
  const [credential, setCredential] = useState(emptyCredential);
  const [label, setLabel] = useState('');
  const labelId = useId();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={closingWith(onOpenChange, () => {
        setCredential(emptyCredential);
        setLabel('');
      })}
      title={t('autoUnseal.createTitle')}
      description={t('autoUnseal.createDescription')}
      confirmLabel={t('autoUnseal.createConfirm')}
      variant="caution"
      permission={PERM.SEAL_MANAGE}
      mutation={create}
      variables={{ ...credentialOf(credential), label: label.trim() }}
      disabled={!credentialReady(credential) || label.trim() === ''}
      onSuccess={onSuccess}
    >
      <div className="flex flex-col gap-4">
        <div className="flex flex-col gap-1.5">
          <Label htmlFor={labelId}>{t('autoUnseal.label')}</Label>
          <Input
            id={labelId}
            maxLength={80}
            placeholder={t('autoUnseal.labelPlaceholder')}
            value={label}
            onChange={(e) => setLabel(e.target.value)}
          />
        </div>
        <CredentialFields value={credential} onChange={setCredential} access={access} />
      </div>
    </MutationConfirmDialog>
  );
}

export function RevokeAutoUnsealDialog({
  target,
  onOpenChange,
  onSuccess,
}: {
  target: AutoUnsealKey | null;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
}) {
  const { t } = useTranslation('unseal');
  const revoke = useRevokeAutoUnsealKey();
  return (
    <MutationConfirmDialog
      open={target !== null}
      onOpenChange={onOpenChange}
      title={t('autoUnseal.revokeTitle', { label: target?.label ?? '' })}
      description={t('autoUnseal.revokeDescription')}
      confirmLabel={t('autoUnseal.revokeConfirm')}
      variant="destructive"
      permission={PERM.SEAL_MANAGE}
      mutation={revoke}
      variables={target?.id ?? ''}
      onSuccess={onSuccess}
    />
  );
}
