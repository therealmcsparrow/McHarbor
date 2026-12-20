// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useApprovalCategoryLabel } from '../../hooks/useApprovalCategoryLabel';
import { Input } from '@resources/components/ui/Input';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Textarea } from '@resources/components/ui/Textarea';
import { PERM } from '@core/auth/permissionKeys';
import { needsStepUp, stepUpScopeOf, useDecideApproval, type ApprovalRequest } from '../../hooks/useApprovals';

type ApprovalDecisionDialogProps = {
  request: ApprovalRequest | null;
  approve: boolean;
  onOpenChange: (open: boolean) => void;
};

export function ApprovalDecisionDialog({ request, approve, onOpenChange }: ApprovalDecisionDialogProps) {
  const { t } = useTranslation('security');
  const categoryLabel = useApprovalCategoryLabel();
  const decide = useDecideApproval();
  const [note, setNote] = useState('');
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const stepUp = needsStepUp(request, approve);
  const scope = stepUpScopeOf(request);

  const values = {
    category: request ? categoryLabel(request.category) : '',
    resource: request?.resourceName || request?.path || '',
    requester: request?.requesterName ?? '',
  };

  return (
    <MutationConfirmDialog
      open={request !== null}
      onOpenChange={(isOpen) => {
        if (!isOpen) {
          setNote('');
          setPassword('');
          setTotpCode('');
        }
        onOpenChange(isOpen);
      }}
      title={approve ? t('governance.approvals.approveTitle') : t('governance.approvals.denyTitle')}
      description={
        approve
          ? t('governance.approvals.approveDescription', values)
          : t('governance.approvals.denyDescription', values)
      }
      confirmLabel={approve ? t('governance.approvals.approve') : t('governance.approvals.deny')}
      variant={approve ? 'caution' : 'destructive'}
      permission={PERM.APPROVALS_DECIDE}
      mutation={decide}
      disabled={stepUp && password === '' && totpCode === ''}
      variables={{
        id: request?.id ?? '',
        approve,
        note,
        stepUp: stepUp ? { scope, password: password || undefined, totpCode: totpCode || undefined } : undefined,
      }}
    >
      <label className="block space-y-1">
        <span className="text-xs font-medium text-muted-foreground">{t('governance.approvals.note')}</span>
        <Textarea
          value={note}
          onChange={(e) => setNote(e.target.value)}
          placeholder={t('governance.approvals.notePlaceholder')}
          rows={3}
        />
      </label>
      {stepUp && (
        <div className="space-y-2">
          <p className="text-xs text-muted-foreground">
            {request?.stepUpScope
              ? t('governance.approvals.stepUpHintScope', { scope })
              : t('governance.approvals.stepUpHint')}
          </p>
          <label className="block space-y-1">
            <span className="text-xs font-medium text-muted-foreground">{t('governance.approvals.password')}</span>
            <PasswordInput value={password} onChange={(e) => setPassword(e.target.value)} />
          </label>
          <label className="block space-y-1">
            <span className="text-xs font-medium text-muted-foreground">{t('governance.approvals.totp')}</span>
            <Input
              variant="outline"
              value={totpCode}
              onChange={(e) => setTotpCode(e.target.value)}
              inputMode="numeric"
              autoComplete="one-time-code"
            />
          </label>
        </div>
      )}
    </MutationConfirmDialog>
  );
}
