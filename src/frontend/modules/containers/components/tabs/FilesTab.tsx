// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconFolderOpen } from '@tabler/icons-react';
import { Spinner } from '@resources/components/ui/Spinner';
import { useContainerFiles, useDeleteFile } from '../../hooks/useContainerFiles';
import { useEnvironmentStore } from '@resources/stores/environment';
import { usePermission } from '@core/auth/usePermission';
import { PERM } from '@core/auth/permissionKeys';
import type { FileEntry, ContainerMount } from '@core/types/docker';
import { sealedOwnersOf } from '@resources/utils/sealed';
import { QuickAccessCards } from './QuickAccessCards';
import { FilesTabToolbar } from './FilesTabToolbar';
import { FilesTabDialogs } from './FilesTabDialogs';
import { FilesTabRow } from './FilesTabRow';
import { useContainerHostSelfGate } from '../../hooks/useHostSelfGate';
import type { DialogState } from './files-tab-types';

// Without secrets.reveal the backend file browser (secretpath.go) hides /run/secrets and refuses
// to list it, so its quick-access card would only lead to a refusal.
const SECRET_MOUNT_PATH = '/run/secrets';

type FilesTabProps = {
  containerId: string;
  isRunning: boolean;
  mounts: ContainerMount[];
  readOnly?: boolean;
};

export function FilesTab({ containerId, isRunning, mounts, readOnly = false }: FilesTabProps) {
  const { t } = useTranslation('containers');
  const sealedMounts = sealedOwnersOf(mounts).length > 0;
  const writePermission = useContainerHostSelfGate(containerId).exec(PERM.CONTAINERS_MANAGE);
  const envId = useEnvironmentStore((s) => s.currentId);
  const [currentPath, setCurrentPath] = useState('/');
  const [dialog, setDialog] = useState<DialogState>({ type: 'none' });
  const { data: files = [], isLoading } = useContainerFiles(containerId, currentPath, isRunning);
  const deleteMutation = useDeleteFile(containerId);
  const canRevealSecrets = usePermission(PERM.SECRETS_REVEAL);

  const visibleMounts = canRevealSecrets
    ? mounts
    : mounts.filter((m) => m.Destination.replace(/\/$/, '') !== SECRET_MOUNT_PATH);

  const mountPaths = new Set(visibleMounts.map((m) => m.Destination.replace(/\/$/, '')));
  const isMountPoint = (entry: FileEntry) => mountPaths.has(entry.path.replace(/\/$/, ''));

  const navigateTo = (path: string) => {
    setCurrentPath(path.endsWith('/') ? path : path + '/');
  };

  const navigateUp = () => {
    if (currentPath === '/') return;
    const parts = currentPath.replace(/\/$/, '').split('/');
    parts.pop();
    const parentPath = parts.join('/') || '/';
    setCurrentPath(parentPath.endsWith('/') ? parentPath : parentPath + '/');
  };

  const handleAction = (action: string, entry: FileEntry) => {
    switch (action) {
      case 'view':
        setDialog({ type: 'view', entry });
        break;
      case 'edit':
        if (readOnly) break;
        setDialog({ type: 'edit', entry });
        break;
      case 'download': {
        const params = new URLSearchParams({ path: entry.path, download: 'true' });
        if (envId) params.set('env', envId);
        window.open(`/api/containers/${containerId}/files/content?${params}`, '_blank');
        break;
      }
      case 'rename':
        if (readOnly) break;
        setDialog({ type: 'rename', entry });
        break;
      case 'chmod':
        if (readOnly) break;
        setDialog({ type: 'chmod', entry });
        break;
      case 'delete':
        if (readOnly) break;
        setDialog({ type: 'delete', entry });
        break;
    }
  };

  const handleDelete = () => {
    if (dialog.type !== 'delete') return;
    deleteMutation.mutate(
      { path: dialog.entry.path, recursive: dialog.entry.isDir },
      { onSuccess: () => setDialog({ type: 'none' }) },
    );
  };

  const closeDialog = () => setDialog({ type: 'none' });

  if (!isRunning) {
    return (
      <div className="mc-glass flex h-64 items-center justify-center rounded-lg text-muted-foreground">
        <IconFolderOpen className="mr-2 h-5 w-5" />
        {t('files.mustBeRunning')}
      </div>
    );
  }

  const sortedFiles = [...files].sort((a, b) => {
    if (a.isDir !== b.isDir) return a.isDir ? -1 : 1;
    return a.name.localeCompare(b.name);
  });

  return (
    <div className="space-y-4">
      {sealedMounts && <p className="text-xs text-muted-foreground">{t('sealed.files.note', { ns: 'secrets' })}</p>}
      <QuickAccessCards mounts={visibleMounts} currentPath={currentPath} onNavigate={navigateTo} />

      <div className="space-y-3">
        <FilesTabToolbar
          currentPath={currentPath}
          readOnly={readOnly}
          writePermission={writePermission}
          onNavigateUp={navigateUp}
          onUpload={() => setDialog({ type: 'upload' })}
          onCreate={(mode) => setDialog({ type: 'create', mode })}
        />

        <div className="mc-glass flex max-h-[60vh] flex-col rounded-lg">
          <div className="min-h-0 flex-1 overflow-y-auto">
            <div className="sticky top-0 z-10 flex items-center gap-3 border-b border-border bg-muted px-3 py-2 text-xs font-medium text-muted-foreground">
              <div className="w-4 shrink-0" />
              <div className="min-w-0 flex-1">{t('files.name')}</div>
              <div className="hidden w-24 shrink-0 sm:block">{t('files.usage')}</div>
              <div className="w-20 shrink-0 text-right">{t('files.size')}</div>
              <div className="w-20 shrink-0 text-right">{t('files.mode')}</div>
              <div className="w-48 shrink-0 text-right">{t('files.actions')}</div>
              <div className="w-3 shrink-0" />
            </div>

            {isLoading ? (
              <div className="flex h-32 items-center justify-center">
                <Spinner size="md" />
              </div>
            ) : sortedFiles.length > 0 ? (
              sortedFiles.map((entry) => (
                <FilesTabRow
                  key={entry.path}
                  entry={entry}
                  isMount={isMountPoint(entry)}
                  mountLabel={t('files.mount')}
                  onAction={handleAction}
                  onNavigate={navigateTo}
                  readOnly={readOnly}
                  writePermission={writePermission}
                />
              ))
            ) : (
              <div className="flex h-32 items-center justify-center text-sm text-muted-foreground">
                {t('files.emptyDirectory')}
              </div>
            )}
          </div>
        </div>
      </div>

      <FilesTabDialogs
        containerId={containerId}
        currentPath={currentPath}
        deletePending={deleteMutation.isPending}
        dialog={dialog}
        onClose={closeDialog}
        onConfirmDelete={handleDelete}
        onEditFromViewer={(entry) => !readOnly && setDialog({ type: 'edit', entry })}
      />
    </div>
  );
}
