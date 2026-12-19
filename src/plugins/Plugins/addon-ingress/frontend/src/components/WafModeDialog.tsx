// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { useSetRouteWafMode } from '../hooks/useWaf';
import { INGRESS_PERM } from '../permissions';
import type { WafMode, WafRouteState } from '../types';

type Props = {
  route: WafRouteState;
  mode: WafMode;
  /** 'switch' recreates the proxy on the firewall image; 'down' lowers this route's protection. */
  kind: 'switch' | 'down';
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function WafModeDialog({ route, mode, kind, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('ingress');
  const setMode = useSetRouteWafMode();
  // Recreating the controller is what Upgrade controller does, so the switch also needs ingress.manage.
  const manageGate = usePermissionGate(INGRESS_PERM.MANAGE);
  const switchDenied = kind === 'switch' && manageGate.denied;
  const address = route.host + route.pathPrefix;
  const from = t(`waf.mode.${route.mode}`);
  const to = t(`waf.mode.${mode}`);

  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      variant={kind === 'down' ? 'destructive' : 'caution'}
      title={kind === 'switch' ? t('waf.confirm.switchTitle') : t('waf.confirm.downTitle', { address })}
      description={
        kind === 'switch'
          ? t('waf.confirm.switchDescription', { address, mode: to })
          : t('waf.confirm.downDescription', { address, from, to })
      }
      confirmLabel={kind === 'switch' ? t('waf.confirm.switchConfirm') : t('waf.confirm.downConfirm')}
      permission={INGRESS_PERM.WAF_MANAGE}
      mutation={setMode}
      variables={{ routeId: route.routeId, mode, confirm: kind === 'switch' }}
      disabled={switchDenied}
      onSuccess={onSuccess}
    >
      {switchDenied && <p className="text-sm text-muted-foreground">{manageGate.reason}</p>}
    </MutationConfirmDialog>
  );
}
