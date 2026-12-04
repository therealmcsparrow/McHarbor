// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconCheck, IconCopy } from '@tabler/icons-react';
import { ManualCopyDialog } from '@resources/components/ManualCopyDialog';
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
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { copyToClipboard } from '@resources/utils/clipboard';
import type { UpdateWebhook, UpdateWebhookSecret } from '../hooks/useUpdateWebhooks';

type Props = {
  webhook: UpdateWebhookSecret | null;
  onClose: () => void;
};

/** Docker Hub cannot sign or set headers, so its secret travels in the URL; the others keep the URL bare. */
export function webhookDeliveryUrl(webhook: Pick<UpdateWebhook, 'kind' | 'path'> & { secret?: string }): string {
  const base = `${window.location.origin}${webhook.path}`;
  return webhook.kind === 'dockerhub' && webhook.secret ? `${base}?token=${encodeURIComponent(webhook.secret)}` : base;
}

/** The one place a webhook secret is ever rendered; the parent drops the value on close. */
export function UpdateWebhookRevealDialog({ webhook, onClose }: Props) {
  const { t } = useTranslation('settings');
  const [copied, setCopied] = useState<'url' | 'secret' | null>(null);
  const [manual, setManual] = useState<string | null>(null);
  const url = webhook ? webhookDeliveryUrl(webhook) : '';

  const copy = async (what: 'url' | 'secret', value: string) => {
    const result = await copyToClipboard(value);
    if (result.ok) setCopied(what);
    else setManual(value);
  };

  const dismiss = () => {
    setCopied(null);
    onClose();
  };

  const field = (isUrl: boolean, value: string | undefined) => (
    <FormField label={t(isUrl ? 'updates.webhooks.urlLabel' : 'updates.webhooks.secretLabel')}>
      <div className="flex items-center gap-2">
        <Input variant="outline" readOnly className="font-mono" value={value} autoComplete="off" />
        <Button
          variant="outline"
          size="icon"
          aria-label={t(isUrl ? 'updates.webhooks.copyUrl' : 'updates.webhooks.copySecret')}
          onClick={() => value !== undefined && void copy(isUrl ? 'url' : 'secret', value)}
        >
          {copied === (isUrl ? 'url' : 'secret') ? (
            <IconCheck className="size-4 text-success" />
          ) : (
            <IconCopy className="size-4" />
          )}
        </Button>
      </div>
    </FormField>
  );

  return (
    <>
      <Dialog open={webhook !== null} onOpenChange={(isOpen) => !isOpen && dismiss()}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('updates.webhooks.revealTitle', { name: webhook?.name ?? '' })}</DialogTitle>
            <DialogDescription>{t(`updates.webhooks.hint.${webhook?.kind ?? 'generic'}`)}</DialogDescription>
          </DialogHeader>
          <Alert variant="warning" title={t('updates.webhooks.warningTitle')}>
            {t('updates.webhooks.warningBody')}
          </Alert>
          {field(true, url)}
          {webhook?.kind !== 'dockerhub' && field(false, webhook?.secret)}
          <DialogFooter>
            <Button onClick={dismiss}>{t('actions.close', { ns: 'common' })}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <ManualCopyDialog
        open={manual !== null}
        onOpenChange={(isOpen) => !isOpen && setManual(null)}
        value={manual ?? ''}
        title={t('clipboard.manualCopyTitle', { ns: 'common' })}
        description={t('clipboard.manualCopyDescription', { ns: 'common' })}
      />
    </>
  );
}
