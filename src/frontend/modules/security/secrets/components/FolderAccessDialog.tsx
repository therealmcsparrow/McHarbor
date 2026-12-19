// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPlus, IconTrash } from '@tabler/icons-react';
import { Alert } from '@resources/components/ui/Alert';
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
import { Select } from '@resources/components/ui/Select';
import { PERM } from '@core/auth/permissionKeys';
import { useUsers } from '@resources/hooks/useUsers';
import { useRoles } from '../../hooks/useRoles';
import { useFolderGrants, useSetFolderGrants } from '../hooks/useSecretFolders';
import { grantRows, rowsToGrants, toggleAction, type GrantRow } from '../folderGrants';
import { SECRET_FOLDER_ACTIONS, type SecretFolderGrant } from '../types';

type FolderAccessDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  path: string | null;
};

/**
 * Edits who a folder grants view, use, manage and reveal. A grant only narrows: access needs the
 * role's permission and the folder's grant, so the dialog says so rather than letting a tick look
 * like a permission. Saving needs secrets.manage_global, and the server audits every change.
 */
export function FolderAccessDialog({ open: isOpen, onOpenChange, path }: FolderAccessDialogProps) {
  const { t } = useTranslation('secrets');
  const { data: grants } = useFolderGrants(isOpen ? path : null);
  const { data: roles = [] } = useRoles();
  const { data: users = [] } = useUsers();
  const save = useSetFolderGrants();

  const [rows, setRows] = useState<GrantRow[]>([]);
  const [seededFrom, setSeededFrom] = useState<SecretFolderGrant[] | undefined>(undefined);
  if (isOpen && grants && grants !== seededFrom) {
    setSeededFrom(grants);
    setRows(grantRows(grants));
  }
  const [pick, setPick] = useState('');

  const taken = new Set(rows.map((row) => `${row.principalType}:${row.principalId}`));
  const options = [
    ...roles.map((role) => ({ value: `role:${role.id}`, label: role.name, group: t('folders.access.roles') })),
    ...users.map((user) => ({
      value: `user:${user.id}`,
      label: user.displayName || user.username,
      group: t('folders.access.users'),
    })),
  ].filter((option) => !taken.has(option.value));

  const addRow = (value: string) => {
    const option = options.find((o) => o.value === value);
    const [principalType, ...rest] = value.split(':');
    if (!option || (principalType !== 'role' && principalType !== 'user')) return;
    setRows([...rows, { principalType, principalId: rest.join(':'), name: option.label, actions: ['view'] }]);
    setPick('');
  };

  const handleSave = () => {
    if (!path) return;
    save.mutate({ path, grants: rowsToGrants(rows) }, { onSuccess: () => onOpenChange(false) });
  };

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t('folders.access.title', { path: path ?? '' })}</DialogTitle>
          <DialogDescription>{t('folders.access.description')}</DialogDescription>
        </DialogHeader>

        <Alert description={rows.length === 0 ? t('folders.access.inherits') : t('folders.access.narrows')} />

        <div className="space-y-2">
          {rows.length > 0 && (
            <div className="grid grid-cols-[1fr_repeat(4,4.5rem)_2.5rem] items-center gap-2 text-xs text-muted-foreground">
              <span>{t('folders.access.principal')}</span>
              {SECRET_FOLDER_ACTIONS.map((action) => (
                <span key={action} className="text-center">
                  {t(`folders.actions.${action}`)}
                </span>
              ))}
              <span />
            </div>
          )}
          {rows.map((row, index) => (
            <div
              key={`${row.principalType}:${row.principalId}`}
              className="grid grid-cols-[1fr_repeat(4,4.5rem)_2.5rem] items-center gap-2"
            >
              <span className="truncate text-sm">
                {row.name}
                <span className="ml-2 text-xs text-muted-foreground">
                  {t(`folders.access.type.${row.principalType}`)}
                </span>
              </span>
              {SECRET_FOLDER_ACTIONS.map((action) => (
                <div key={action} className="flex justify-center">
                  <Checkbox
                    checked={row.actions.includes(action)}
                    onCheckedChange={() => setRows(toggleAction(rows, index, action))}
                    aria-label={t('folders.access.toggle', { action: t(`folders.actions.${action}`), name: row.name })}
                  />
                </div>
              ))}
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t('folders.access.remove', { name: row.name })}
                onClick={() => setRows(rows.filter((_, i) => i !== index))}
              >
                <IconTrash className="size-4" />
              </Button>
            </div>
          ))}
          <div className="flex items-center gap-2 pt-1">
            <IconPlus className="size-4 text-muted-foreground" aria-hidden />
            <Select
              value={pick}
              onChange={addRow}
              options={options}
              placeholder={t('folders.access.add')}
              ariaLabel={t('folders.access.add')}
              className="flex-1"
            />
          </div>
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t('actions.cancel', { ns: 'common' })}
          </Button>
          <Button permission={PERM.SECRETS_MANAGE_GLOBAL} onClick={handleSave} disabled={save.isPending || !path}>
            {t('folders.access.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
