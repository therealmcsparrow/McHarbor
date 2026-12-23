// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import type { useEvictImage, useFetchImage } from '../hooks/useCompute';
import type { ComputeImage } from '../types';
import { HeldImageDialog } from './HeldImageDialog';
import { UnverifiedImageDialog } from './UnverifiedImageDialog';
import { UploadImageDialog } from './UploadImageDialog';

interface ImageDialogsProps {
  environmentId: string;
  uploading: boolean;
  onCloseUpload: () => void;
  unverified: ComputeImage | null;
  onCloseUnverified: () => void;
  held: ComputeImage | null;
  onCloseHeld: () => void;
  evicting: ComputeImage | null;
  onCloseEvict: () => void;
  fetchImage: ReturnType<typeof useFetchImage>;
  evict: ReturnType<typeof useEvictImage>;
}

export function ImageDialogs({
  environmentId,
  uploading,
  onCloseUpload,
  unverified,
  onCloseUnverified,
  held,
  onCloseHeld,
  evicting,
  onCloseEvict,
  fetchImage,
  evict,
}: ImageDialogsProps) {
  const { t } = useTranslation('compute');

  return (
    <>
      {uploading && <UploadImageDialog onClose={onCloseUpload} />}

      {unverified && (
        <UnverifiedImageDialog
          image={unverified}
          onClose={onCloseUnverified}
          onConfirm={() => {
            fetchImage.mutate({
              imageId: unverified.id,
              environmentId,
              // Without it the service refuses a source with no checksum; the waiver lands in the audit row.
              acknowledgeUnverified: true,
            });
            onCloseUnverified();
          }}
        />
      )}

      {held && (
        <HeldImageDialog
          image={held}
          onClose={onCloseHeld}
          onKeep={() => {
            fetchImage.mutate({
              imageId: held.id,
              environmentId,
              acknowledgeUnverified: true,
              acceptChecksum: held.cache?.actualChecksum,
            });
            onCloseHeld();
          }}
          onDiscard={() => {
            evict.mutate({ imageId: held.id, environmentId });
            onCloseHeld();
          }}
        />
      )}

      {evicting && (
        <ConfirmDialog
          open
          onOpenChange={(isOpen) => !isOpen && onCloseEvict()}
          title={t('images.evict.title', { name: evicting.displayName })}
          description={t('images.evict.body')}
          confirmLabel={t('images.evict.submit')}
          variant="destructive"
          onConfirm={() => {
            evict.mutate({ imageId: evicting.id, environmentId }, { onSuccess: () => onCloseEvict() });
          }}
        />
      )}
    </>
  );
}
