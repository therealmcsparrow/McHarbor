// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconFolder, IconFolderPlus, IconLock, IconPencil, IconShieldLock, IconTrash } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Tooltip, TooltipContent, TooltipTrigger } from '@resources/components/ui/Tooltip';
import { PERM } from '@core/auth/permissionKeys';
import { cn } from '@resources/utils/cn';
import { useCreateFolder, useRenameFolder } from '../hooks/useSecretFolders';
import { FOLDER_ALL, FOLDER_NONE, countUnder, folderDepth, folderLeaf } from '../folderPath';
import { FolderNameDialog } from './FolderNameDialog';
import { FolderAccessDialog } from './FolderAccessDialog';
import { DeleteFolderDialog } from './DeleteFolderDialog';
import type { SecretFolder } from '../types';

type SecretFolderTreeProps = {
  folders: SecretFolder[];
  selected: string;
  onSelect: (path: string) => void;
  total: number;
  ungrouped: number;
};

type NameDialog = { mode: 'create' | 'rename'; initial: string } | null;

/**
 * The vault's folder sidebar. Folders come from the server already filtered to the ones the caller
 * may see; each row offers a subfolder, rename, access (administrators) and delete (empty only).
 */
export function SecretFolderTree({ folders, selected, onSelect, total, ungrouped }: SecretFolderTreeProps) {
  const { t } = useTranslation('secrets');
  const createFolder = useCreateFolder();
  const renameFolder = useRenameFolder();
  const [nameDialog, setNameDialog] = useState<NameDialog>(null);
  const [accessPath, setAccessPath] = useState<string | null>(null);
  const [deletePath, setDeletePath] = useState<string | null>(null);

  const submitName = (path: string) => {
    if (!nameDialog) return;
    const done = { onSuccess: () => setNameDialog(null) };
    if (nameDialog.mode === 'create') createFolder.mutate(path, done);
    else renameFolder.mutate({ from: nameDialog.initial, to: path }, done);
  };

  return (
    <nav aria-label={t('folders.title')} className="flex w-60 shrink-0 flex-col gap-1 border-r border-border pr-3">
      <div className="flex items-center justify-between pb-1">
        <span className="text-xs font-medium tracking-wide text-muted-foreground uppercase">{t('folders.title')}</span>
        <Button
          variant="ghost"
          size="icon-sm"
          permission={PERM.SECRETS_MANAGE}
          aria-label={t('folders.create.title')}
          onClick={() => setNameDialog({ mode: 'create', initial: '' })}
        >
          <IconFolderPlus className="size-4" />
        </Button>
      </div>
      <TreeEntry
        label={t('folders.all')}
        count={total}
        active={selected === FOLDER_ALL}
        onClick={() => onSelect(FOLDER_ALL)}
      />
      {folders.map((folder) => (
        <div key={folder.path} className="group flex items-center">
          <TreeEntry
            label={folderLeaf(folder.path)}
            title={folder.path}
            depth={folderDepth(folder.path) + 1}
            count={countUnder(folders, folder.path)}
            active={selected === folder.path}
            restricted={folder.hasGrants}
            restrictedLabel={t('folders.restrictedBadge')}
            onClick={() => onSelect(folder.path)}
          />
          <div className="flex opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100">
            <FolderAction
              label={t('folders.create.sub')}
              denied={!folder.canManage}
              deniedLabel={t('folders.manageDenied')}
              onClick={() => setNameDialog({ mode: 'create', initial: `${folder.path}/` })}
            >
              <IconFolderPlus className="size-3.5" />
            </FolderAction>
            <FolderAction
              label={t('folders.rename.title')}
              denied={!folder.canManage}
              deniedLabel={t('folders.manageDenied')}
              onClick={() => setNameDialog({ mode: 'rename', initial: folder.path })}
            >
              <IconPencil className="size-3.5" />
            </FolderAction>
            <Button
              variant="ghost"
              size="icon-sm"
              permission={PERM.SECRETS_MANAGE_GLOBAL}
              aria-label={t('folders.access.open', { path: folder.path })}
              onClick={() => setAccessPath(folder.path)}
            >
              <IconShieldLock className="size-3.5" />
            </Button>
            <FolderAction
              label={t('folders.delete.title')}
              denied={!folder.canManage}
              deniedLabel={t('folders.manageDenied')}
              onClick={() => setDeletePath(folder.path)}
            >
              <IconTrash className="size-3.5 text-destructive" />
            </FolderAction>
          </div>
        </div>
      ))}
      {ungrouped > 0 && (
        <TreeEntry
          label={t('folders.none')}
          count={ungrouped}
          active={selected === FOLDER_NONE}
          onClick={() => onSelect(FOLDER_NONE)}
        />
      )}

      <FolderNameDialog
        open={nameDialog !== null}
        onOpenChange={(isOpen) => !isOpen && setNameDialog(null)}
        mode={nameDialog?.mode ?? 'create'}
        initial={nameDialog?.initial ?? ''}
        pending={createFolder.isPending || renameFolder.isPending}
        onSubmit={submitName}
      />
      <FolderAccessDialog
        open={accessPath !== null}
        onOpenChange={(isOpen) => !isOpen && setAccessPath(null)}
        path={accessPath}
      />
      <DeleteFolderDialog
        open={deletePath !== null}
        onOpenChange={(isOpen) => !isOpen && setDeletePath(null)}
        path={deletePath}
        onSuccess={() => selected === deletePath && onSelect(FOLDER_ALL)}
      />
    </nav>
  );
}

type TreeEntryProps = {
  label: string;
  title?: string;
  count: number;
  active: boolean;
  depth?: number;
  restricted?: boolean;
  restrictedLabel?: string;
  onClick: () => void;
};

const DEPTH_PADDING = ['pl-2', 'pl-5', 'pl-8', 'pl-11', 'pl-14', 'pl-[4.25rem]'];

function TreeEntry({ label, title, count, active, depth = 0, restricted, restrictedLabel, onClick }: TreeEntryProps) {
  return (
    <Button
      variant="ghost"
      size="sm"
      title={title}
      aria-current={active ? 'true' : undefined}
      onClick={onClick}
      className={cn(
        'h-8 min-w-0 flex-1 justify-start gap-2 pr-2',
        DEPTH_PADDING[depth] ?? 'pl-14',
        active && 'bg-muted font-medium',
      )}
    >
      <IconFolder className="size-4 shrink-0 text-muted-foreground" aria-hidden />
      <span className="truncate">{label}</span>
      {restricted && <IconLock className="size-3 shrink-0 text-muted-foreground" aria-label={restrictedLabel} />}
      <span className="ml-auto text-xs text-muted-foreground">{count}</span>
    </Button>
  );
}

type FolderActionProps = {
  label: string;
  denied: boolean;
  deniedLabel: string;
  onClick: () => void;
  children: React.ReactNode;
};

/** A folder row action gated twice: secrets.manage by the button, the folder's own manage grant here. */
function FolderAction({ label, denied, deniedLabel, onClick, children }: FolderActionProps) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span>
          <Button
            variant="ghost"
            size="icon-sm"
            permission={PERM.SECRETS_MANAGE}
            aria-label={label}
            disabled={denied}
            onClick={onClick}
          >
            {children}
          </Button>
        </span>
      </TooltipTrigger>
      <TooltipContent>{denied ? deniedLabel : label}</TooltipContent>
    </Tooltip>
  );
}
