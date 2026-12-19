// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconHourglass, IconUsers } from '@tabler/icons-react';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { FormField } from '@resources/components/ui/FormField';
import { Textarea } from '@resources/components/ui/Textarea';
import { formatDate } from '@resources/utils/format';
import { REVEAL_REASON_MIN_LENGTH, type Secret } from '../types';
import type { RevealGate } from '../hooks/useRevealGate';
import type { ApprovalRequest } from '../../hooks/useApprovals';
import { REVEAL_KEYS, useRequestReveal } from '../hooks/useSecretPolicy';
import { CancelRevealRequestDialog } from './CancelRevealRequestDialog';

type CancelRequestButtonProps = { secret: Secret; request: ApprovalRequest };

/** Withdraws the caller's open reveal request (pending, approved, or approved but lapsed). */
export function CancelRequestButton({ secret, request }: CancelRequestButtonProps) {
  const { t } = useTranslation('secrets');
  const [confirmCancel, setConfirmCancel] = useState(false);
  return (
    <>
      <Button variant="outline" permission={REVEAL_KEYS} onClick={() => setConfirmCancel(true)}>
        {t('policy.request.cancel')}
      </Button>
      <CancelRevealRequestDialog
        open={confirmCancel}
        onOpenChange={setConfirmCancel}
        secretId={secret.id}
        secretName={secret.name}
        approvalId={request.id}
      />
    </>
  );
}

type RevealRequestPanelProps = {
  secret: Secret;
  gate: RevealGate;
};

/**
 * The two-person half of the reveal dialog: ask a second person, then wait. The approver sees the
 * secret's name and the reason, never the value; the reveal itself happens later, once.
 */
export function RevealRequestPanel({ secret, gate }: RevealRequestPanelProps) {
  const { t } = useTranslation('secrets');
  const request = useRequestReveal();
  const [reason, setReason] = useState('');
  const reasonValid = reason.trim().length >= REVEAL_REASON_MIN_LENGTH;
  const approvals = secret.policy?.revealApprovers ?? 1;

  if (gate.state === 'waiting' && gate.request) {
    const pending = gate.request;
    return (
      <div className="space-y-3">
        <Alert variant="info" icon={<IconHourglass className="size-4" />} title={t('policy.request.waitingTitle')}>
          {t('policy.request.waitingBody', {
            count: pending.approvalsCount,
            required: pending.requiredApprovers,
            date: formatDate(pending.expiresAt),
          })}
        </Alert>
        <CancelRequestButton secret={secret} request={pending} />
      </div>
    );
  }

  return (
    <div className="space-y-3">
      <Alert variant="warning" icon={<IconUsers className="size-4" />} title={t('policy.request.neededTitle')}>
        {t('policy.request.neededBody', { count: approvals })}
      </Alert>
      {gate.request && (
        <div className="flex flex-wrap items-center gap-3">
          <p className="text-sm text-muted-foreground">{t('policy.request.lapsed')}</p>
          <CancelRequestButton secret={secret} request={gate.request} />
        </div>
      )}
      <FormField label={t('reveal.reason')} description={t('reveal.reasonHint')}>
        <Textarea
          value={reason}
          onChange={(entry) => setReason(entry.target.value)}
          rows={3}
          placeholder={t('reveal.reasonPlaceholder')}
        />
      </FormField>
      {request.isError && (
        <Alert variant="destructive" title={t('policy.request.failed')}>
          {request.error.message}
        </Alert>
      )}
      <Button
        permission={REVEAL_KEYS}
        disabled={!reasonValid || request.isPending}
        onClick={() => request.mutate({ id: secret.id, reason: reason.trim() })}
      >
        {t('policy.request.submit')}
      </Button>
    </div>
  );
}
