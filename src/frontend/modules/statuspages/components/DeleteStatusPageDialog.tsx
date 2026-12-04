// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import { useDeleteStatusPage, type StatusPage } from '../hooks/useStatusPages';

type DeleteStatusPageDialogProps = {
  page: Pick<StatusPage, 'id' | 'title'> | null;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function DeleteStatusPageDialog({ page, onOpenChange, onSuccess }: DeleteStatusPageDialogProps) {
  const { t } = useTranslation('statuspages');
  const remove = useDeleteStatusPage();
  return (
    <MutationConfirmDialog
      open={page !== null}
      onOpenChange={onOpenChange}
      title={t('delete.title', { name: page?.title ?? '' })}
      description={t('delete.description')}
      confirmLabel={t('action.delete')}
      variant="destructive"
      permission={PERM.STATUS_PAGES_MANAGE}
      mutation={remove}
      variables={{ id: page?.id ?? '' }}
      onSuccess={onSuccess}
    />
  );
}
