// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useDeleteRoute } from '../hooks/useIngress';
import { INGRESS_PERM } from '../permissions';
import type { IngressRoute } from '../types';

type Props = {
  route: IngressRoute;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function DeleteRouteDialog({ route, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('ingress');
  const remove = useDeleteRoute();
  const address = route.host + route.pathPrefix;

  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('deleteRoute.title', { address })}
      description={t('deleteRoute.description', { address })}
      confirmLabel={t('actions.delete')}
      permission={INGRESS_PERM.DELETE}
      mutation={remove}
      variables={route.id}
      onSuccess={onSuccess}
    />
  );
}
