// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@resources/components/ui/Dialog';
import { Spinner } from '@resources/components/ui/Spinner';
import { useImageCleanupSchedule } from '@resources/hooks/useImageCleanup';
import { CleanupScheduleSummary } from './CleanupScheduleSummary';
import { DeleteCleanupScheduleDialog } from './DeleteCleanupScheduleDialog';
import { ImageCleanupScheduleForm } from './ImageCleanupScheduleForm';

type ImageCleanupScheduleDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

/** The "Cleanup schedule" panel of the Images page: what is saved for this environment, and its editor. */
export function ImageCleanupScheduleDialog({ open: isOpen, onOpenChange }: ImageCleanupScheduleDialogProps) {
  const { t } = useTranslation('images');
  const { data: schedule, isLoading, isError, error } = useImageCleanupSchedule(isOpen);
  const [deleteOpen, setDeleteOpen] = useState(false);

  return (
    <>
      <Dialog open={isOpen} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-xl">
          <DialogHeader>
            <DialogTitle>{t('cleanup.title')}</DialogTitle>
            <DialogDescription>{t('cleanup.description')}</DialogDescription>
          </DialogHeader>
          {isLoading && <Spinner />}
          {isError && (
            <p
              role="alert"
              className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs break-words whitespace-pre-wrap text-destructive"
            >
              {error.message}
            </p>
          )}
          {schedule === null && <p className="text-xs text-muted-foreground">{t('cleanup.none')}</p>}
          {schedule && <CleanupScheduleSummary schedule={schedule} />}
          {schedule !== undefined && (
            <ImageCleanupScheduleForm
              key={schedule?.updatedAt ?? 'new'}
              schedule={schedule}
              onCancel={() => onOpenChange(false)}
              onDelete={() => setDeleteOpen(true)}
              onSaved={() => onOpenChange(false)}
            />
          )}
        </DialogContent>
      </Dialog>
      <DeleteCleanupScheduleDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        onSuccess={() => onOpenChange(false)}
      />
    </>
  );
}
