// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useQuadletAction } from '../hooks/useQuadlets';
import { PODMAN_PERM } from '../permissions';

type Props = {
  unitName: string;
  service: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function QuadletStopDialog({ unitName, service, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('podman');
  const run = useQuadletAction();
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('confirm.quadletStopTitle', { name: unitName })}
      description={t('confirm.quadletStopDescription', { service })}
      confirmLabel={t('actions.stop', { ns: 'common' })}
      permission={PODMAN_PERM.QUADLETS_MANAGE}
      mutation={run}
      variables={{ name: unitName, action: 'stop' as const }}
      onSuccess={onSuccess}
    />
  );
}
