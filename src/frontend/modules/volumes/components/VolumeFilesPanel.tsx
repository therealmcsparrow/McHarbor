// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { IconArrowUp, IconChevronRight, IconFolderPlus, IconRefresh, IconUpload } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { usePermission } from '@core/auth/usePermission';
import { Button } from '@resources/components/ui/Button';
import { EmptyState } from '@resources/components/ui/EmptyState';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { PlainButton } from '@resources/components/ui/PlainButton';
import { Spinner } from '@resources/components/ui/Spinner';
import { useEnvironmentStore } from '@resources/stores/environment';
import {
  downloadVolumeFile,
  joinVolumePath,
  parentVolumePath,
  useVolumeFiles,
  type VolumeFileEntry,
} from '../hooks/useVolumeFiles';
import { DeleteVolumeFileDialog } from './DeleteVolumeFileDialog';
import { EditVolumeFileDialog } from './EditVolumeFileDialog';
import { RunningContainersWarning } from './RunningContainersWarning';
import { NewFolderDialog, RenameVolumeFileDialog, UploadVolumeFilesDialog } from './VolumeFileDialogs';
import { VolumeFilesTable, type VolumeFileAction } from './VolumeFilesTable';

type Dialog =
  | { kind: 'none' }
  | { kind: 'upload' | 'newFolder' }
  | { kind: 'rename' | 'delete' | 'edit'; path: string };

/** The Files tab: one folder of the volume at a time, read through the server's helper container. */
export function VolumeFilesPanel({ volumeName }: { volumeName: string }) {
  const { t } = useTranslation('volumes');
  const envId = useEnvironmentStore((s) => s.currentId);
  const canBrowse = usePermission(PERM.VOLUMES_BROWSE);
  const [path, setPath] = useState('');
  const [dialog, setDialog] = useState<Dialog>({ kind: 'none' });
  const [rowErrors, setRowErrors] = useState<Record<string, string>>({});
  const files = useVolumeFiles(volumeName, path, canBrowse);
  const running = files.data?.runningContainers ?? [];
  const busy = files.isFetching && files.isPlaceholderData;
  const closeDialog = () => setDialog({ kind: 'none' });

  const openFolder = (next: string) => {
    setRowErrors({});
    setPath(next);
  };

  const onAction = (action: VolumeFileAction, entry: VolumeFileEntry) => {
    const target = joinVolumePath(path, entry.name);
    if (action === 'open') {
      openFolder(target);
    } else if (action === 'download') {
      // A download is not a mutation, so its refusal lands on the row instead of the toast cache.
      setRowErrors((prev) => ({ ...prev, [entry.name]: '' }));
      downloadVolumeFile(envId, volumeName, entry, target).catch((err: unknown) =>
        setRowErrors((prev) => ({ ...prev, [entry.name]: err instanceof Error ? err.message : String(err) })),
      );
    } else {
      setDialog({ kind: action, path: target });
    }
  };

  if (!canBrowse) {
    return (
      <EmptyState
        title={t('detail.tabs.files')}
        description={t('permission.requires', { ns: 'common', permission: PERM.VOLUMES_BROWSE })}
      />
    );
  }

  const crumbs = path === '' ? [] : path.split('/');

  return (
    <div className="mc-glass flex min-h-0 flex-col gap-3 rounded-lg p-4">
      <div className="flex flex-wrap items-center gap-2">
        <Button
          variant="outline"
          size="icon"
          aria-label={t('files.up')}
          disabled={path === '' || busy}
          onClick={() => openFolder(parentVolumePath(path))}
        >
          <IconArrowUp className="size-4" />
        </Button>
        <nav
          aria-label={t('files.breadcrumb')}
          className="flex min-w-0 flex-1 flex-wrap items-center gap-1 font-mono text-sm"
        >
          <PlainButton className="text-muted-foreground hover:text-foreground" onClick={() => openFolder('')}>
            {t('files.root')}
          </PlainButton>
          {crumbs.map((crumb, i) => (
            <span key={crumbs.slice(0, i + 1).join('/')} className="flex items-center gap-1">
              <IconChevronRight className="size-3 text-muted-foreground" aria-hidden="true" />
              <PlainButton
                className="text-foreground hover:underline"
                onClick={() => openFolder(crumbs.slice(0, i + 1).join('/'))}
              >
                {crumb}
              </PlainButton>
            </span>
          ))}
        </nav>
        <Button variant="outline" size="icon" aria-label={t('files.refresh')} onClick={() => void files.refetch()}>
          <IconRefresh className="size-4" />
        </Button>
        <Button
          variant="outline"
          permission={PERM.VOLUMES_WRITE}
          permissionEnvironmentId={envId || undefined}
          onClick={() => setDialog({ kind: 'newFolder' })}
        >
          <IconFolderPlus className="size-4" />
          {t('files.newFolder')}
        </Button>
        <Button
          permission={PERM.VOLUMES_WRITE}
          permissionEnvironmentId={envId || undefined}
          onClick={() => setDialog({ kind: 'upload' })}
        >
          <IconUpload className="size-4" />
          {t('files.upload')}
        </Button>
      </div>

      <RunningContainersWarning names={running} />

      <div className="min-h-[12rem] overflow-auto rounded-md border border-border" aria-busy={files.isFetching}>
        {files.isPending && (
          <div className="flex min-h-[12rem] items-center justify-center">
            <Spinner />
          </div>
        )}
        {files.isError && (
          <ErrorState
            variant="inline"
            title={t('files.loadFailed')}
            error={files.error}
            onRetry={() => void files.refetch()}
            className="m-3"
          />
        )}
        {files.data && !files.isError && files.data.entries.length === 0 && (
          <p className="p-4 text-sm text-muted-foreground">{t('files.empty')}</p>
        )}
        {files.data && !files.isError && files.data.entries.length > 0 && (
          <VolumeFilesTable entries={files.data.entries} rowErrors={rowErrors} busy={busy} onAction={onAction} />
        )}
      </div>
      {files.data?.truncated && !files.isError && (
        <p className="text-xs text-muted-foreground">{t('files.truncated', { count: files.data.entries.length })}</p>
      )}

      <UploadVolumeFilesDialog
        volumeName={volumeName}
        dir={path}
        open={dialog.kind === 'upload'}
        runningContainers={running}
        onOpenChange={(next) => !next && closeDialog()}
      />
      <NewFolderDialog
        volumeName={volumeName}
        dir={path}
        open={dialog.kind === 'newFolder'}
        runningContainers={running}
        onOpenChange={(next) => !next && closeDialog()}
      />
      <RenameVolumeFileDialog
        volumeName={volumeName}
        path={dialog.kind === 'rename' ? dialog.path : null}
        runningContainers={running}
        onOpenChange={(next) => !next && closeDialog()}
      />
      <EditVolumeFileDialog
        volumeName={volumeName}
        path={dialog.kind === 'edit' ? dialog.path : null}
        runningContainers={running}
        onOpenChange={(next) => !next && closeDialog()}
      />
      <DeleteVolumeFileDialog
        volumeName={volumeName}
        path={dialog.kind === 'delete' ? dialog.path : null}
        runningContainers={running}
        onOpenChange={(next) => !next && closeDialog()}
      />
    </div>
  );
}
