// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Button } from '@resources/components/ui/Button';
import { Textarea } from '@resources/components/ui/Textarea';
import { PERM } from '@core/auth/permissionKeys';
import { useAcknowledgeFinding, type LeakFinding } from '../hooks/useLeakscan';

const MIN_REASON = 10;

type AcknowledgeFindingDialogProps = {
  finding: LeakFinding | null;
  onOpenChange: (open: boolean) => void;
};

/** Accepts a finding with a reason; the reason is the audit trail, so it is required. */
export function AcknowledgeFindingDialog({ finding, onOpenChange }: AcknowledgeFindingDialogProps) {
  const { t } = useTranslation('leakscan');
  const ack = useAcknowledgeFinding();
  const [reason, setReason] = useState('');
  const tooShort = reason.trim().length < MIN_REASON;

  const setDialogOpen = (isOpen: boolean) => {
    if (!isOpen) {
      setReason('');
      ack.reset();
    }
    onOpenChange(isOpen);
  };

  const submit = () => {
    if (!finding || tooShort || ack.isPending) return;
    ack.mutate({ id: finding.id, reason: reason.trim() }, { onSuccess: () => setDialogOpen(false) });
  };

  return (
    <Dialog open={finding !== null} onOpenChange={setDialogOpen}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('ack.title', { name: finding?.secretName ?? '' })}</DialogTitle>
          <DialogDescription>{t('ack.description')}</DialogDescription>
        </DialogHeader>
        <div className="space-y-2 py-2">
          <label htmlFor="leak-ack-reason" className="text-sm font-medium text-foreground">
            {t('ack.reasonLabel')}
          </label>
          <Textarea
            id="leak-ack-reason"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder={t('ack.reasonPlaceholder')}
            rows={3}
          />
          <p className="text-xs text-muted-foreground">{t('ack.reasonHint', { count: MIN_REASON })}</p>
          {ack.isError && (
            <p
              role="alert"
              className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs break-words whitespace-pre-wrap text-destructive"
            >
              {ack.error.message}
            </p>
          )}
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => setDialogOpen(false)}>
            {t('actions.cancel', { ns: 'common' })}
          </Button>
          <Button permission={PERM.LEAKSCAN_MANAGE} onClick={submit} disabled={tooShort || ack.isPending}>
            {t('ack.confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
