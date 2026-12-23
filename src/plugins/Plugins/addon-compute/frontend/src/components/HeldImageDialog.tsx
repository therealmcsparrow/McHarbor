// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconAlertTriangle } from '@tabler/icons-react';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Button } from '@resources/components/ui/Button';
import { COMPUTE_PERM } from '../permissions';
import type { ComputeImage } from '../types';

function Detail({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <p className="text-xs text-muted-foreground">{label}</p>
      <code className="mt-1 block overflow-x-auto rounded bg-muted px-2 py-1.5 font-mono text-xs text-foreground">
        {value}
      </code>
    </div>
  );
}

/**
 * Asks what to do with an image that has no valid checksum.
 *
 * Closing it decides nothing: the image stays held and the question stays on its row.
 */
export function HeldImageDialog({
  image,
  onClose,
  onKeep,
  onDiscard,
}: {
  image: ComputeImage;
  onClose: () => void;
  onKeep: () => void;
  onDiscard: () => void;
}) {
  const { t } = useTranslation('compute');
  const mismatch = image.cache?.holdReason === 'checksum_mismatch';

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>{t(mismatch ? 'images.held.mismatchTitle' : 'images.held.missingTitle')}</DialogTitle>
          <DialogDescription>{image.displayName}</DialogDescription>
        </DialogHeader>

        <div className="space-y-4">
          <div className="flex items-start gap-3 rounded-md bg-warning/10 p-3">
            <IconAlertTriangle className="mt-0.5 h-5 w-5 shrink-0 text-warning" aria-hidden="true" />
            <p className="text-sm text-foreground">
              {t(mismatch ? 'images.held.mismatchBody' : 'images.held.missingBody')}
            </p>
          </div>

          <Detail label={t('images.add.sourceUrl')} value={image.sourceUrl} />
          {image.cache?.expectedChecksum && (
            <Detail label={t('images.held.expected')} value={image.cache.expectedChecksum} />
          )}
          {image.cache?.actualChecksum && <Detail label={t('images.held.actual')} value={image.cache.actualChecksum} />}
          {!mismatch && image.cache?.lastError && (
            <Detail label={t('images.held.reason')} value={image.cache.lastError} />
          )}

          <p className="text-xs text-muted-foreground">{t('images.unverified.recorded')}</p>
        </div>

        <DialogFooter>
          <Button variant="outline" permission={COMPUTE_PERM.DELETE} onClick={onDiscard}>
            {t('images.held.discard')}
          </Button>
          <Button variant="destructive" permission={COMPUTE_PERM.MANAGE} onClick={onKeep}>
            {t(mismatch ? 'images.held.keep' : 'images.unverified.acknowledge')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
