// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useUnlinkSecretReference } from '../hooks/useUnlinkSecretReference';
import type { SecretReference } from '../types';

type UnlinkReferenceDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  secretId: string;
  reference: SecretReference;
  /** What the row is called and which store it lives in, for the sentence the operator confirms. */
  rowName: string;
  store: string;
  environmentId?: string;
};

/** Confirms unlinking one credential link: the row keeps working only once a credential is set on it again. */
export function UnlinkReferenceDialog({
  open: isOpen,
  onOpenChange,
  secretId,
  reference,
  rowName,
  store,
  environmentId,
}: UnlinkReferenceDialogProps) {
  const { t } = useTranslation('secrets');
  const unlink = useUnlinkSecretReference();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('policy.grandfathered.unlinkTitle', { name: rowName })}
      description={t('policy.grandfathered.unlinkBody', { store, name: rowName, field: reference.field ?? '' })}
      confirmLabel={t('policy.grandfathered.unlinkConfirm')}
      permission={PERM.SECRETS_MANAGE}
      permissionEnvironmentId={environmentId}
      mutation={unlink}
      variables={{ id: secretId, referenceId: reference.id }}
    />
  );
}
