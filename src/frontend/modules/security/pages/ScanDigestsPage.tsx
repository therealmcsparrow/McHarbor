// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPlus } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { TablePage } from '@resources/layout/TablePage';
import { PERM } from '@core/auth/permissionKeys';
import { useScanDigests, type ScanDigest } from '../hooks/useScanDigests';
import { useScanDigestColumns } from '../hooks/useScanDigestColumns';
import { ScanDigestDialog } from '../components/ScanDigestDialog';
import { DeleteScanDigestDialog } from '../components/DeleteScanDigestDialog';

export default function ScanDigestsPage() {
  const { t } = useTranslation('security');
  const digests = useScanDigests();
  const [editing, setEditing] = useState<ScanDigest | null>(null);
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState<ScanDigest | null>(null);

  const columns = useScanDigestColumns({ onEdit: setEditing, onDelete: setDeleting });

  if (digests.isError) {
    return <ErrorState error={digests.error} onRetry={() => void digests.refetch()} />;
  }

  return (
    <>
      <TablePage
        id="scan-digests"
        title={t('scanDigests.title')}
        description={t('scanDigests.description')}
        actions={
          <Button permission={PERM.SCANS_DIGESTS_MANAGE} onClick={() => setCreating(true)}>
            <IconPlus className="size-4" aria-hidden="true" />
            {t('scanDigests.create')}
          </Button>
        }
        toolbar={{
          columns: true,
          density: true,
          refresh: { onRefresh: () => void digests.refetch(), isFetching: digests.isFetching },
        }}
        columns={columns}
        data={digests.data ?? []}
        loading={digests.isLoading}
        empty={{ title: t('scanDigests.emptyTitle'), description: t('scanDigests.emptyDescription') }}
        getRowId={(d) => d.id}
      />
      <ScanDigestDialog
        open={creating || editing !== null}
        digest={editing}
        onClose={() => {
          setCreating(false);
          setEditing(null);
        }}
      />
      <DeleteScanDigestDialog digest={deleting} onOpenChange={(isOpen) => !isOpen && setDeleting(null)} />
    </>
  );
}
