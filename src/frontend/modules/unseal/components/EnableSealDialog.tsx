// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { CONFIRM_SKIP_RECOVERY, useEnableSeal, type EnableSealResult } from '../hooks/useSeal';
import { emptyOpeners, OpenerFields, openersOf, openersValid } from './OpenerFields';
import { TypedConfirm } from './SealFields';

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: (result: EnableSealResult) => void;
};

export function EnableSealDialog({ open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('unseal');
  const enable = useEnableSeal();
  const [openers, setOpeners] = useState(emptyOpeners);
  const [skipRecovery, setSkipRecovery] = useState(false);
  const [confirmWord, setConfirmWord] = useState('');
  const skipId = useId();

  // The passphrase must not linger in state for the next open.
  const handleOpenChange = (next: boolean) => {
    if (!next) {
      setOpeners(emptyOpeners);
      setSkipRecovery(false);
      setConfirmWord('');
    }
    onOpenChange(next);
  };

  const ready = openersValid(openers) && (!skipRecovery || confirmWord === CONFIRM_SKIP_RECOVERY);

  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={handleOpenChange}
      title={t('enable.title')}
      description={t('enable.description')}
      confirmLabel={t('enable.confirm')}
      variant="caution"
      permission={PERM.SEAL_MANAGE}
      mutation={enable}
      variables={{
        ...openersOf(openers),
        skipRecoveryKey: skipRecovery || undefined,
        confirm: skipRecovery ? confirmWord : undefined,
      }}
      disabled={!ready}
      onSuccess={onSuccess}
    >
      <div className="flex flex-col gap-4">
        <Alert variant="warning" description={t('enable.warning')} />
        <OpenerFields value={openers} onChange={setOpeners} />
        <div className="flex items-start gap-3">
          <Checkbox id={skipId} checked={skipRecovery} onCheckedChange={(next) => setSkipRecovery(next === true)} />
          <Label htmlFor={skipId} className="cursor-pointer">
            {t('enable.skipRecovery')}
          </Label>
        </div>
        {skipRecovery && <TypedConfirm word={CONFIRM_SKIP_RECOVERY} value={confirmWord} onChange={setConfirmWord} />}
      </div>
    </MutationConfirmDialog>
  );
}
