// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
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
import { Input } from '@resources/components/ui/Input';
import { useEnvironmentStore } from '@resources/stores/environment';
import {
  joinVolumePath,
  useCreateVolumeFolder,
  useRenameVolumeFile,
  useUploadVolumeFiles,
} from '../hooks/useVolumeFiles';
import { RunningContainersWarning } from './RunningContainersWarning';

type NameDialogProps = {
  open: boolean;
  title: string;
  label: string;
  initial: string;
  submitLabel: string;
  pending: boolean;
  runningContainers: string[];
  onSubmit: (name: string) => void;
  onOpenChange: (open: boolean) => void;
};

/** One name field, used for a new folder and for a rename; a name with a slash never leaves it. */
function NameDialog({
  open: isOpen,
  title,
  label,
  initial,
  submitLabel,
  pending,
  runningContainers,
  onSubmit,
  onOpenChange,
}: NameDialogProps) {
  const { t } = useTranslation('common');
  const envId = useEnvironmentStore((s) => s.currentId);
  const [draft, setDraft] = useState(initial);
  const trimmed = draft.trim();
  const valid = trimmed !== '' && trimmed !== '.' && trimmed !== '..' && !/[/\\]/.test(trimmed) && trimmed !== initial;

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        <div className="space-y-3">
          <RunningContainersWarning names={runningContainers} />
          <Input
            variant="outline"
            value={draft}
            aria-label={label}
            placeholder={label}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && valid && !pending) onSubmit(trimmed);
            }}
          />
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t('actions.cancel')}
          </Button>
          <Button
            permission={PERM.VOLUMES_WRITE}
            permissionEnvironmentId={envId || undefined}
            disabled={!valid || pending}
            onClick={() => onSubmit(trimmed)}
          >
            {submitLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

type FolderDialogProps = {
  volumeName: string;
  dir: string;
  open: boolean;
  runningContainers: string[];
  onOpenChange: (open: boolean) => void;
};

export function NewFolderDialog({ volumeName, dir, open: isOpen, runningContainers, onOpenChange }: FolderDialogProps) {
  const { t } = useTranslation('volumes');
  const create = useCreateVolumeFolder(volumeName);
  if (!isOpen) return null;
  return (
    <NameDialog
      open
      title={t('files.newFolderTitle')}
      label={t('files.folderName')}
      initial=""
      submitLabel={t('actions.create', { ns: 'common' })}
      pending={create.isPending}
      runningContainers={runningContainers}
      onOpenChange={onOpenChange}
      onSubmit={(folder) => create.mutate(joinVolumePath(dir, folder), { onSuccess: () => onOpenChange(false) })}
    />
  );
}

type RenameDialogProps = {
  volumeName: string;
  /** Path of the entry to rename; null keeps the dialog closed. */
  path: string | null;
  runningContainers: string[];
  onOpenChange: (open: boolean) => void;
};

export function RenameVolumeFileDialog({ volumeName, path, runningContainers, onOpenChange }: RenameDialogProps) {
  const { t } = useTranslation('volumes');
  const rename = useRenameVolumeFile(volumeName);
  if (path === null) return null;
  const current = path.split('/').pop() ?? '';
  return (
    <NameDialog
      key={path}
      open
      title={t('files.renameTitle', { name: current })}
      label={t('files.newName')}
      initial={current}
      submitLabel={t('files.rename')}
      pending={rename.isPending}
      runningContainers={runningContainers}
      onOpenChange={onOpenChange}
      onSubmit={(newName) => rename.mutate({ path, newName }, { onSuccess: () => onOpenChange(false) })}
    />
  );
}

export function UploadVolumeFilesDialog({
  volumeName,
  dir,
  open: isOpen,
  runningContainers,
  onOpenChange,
}: FolderDialogProps) {
  const { t } = useTranslation('volumes');
  const envId = useEnvironmentStore((s) => s.currentId);
  const upload = useUploadVolumeFiles(volumeName);
  const [files, setFiles] = useState<File[]>([]);
  const [overwrite, setOverwrite] = useState(false);
  const overwriteId = useId();

  const setOpen = (next: boolean) => {
    if (!next) {
      setFiles([]);
      setOverwrite(false);
    }
    onOpenChange(next);
  };

  return (
    <Dialog open={isOpen} onOpenChange={setOpen}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('files.uploadTitle')}</DialogTitle>
          <DialogDescription>
            {t('files.uploadDescription', { path: dir === '' ? t('files.root') : dir })}
          </DialogDescription>
        </DialogHeader>
        <div className="space-y-3">
          <RunningContainersWarning names={runningContainers} />
          <Input
            variant="outline"
            type="file"
            multiple
            aria-label={t('files.uploadPick')}
            onChange={(e) => setFiles(Array.from(e.target.files ?? []))}
          />
          <div className="flex items-center gap-2">
            <Checkbox id={overwriteId} checked={overwrite} onCheckedChange={(v) => setOverwrite(v === true)} />
            <label htmlFor={overwriteId} className="text-sm text-foreground">
              {t('files.overwrite')}
            </label>
          </div>
          {upload.progress !== null && (
            <p className="text-xs text-muted-foreground">{t('files.uploading', { progress: upload.progress })}</p>
          )}
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => setOpen(false)}>
            {t('actions.cancel', { ns: 'common' })}
          </Button>
          <Button
            permission={PERM.VOLUMES_WRITE}
            permissionEnvironmentId={envId || undefined}
            disabled={files.length === 0 || upload.isPending}
            onClick={() => upload.mutate({ dir, files, overwrite }, { onSuccess: () => setOpen(false) })}
          >
            {t('files.upload')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
