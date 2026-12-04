// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import { useClearStatusPageHostname, type StatusPage } from '../hooks/useStatusPages';

type RemoveHostnameDialogProps = {
  page: Pick<StatusPage, 'id' | 'customHostname'> | null;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function RemoveStatusPageHostnameDialog({ page, onOpenChange, onSuccess }: RemoveHostnameDialogProps) {
  const { t } = useTranslation('statuspages');
  const clear = useClearStatusPageHostname();
  return (
    <MutationConfirmDialog
      open={page !== null}
      onOpenChange={onOpenChange}
      title={t('hostname.removeTitle', { host: page?.customHostname ?? '' })}
      description={t('hostname.removeDescription')}
      confirmLabel={t('hostname.remove')}
      variant="destructive"
      permission={PERM.STATUS_PAGES_MANAGE}
      mutation={clear}
      variables={{ id: page?.id ?? '' }}
      onSuccess={onSuccess}
    />
  );
}
