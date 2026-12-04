// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { Switch } from '@resources/components/ui/Switch';
import { useRemovePod } from '../hooks/usePodman';
import { PODMAN_PERM } from '../permissions';

type Props = {
  podName: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function RemovePodDialog({ podName, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('podman');
  const remove = useRemovePod();
  const [force, setForce] = useState(false);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('confirm.removeTitle', { name: podName })}
      description={t('confirm.removeDescription', { name: podName })}
      confirmLabel={t('actions.remove', { ns: 'common' })}
      permission={PODMAN_PERM.PODS_DELETE}
      mutation={remove}
      variables={{ name: podName, force }}
      onSuccess={onSuccess}
    >
      <div className="flex items-center gap-2">
        <Switch id="podman-remove-force" checked={force} onCheckedChange={setForce} />
        <Label htmlFor="podman-remove-force">{t('confirm.removeForce')}</Label>
      </div>
    </MutationConfirmDialog>
  );
}
