// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import { secretReference, useReplaceLiteral, type LeakFinding } from '../hooks/useLeakscan';

type ReplaceLiteralDialogProps = {
  finding: LeakFinding | null;
  onOpenChange: (open: boolean) => void;
};

/**
 * Rewrites a stack variable that holds a pasted secret value to a `${secret:NAME}` reference. It
 * goes through the stack's own save, so the reference is approved there and stacks.manage applies.
 */
export function ReplaceLiteralDialog({ finding, onOpenChange }: ReplaceLiteralDialogProps) {
  const { t } = useTranslation('leakscan');
  const replace = useReplaceLiteral();
  return (
    <MutationConfirmDialog
      open={finding !== null}
      onOpenChange={onOpenChange}
      title={t('replace.title')}
      description={t('replace.description', {
        field: finding?.location.field ?? '',
        stack: finding?.resourceName ?? '',
        reference: secretReference(finding?.secretName ?? ''),
      })}
      confirmLabel={t('replace.confirm')}
      variant="caution"
      permission={PERM.STACKS_MANAGE}
      permissionEnvironmentId={finding?.environmentId || undefined}
      mutation={replace}
      variables={{ finding }}
    />
  );
}
