// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { usePruneImages } from '@resources/hooks/useImages';
import { usePrunePreview } from '@resources/hooks/useImageCleanup';
import { PERM } from '@core/auth/permissionKeys';
import { DEFAULT_PRUNE_FIELDS, PruneOptionsFields, toPruneOptions, type PruneFieldValues } from './PruneOptionsFields';
import { PrunePreviewTable } from './PrunePreviewTable';

type PruneImagesDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function PruneImagesDialog({ open: isOpen, onOpenChange, onSuccess }: PruneImagesDialogProps) {
  const { t } = useTranslation('images');
  const pruneImages = usePruneImages();
  const preview = usePrunePreview();
  const { reset: resetPreview } = preview;
  const [fields, setFields] = useState<PruneFieldValues>(DEFAULT_PRUNE_FIELDS);
  const options = useMemo(() => toPruneOptions(fields), [fields]);

  // The fields belong to this component and outlive the dialog, so closing puts them back to the defaults.
  function handleOpenChange(next: boolean) {
    if (!next) {
      setFields(DEFAULT_PRUNE_FIELDS);
      resetPreview();
    }
    onOpenChange(next);
  }

  function change(patch: Partial<PruneFieldValues>) {
    setFields((current) => ({ ...current, ...patch }));
    // A preview of other filters would mislead about what Confirm removes.
    resetPreview();
  }

  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={handleOpenChange}
      title={t('pruneUnused')}
      description={t('pruneDescription')}
      confirmLabel={t('pruneUnused')}
      // Not IMAGES_DELETE: POST /images/prune is gated on images.manage in the images routes.go.
      permission={PERM.IMAGES_MANAGE}
      mutation={pruneImages}
      variables={options}
      onSuccess={onSuccess}
    >
      <PruneOptionsFields value={fields} onChange={change} />
      <div className="space-y-2">
        <Button
          variant="outline"
          size="sm"
          permission={PERM.IMAGES_MANAGE}
          disabled={preview.isPending}
          onClick={() => preview.mutate(options)}
        >
          {t('cleanup.preview.button')}
        </Button>
        {preview.isError && (
          <p
            role="alert"
            className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs break-words whitespace-pre-wrap text-destructive"
          >
            {preview.error.message}
          </p>
        )}
        {preview.data && <PrunePreviewTable outcome={preview.data} />}
      </div>
    </MutationConfirmDialog>
  );
}
