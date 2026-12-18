// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useRemoveShipper } from '../hooks/useLoki';
import { LOKI_PERM } from '../permissions';
import type { ShipperRow } from '../types';

type Props = {
  row: ShipperRow;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function RemoveShipperDialog({ row, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('loki');
  const remove = useRemoveShipper();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('removeShipper.title', { name: row.environmentName || row.environmentId })}
      description={t('removeShipper.description')}
      confirmLabel={t('removeShipper.confirm')}
      permission={LOKI_PERM.DELETE}
      permissionEnvironmentId={row.environmentId}
      mutation={remove}
      variables={row.environmentId}
      onSuccess={onSuccess}
    />
  );
}
