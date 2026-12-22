// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconCopy } from '@tabler/icons-react';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { Checkbox } from '@resources/components/ui/Checkbox';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Label } from '@resources/components/ui/Label';

/**
 * Shows a secret the server returns once (recovery key, master key). It cannot be closed until the
 * operator ticks that they stored it, because nothing can show it again.
 */
export function ShowOnceDialog({
  secret,
  title,
  description,
  onDone,
}: {
  secret: string | null;
  title: string;
  description: string;
  onDone: () => void;
}) {
  const { t } = useTranslation('unseal');
  const [stored, setStored] = useState(false);
  const [copied, setCopied] = useState(false);
  const ackId = useId();

  const finish = () => {
    setStored(false);
    setCopied(false);
    onDone();
  };

  return (
    <Dialog
      open={secret !== null}
      onOpenChange={(next) => {
        if (!next && stored) finish();
      }}
    >
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-4">
          <Alert variant="warning" description={t('showOnce.warning')} />
          <code className="block rounded-md border border-border bg-muted p-3 font-mono text-sm break-all text-foreground">
            {secret}
          </code>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="self-start"
            onClick={() => {
              void navigator.clipboard?.writeText(secret ?? '').then(() => setCopied(true));
            }}
          >
            <IconCopy className="size-4" aria-hidden="true" />
            {copied ? t('showOnce.copied') : t('showOnce.copy')}
          </Button>
          <div className="flex items-start gap-3">
            <Checkbox id={ackId} checked={stored} onCheckedChange={(next) => setStored(next === true)} />
            <Label htmlFor={ackId} className="cursor-pointer">
              {t('showOnce.acknowledge')}
            </Label>
          </div>
        </div>
        <DialogFooter>
          <Button disabled={!stored} onClick={finish}>
            {t('showOnce.done')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
