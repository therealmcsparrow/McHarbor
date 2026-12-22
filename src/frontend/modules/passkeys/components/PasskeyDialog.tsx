// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState, type FormEvent, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { StepUpFields } from '@resources/components/secrets/StepUpFields';
import type { StepUp } from '../hooks/useManagePasskeys';

type PasskeyDialogProps = {
  title: string;
  description: string;
  submitLabel: string;
  destructive?: boolean;
  ready?: boolean;
  busy: boolean;
  error?: string;
  children?: ReactNode;
  onClose: () => void;
  onSubmit: (proof: StepUp) => void;
};

/** Adding or removing one's own passkey, confirmed with the password, a code or another passkey. Mount it to open it. */
export function PasskeyDialog({
  title,
  description,
  submitLabel,
  destructive = false,
  ready = true,
  busy,
  error,
  children,
  onClose,
  onSubmit,
}: PasskeyDialogProps) {
  const { t } = useTranslation('common');
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');

  const submit = (e: FormEvent) => {
    e.preventDefault();
    onSubmit({ password: password || undefined, totpCode: totpCode || undefined });
    // A proof works once, so a second try needs a new check.
    setTotpCode('');
  };

  return (
    <Dialog open onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-md">
        <form onSubmit={submit}>
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>{description}</DialogDescription>
          </DialogHeader>
          <div className="flex flex-col gap-4 py-4">
            {children}
            <StepUpFields password={password} totpCode={totpCode} onPassword={setPassword} onTotpCode={setTotpCode} />
            {error && <Alert variant="destructive">{error}</Alert>}
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              {t('actions.cancel')}
            </Button>
            <Button
              type="submit"
              variant={destructive ? 'destructive' : 'default'}
              disabled={!ready || busy || (password === '' && totpCode === '')}
            >
              {submitLabel}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
