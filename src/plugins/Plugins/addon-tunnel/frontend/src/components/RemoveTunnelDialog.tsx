// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { Switch } from '@resources/components/ui/Switch';
import { useRemoveTunnel } from '../hooks/useTunnels';
import { TUNNEL_PERM } from '../permissions';
import type { Tunnel } from '../types';

type Props = {
  tunnel: Tunnel;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function RemoveTunnelDialog({ tunnel, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('tunnel');
  const remove = useRemoveTunnel();
  const [force, setForce] = useState(false);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('removeTunnel.title', { name: tunnel.name })}
      description={t('removeTunnel.description')}
      confirmLabel={t('actions.remove')}
      permission={TUNNEL_PERM.DELETE}
      mutation={remove}
      variables={{ id: tunnel.id, force }}
      onSuccess={onSuccess}
    >
      <div className="flex items-center justify-between gap-3">
        <Label htmlFor="remove-force">{t('removeTunnel.force')}</Label>
        <Switch id="remove-force" checked={force} onCheckedChange={setForce} />
      </div>
    </MutationConfirmDialog>
  );
}
