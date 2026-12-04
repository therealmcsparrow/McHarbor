// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useApplyGitConfig, type ConfigGitApplyRequest, type ConfigGitApplyResult } from '../hooks/useConfigGitSource';
import type { ConfigPlanSummary } from '../hooks/useConfigSync';

const NO_REQUEST: ConfigGitApplyRequest = { commit: '', fingerprint: '' };

type ConfigGitApplyDialogProps = {
  request: ConfigGitApplyRequest | null;
  summary: ConfigPlanSummary;
  onOpenChange: (open: boolean) => void;
  onSuccess?: (result: ConfigGitApplyResult) => void;
};

/**
 * ConfigGitApplyDialog applies one reviewed commit. The request pins the commit
 * and fingerprint, so a push after the plan is never applied unreviewed.
 */
export function ConfigGitApplyDialog({ request, summary, onOpenChange, onSuccess }: ConfigGitApplyDialogProps) {
  const { t } = useTranslation('configsync');
  const apply = useApplyGitConfig();
  const widening = summary.widening ?? 0;
  return (
    <MutationConfirmDialog
      open={request !== null}
      onOpenChange={onOpenChange}
      title={t('git.applyTitle', { commit: (request?.commit ?? '').slice(0, 12) })}
      description={t('apply.description', { create: summary.create, change: summary.change, delete: summary.delete })}
      confirmLabel={t('apply.confirm')}
      variant={summary.delete > 0 || widening > 0 ? 'destructive' : 'caution'}
      permission={PERM.CONFIG_SYNC_MANAGE}
      mutation={apply}
      // ApplyAccepting in configsync/service.go refuses a plan with widening steps
      // unless acceptWidening is set, and confirming here is that acceptance.
      variables={request ? { ...request, acceptWidening: widening > 0 } : NO_REQUEST}
      onSuccess={onSuccess}
    >
      {summary.delete > 0 && (
        <p className="text-sm font-medium text-destructive">{t('apply.deleteWarning', { delete: summary.delete })}</p>
      )}
      {widening > 0 && <p className="text-sm font-medium text-warning">{t('apply.wideningWarning', { widening })}</p>}
    </MutationConfirmDialog>
  );
}
