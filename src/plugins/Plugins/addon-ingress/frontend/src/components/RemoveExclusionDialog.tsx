// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useRemoveWafExclusion } from '../hooks/useWaf';
import { INGRESS_PERM } from '../permissions';
import type { WafExclusion } from '../types';
import { useExclusionLabel } from './wafLabels';

type Props = {
  exclusion: WafExclusion;
  address: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function RemoveExclusionDialog({ exclusion, address, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('ingress');
  const remove = useRemoveWafExclusion();
  const label = useExclusionLabel()(exclusion);

  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('waf.exclusion.removeTitle')}
      description={t('waf.exclusion.removeDescription', { label, address })}
      confirmLabel={t('waf.exclusion.removeConfirm')}
      permission={INGRESS_PERM.WAF_MANAGE}
      mutation={remove}
      variables={{ id: exclusion.id, routeId: exclusion.routeId }}
      onSuccess={onSuccess}
    />
  );
}
