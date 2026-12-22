// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconCopy } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { ManualCopyDialog } from '@resources/components/ManualCopyDialog';
import { useFlash } from '@resources/hooks/useFlash';
import { copyToClipboard } from '@resources/utils/clipboard';
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from '@resources/components/ui/Dialog';
import type { APIKeySecrets } from '../hooks/useAPIKeys';

type APIKeyTokenDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  keyResult: APIKeySecrets;
};

type SecretRowProps = {
  value: string;
  copyLabel: string;
  copiedLabel: string;
};

/** One secret with its copy button; falls back to a manual-copy dialog when the clipboard is refused. */
function SecretRow({ value, copyLabel, copiedLabel }: SecretRowProps) {
  const { flashing: copied, flash: flashCopied } = useFlash();
  const [manualOpen, setManualOpen] = useState(false);

  const handleCopy = async () => {
    const result = await copyToClipboard(value);
    if (!result.ok) {
      setManualOpen(true);
      return;
    }
    flashCopied();
  };

  return (
    <div className="space-y-1">
      <div className="flex items-center gap-2 rounded-lg border border-border bg-muted/50 p-3">
        <code className="flex-1 font-mono text-sm break-all">{value}</code>
        <Button variant="outline" size="sm" onClick={() => void handleCopy()} aria-label={copyLabel}>
          <IconCopy className="size-4" />
        </Button>
      </div>
      {copied && <p className="text-sm text-success">{copiedLabel}</p>}
      <ManualCopyDialog open={manualOpen} onOpenChange={setManualOpen} value={value} />
    </div>
  );
}

// The api_keys row stores only a hash of the key and a sealed signing secret, so this dialog is
// the one place either plaintext exists. Create, rotate (RotateAPIKeyDialog) and an edit that
// turns signed requests on all end here.
export function APIKeyTokenDialog({ open: isOpen, onOpenChange, keyResult }: APIKeyTokenDialogProps) {
  const { t } = useTranslation('security');
  const { key, signingSecret } = keyResult;

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{key ? t('apiKeys.createKey') : t('apiKeys.signing.secretTitle')}</DialogTitle>
          <DialogDescription>{key ? t('apiKeys.keyWarning') : t('apiKeys.signing.secretWarning')}</DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-2">
          {key && <SecretRow value={key} copyLabel={t('apiKeys.copyKey')} copiedLabel={t('apiKeys.keyCopied')} />}
          {signingSecret && (
            <div className="space-y-2">
              {key && (
                <>
                  <p className="text-sm font-medium">{t('apiKeys.signing.secretTitle')}</p>
                  <p className="text-sm text-muted-foreground">{t('apiKeys.signing.secretWarning')}</p>
                </>
              )}
              <SecretRow
                value={signingSecret}
                copyLabel={t('apiKeys.signing.copySecret')}
                copiedLabel={t('apiKeys.signing.secretCopied')}
              />
            </div>
          )}
        </div>

        <DialogFooter>
          <Button onClick={() => onOpenChange(false)}>{t('actions.close', { ns: 'common' })}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
