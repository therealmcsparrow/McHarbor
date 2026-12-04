// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import type { ConfigApplyResult, ConfigPlanSummary } from '../hooks/useConfigSync';
import { useApplyStackGitRestore, type StackGitRestoreRequest } from '../hooks/useStackGitBackup';

const NO_REQUEST: StackGitRestoreRequest = {
  planId: '',
  commit: '',
  prune: false,
  fingerprint: '',
};

type StackGitRestoreDialogProps = {
  request: StackGitRestoreRequest | null;
  summary: ConfigPlanSummary;
  /** Environment the plan is scoped to; empty for a plan that covers every environment. */
  environmentId?: string;
  onOpenChange: (open: boolean) => void;
  onSuccess?: (result: ConfigApplyResult) => void;
};

/**
 * StackGitRestoreDialog confirms a reviewed restore plan. Applying overwrites
 * stack Compose files and variables, so it is always the destructive variant;
 * the server still refuses it if the state moved since the preview.
 */
export function StackGitRestoreDialog({
  request,
  summary,
  environmentId,
  onOpenChange,
  onSuccess,
}: StackGitRestoreDialogProps) {
  const { t } = useTranslation('configsync');
  const apply = useApplyStackGitRestore();
  return (
    <MutationConfirmDialog
      open={request !== null}
      onOpenChange={onOpenChange}
      title={t('stackGit.restore.confirmTitle')}
      description={t('stackGit.restore.confirmDescription', {
        create: summary.create,
        change: summary.change,
        delete: summary.delete,
      })}
      confirmLabel={t('stackGit.restore.confirm')}
      variant="destructive"
      permission={PERM.RESTORE_RUN}
      permissionEnvironmentId={environmentId}
      mutation={apply}
      variables={request ?? NO_REQUEST}
      onSuccess={onSuccess}
    >
      {summary.delete > 0 && (
        <p className="text-sm font-medium text-destructive">
          {t('stackGit.restore.deleteWarning', { delete: summary.delete })}
        </p>
      )}
    </MutationConfirmDialog>
  );
}
