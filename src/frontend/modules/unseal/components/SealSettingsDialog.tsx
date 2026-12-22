// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { Select } from '@resources/components/ui/Select';
import { useUpdateSealSettings, type SealSettings } from '../hooks/useSeal';
import { CredentialFields, credentialOf, credentialReady, emptyCredential, type SealAccess } from './SealFields';

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  current: SealSettings;
  /** While the seal is on, a change needs the same proof as turning it off. */
  needsCredential: boolean;
  access?: SealAccess;
};

export function SealSettingsDialog({ open: isOpen, onOpenChange, current, needsCredential, access }: Props) {
  const { t } = useTranslation('unseal');
  const update = useUpdateSealSettings();
  // The panel remounts this dialog on every open, so the fields start from the stored settings.
  const [settings, setSettings] = useState(current);
  const [credential, setCredential] = useState(emptyCredential);
  const handleOpenChange = (next: boolean) => {
    if (!next) setCredential(emptyCredential);
    onOpenChange(next);
  };

  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={handleOpenChange}
      title={t('settings.title')}
      description={t('settings.description')}
      confirmLabel={t('settings.confirm')}
      variant="caution"
      permission={PERM.SEAL_MANAGE}
      mutation={update}
      variables={{ ...settings, ...(needsCredential ? credentialOf(credential) : {}) }}
      disabled={needsCredential && !credentialReady(credential)}
    >
      <div className="flex flex-col gap-4">
        <div className="flex flex-col gap-1.5">
          <Label>{t('settings.peerHandover')}</Label>
          <Select
            value={settings.peerHandover}
            onChange={(v) => setSettings((s) => ({ ...s, peerHandover: v as SealSettings['peerHandover'] }))}
            options={[
              { value: 'automatic', label: t('settings.peerAutomatic') },
              { value: 'pairing', label: t('settings.peerPairing') },
            ]}
            ariaLabel={t('settings.peerHandover')}
          />
          <p className="text-xs text-muted-foreground">{t('settings.peerTradeOff')}</p>
        </div>
        <div className="flex flex-col gap-1.5">
          <Label>{t('settings.reset')}</Label>
          <Select
            value={settings.resetWithoutPassphrase}
            onChange={(v) =>
              setSettings((s) => ({ ...s, resetWithoutPassphrase: v as SealSettings['resetWithoutPassphrase'] }))
            }
            options={[
              { value: 'allowed', label: t('settings.resetAllowed') },
              { value: 'disallowed', label: t('settings.resetDisallowed') },
            ]}
            ariaLabel={t('settings.reset')}
          />
          <p className="text-xs text-muted-foreground">{t('settings.resetTradeOff')}</p>
        </div>
        {needsCredential && <CredentialFields value={credential} onChange={setCredential} access={access} />}
      </div>
    </MutationConfirmDialog>
  );
}
