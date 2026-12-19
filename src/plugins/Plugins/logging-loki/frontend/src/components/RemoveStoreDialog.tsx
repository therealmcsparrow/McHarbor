// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useRemoveStore } from '../hooks/useLoki';
import { LOKI_PERM } from '../permissions';

type Props = {
  /** The environment the store runs on; the server refuses removal from any other. */
  environmentId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function RemoveStoreDialog({ environmentId, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('loki');
  const remove = useRemoveStore();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('removeStore.title')}
      description={t('removeStore.description')}
      confirmLabel={t('removeStore.confirm')}
      permission={LOKI_PERM.DELETE}
      permissionEnvironmentId={environmentId}
      mutation={remove}
      variables={environmentId}
      onSuccess={onSuccess}
    />
  );
}
