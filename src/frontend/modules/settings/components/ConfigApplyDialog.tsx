// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import {
  useApplyConfig,
  type ConfigApplyRequest,
  type ConfigApplyResult,
  type ConfigPlanSummary,
} from '../hooks/useConfigSync';

const NO_REQUEST: ConfigApplyRequest = { format: 'yaml', content: '', prune: false, fingerprint: '' };

type ConfigApplyDialogProps = {
  request: ConfigApplyRequest | null;
  summary: ConfigPlanSummary;
  onOpenChange: (open: boolean) => void;
  onSuccess?: (result: ConfigApplyResult) => void;
};

/**
 * ConfigApplyDialog confirms a reviewed plan. A plan with deletes is the
 * destructive variant; the server still refuses it if the state moved since.
 */
export function ConfigApplyDialog({ request, summary, onOpenChange, onSuccess }: ConfigApplyDialogProps) {
  const { t } = useTranslation('configsync');
  const apply = useApplyConfig();
  const counts = { create: summary.create, change: summary.change, delete: summary.delete };
  return (
    <MutationConfirmDialog
      open={request !== null}
      onOpenChange={onOpenChange}
      title={t('apply.title')}
      description={t('apply.description', counts)}
      confirmLabel={t('apply.confirm')}
      variant={summary.delete > 0 || (summary.widening ?? 0) > 0 ? 'destructive' : 'caution'}
      permission={PERM.CONFIG_SYNC_MANAGE}
      mutation={apply}
      variables={request ?? NO_REQUEST}
      onSuccess={onSuccess}
    >
      {summary.delete > 0 && (
        <p className="text-sm font-medium text-destructive">{t('apply.deleteWarning', { delete: summary.delete })}</p>
      )}
      {(summary.widening ?? 0) > 0 && (
        <p className="text-sm font-medium text-warning">{t('apply.wideningWarning', { widening: summary.widening })}</p>
      )}
    </MutationConfirmDialog>
  );
}
