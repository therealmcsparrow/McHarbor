// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconLock } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { PERM } from '@core/auth/permissionKeys';
import { ViewSealedFilesDialog } from '@resources/components/secrets/ViewSealedFilesDialog';

type SealedMountsPanelProps = {
  owners: string[];
  environmentId?: string | null;
};

/** The resource-side entry to its sealed mounts: shown only when it has one, gated by secrets.mount.view. */
export function SealedMountsPanel({ owners, environmentId }: SealedMountsPanelProps) {
  const { t } = useTranslation('secrets');
  const [openOwner, setOpenOwner] = useState<string | null>(null);
  if (owners.length === 0) return null;

  return (
    <section
      className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-card p-3"
      aria-label={t('sealed.panel.label')}
    >
      <p className="flex items-center gap-2 text-sm text-foreground">
        <IconLock className="size-4 text-muted-foreground" aria-hidden="true" />
        {t('sealed.panel.summary')}
      </p>
      <div className="flex gap-2">
        {owners.map((owner) => (
          <Button
            key={owner}
            size="sm"
            variant="outline"
            permission={PERM.SECRETS_MOUNT_VIEW}
            permissionEnvironmentId={environmentId ?? undefined}
            onClick={() => setOpenOwner(owner)}
          >
            {t('sealed.view.button')}
          </Button>
        ))}
      </div>
      {openOwner && (
        <ViewSealedFilesDialog
          open
          onOpenChange={(next) => !next && setOpenOwner(null)}
          owner={openOwner}
          environmentId={environmentId}
        />
      )}
    </section>
  );
}
