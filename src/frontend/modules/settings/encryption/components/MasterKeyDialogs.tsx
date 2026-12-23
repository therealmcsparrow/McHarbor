// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { StepUpFields } from '@resources/components/secrets/StepUpFields';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useCancelMasterKey, useChangeMasterKey, type MasterChange } from '../hooks/useEncryption';

const EMPTY_PROOF = { password: '', totpCode: '' };

type MasterKeyDialogProps = { open: boolean; onOpenChange: (open: boolean) => void };

/** Makes the new key. A key the operator must put in place goes to onKey and stays out of the mutation cache. */
export function ChangeMasterKeyDialog({
  open: isOpen,
  onOpenChange,
  change,
  onKey,
}: MasterKeyDialogProps & { change: MasterChange; onKey: (key: string) => void }) {
  const { t } = useTranslation('encryption');
  const mutation = useChangeMasterKey();
  const [proof, setProof] = useState(EMPTY_PROOF);
  const [acceptOffline, setAcceptOffline] = useState(false);
  const offlineId = useId();
  const offline = change.nodes.filter((node) => !node.alive);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={(next) => {
        if (!next) {
          setProof(EMPTY_PROOF);
          setAcceptOffline(false);
        }
        onOpenChange(next);
      }}
      title={t('masterKey.changeTitle')}
      description={t(change.live ? 'masterKey.changeLive' : 'masterKey.changePrepared')}
      confirmLabel={t('masterKey.changeConfirm')}
      variant="destructive"
      permission={PERM.ENCRYPTION_ROTATE}
      mutation={mutation}
      variables={{ ...proof, acceptOffline }}
      disabled={(proof.password === '' && proof.totpCode === '') || (offline.length > 0 && !acceptOffline)}
      onSuccess={(result) => {
        if (result.masterKey) onKey(result.masterKey);
        mutation.reset();
      }}
    >
      <div className="space-y-4">
        <p className="text-sm text-muted-foreground">{t('masterKey.oldBackups')}</p>
        <StepUpFields
          password={proof.password}
          totpCode={proof.totpCode}
          onPassword={(password) => setProof((p) => ({ ...p, password }))}
          onTotpCode={(totpCode) => setProof((p) => ({ ...p, totpCode }))}
        />
        {offline.length > 0 && (
          <div className="flex items-start gap-3">
            <Checkbox
              id={offlineId}
              checked={acceptOffline}
              onCheckedChange={(next) => setAcceptOffline(next === true)}
            />
            <Label htmlFor={offlineId}>
              {t('masterKey.acceptOffline', { names: offline.map((node) => node.name || node.id).join(', ') })}
            </Label>
          </div>
        )}
      </div>
    </MutationConfirmDialog>
  );
}

export function CancelMasterKeyDialog({ open: isOpen, onOpenChange }: MasterKeyDialogProps) {
  const { t } = useTranslation('encryption');
  const mutation = useCancelMasterKey();
  const [proof, setProof] = useState(EMPTY_PROOF);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={(next) => {
        if (!next) setProof(EMPTY_PROOF);
        onOpenChange(next);
      }}
      title={t('masterKey.cancelTitle')}
      description={t('masterKey.cancelDescription')}
      confirmLabel={t('masterKey.cancelConfirm')}
      variant="destructive"
      permission={PERM.ENCRYPTION_ROTATE}
      mutation={mutation}
      variables={proof}
      disabled={proof.password === '' && proof.totpCode === ''}
    >
      <StepUpFields
        password={proof.password}
        totpCode={proof.totpCode}
        onPassword={(password) => setProof((p) => ({ ...p, password }))}
        onTotpCode={(totpCode) => setProof((p) => ({ ...p, totpCode }))}
      />
    </MutationConfirmDialog>
  );
}
