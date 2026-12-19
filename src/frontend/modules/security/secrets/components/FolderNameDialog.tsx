// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { PERM } from '@core/auth/permissionKeys';
import { folderPathValid } from '../folderPath';

type FolderNameDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** "create" makes a new folder; "rename" moves `initial` and everything in it. */
  mode: 'create' | 'rename';
  initial: string;
  pending: boolean;
  onSubmit: (path: string) => void;
};

export function FolderNameDialog({
  open: isOpen,
  onOpenChange,
  mode,
  initial,
  pending,
  onSubmit,
}: FolderNameDialogProps) {
  const { t } = useTranslation('secrets');
  const [path, setPath] = useState(initial);
  const [seeded, setSeeded] = useState({ isOpen: false, initial: '' });
  if (seeded.isOpen !== isOpen || seeded.initial !== initial) {
    setSeeded({ isOpen, initial });
    if (isOpen) setPath(initial);
  }
  const valid = folderPathValid(path) && path.trim() !== '' && (mode === 'create' || path.trim() !== initial);

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{mode === 'create' ? t('folders.create.title') : t('folders.rename.title')}</DialogTitle>
          <DialogDescription>
            {mode === 'create' ? t('folders.create.description') : t('folders.rename.description', { path: initial })}
          </DialogDescription>
        </DialogHeader>
        <FormField label={t('folders.path')} description={t('folders.pathHint')}>
          <Input
            value={path}
            onChange={(evt) => setPath(evt.target.value)}
            placeholder={t('folders.pathPlaceholder')}
            aria-label={t('folders.path')}
            aria-invalid={path !== '' && !folderPathValid(path)}
          />
        </FormField>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t('actions.cancel', { ns: 'common' })}
          </Button>
          <Button permission={PERM.SECRETS_MANAGE} disabled={!valid || pending} onClick={() => onSubmit(path.trim())}>
            {mode === 'create' ? t('folders.create.submit') : t('folders.rename.submit')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
