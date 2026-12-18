// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { Switch } from '@resources/components/ui/Switch';
import { useExpose } from '../hooks/useTunnels';
import { TUNNEL_PERM } from '../permissions';
import type { ExposureInput, Tunnel } from '../types';

type Props = {
  tunnel: Tunnel;
  draft: ExposureInput;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

/**
 * The last step before a service is published. It states where the service becomes reachable, and a
 * Funnel exposure additionally needs an explicit acknowledgement: the request is only sent with
 * confirmFunnel set, and the server refuses a Funnel without it.
 */
export function PublishConfirmDialog({ tunnel, draft, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('tunnel');
  const expose = useExpose(tunnel.id);
  const [acknowledged, setAcknowledged] = useState(false);
  const scope = tunnel.provider === 'cloudflare' ? 'Cloudflare' : draft.funnel ? 'Funnel' : 'Tailnet';
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('publish.title', { hostname: draft.hostname })}
      description={t(`publish.description${scope}`, { hostname: draft.hostname, target: draft.target, port: draft.port })}
      confirmLabel={t('publish.confirm')}
      variant="caution"
      permission={TUNNEL_PERM.MANAGE}
      mutation={expose}
      variables={{ ...draft, confirmFunnel: draft.funnel && acknowledged }}
      disabled={draft.funnel && !acknowledged}
      onSuccess={onSuccess}
    >
      {draft.funnel && (
        <div className="flex items-center justify-between gap-3">
          <Label htmlFor="publish-funnel-ack">{t('publish.funnelAck')}</Label>
          <Switch id="publish-funnel-ack" checked={acknowledged} onCheckedChange={setAcknowledged} />
        </div>
      )}
    </MutationConfirmDialog>
  );
}
