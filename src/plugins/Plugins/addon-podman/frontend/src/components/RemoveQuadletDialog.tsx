// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useRemoveQuadlet } from '../hooks/useQuadlets';
import { PODMAN_PERM } from '../permissions';

type Props = {
  unitName: string;
  service: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function RemoveQuadletDialog({ unitName, service, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('podman');
  const remove = useRemoveQuadlet();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('confirm.quadletRemoveTitle', { name: unitName })}
      description={t('confirm.quadletRemoveDescription', { name: unitName, service })}
      confirmLabel={t('actions.remove', { ns: 'common' })}
      permission={PODMAN_PERM.QUADLETS_MANAGE}
      mutation={remove}
      variables={{ name: unitName }}
      onSuccess={onSuccess}
    />
  );
}
