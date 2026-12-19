// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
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
import { Select } from '@resources/components/ui/Select';
import { PERM } from '@core/auth/permissionKeys';
import { useBulkSecrets } from '../hooks/useSecretFolders';
import { FOLDER_NONE, isRestrictedPath } from '../folderPath';
import { MoveWarning } from './MoveWarning';
import { TAG_PATTERN, parseTags } from '../lifecycle';
import type { Secret, SecretBulkResult, SecretFolder } from '../types';

type SecretBulkDialogProps = {
  mode: 'move' | 'tag' | null;
  onClose: () => void;
  selected: Secret[];
  folders: SecretFolder[];
};

/**
 * Moves the selected secrets to a folder, or adds and removes tags. The server checks every row
 * on its own (manage where it is, manage where it goes); the rows it skipped are listed here with
 * the reason, and the dialog stays open so nothing is silently left behind.
 */
export function SecretBulkDialog({ mode, onClose, selected, folders }: SecretBulkDialogProps) {
  const { t } = useTranslation('secrets');
  const bulk = useBulkSecrets();
  const [folder, setFolder] = useState(FOLDER_NONE);
  const [addText, setAddText] = useState('');
  const [removeText, setRemoveText] = useState('');
  const [result, setResult] = useState<SecretBulkResult | null>(null);
  const [seeded, setSeeded] = useState<typeof mode>(null);
  if (seeded !== mode) {
    setSeeded(mode);
    setResult(null);
    setAddText('');
    setRemoveText('');
  }

  const add = parseTags(addText);
  const remove = parseTags(removeText);
  const tagsBad = [...add, ...remove].some((tag) => !TAG_PATTERN.test(tag));
  const canSubmit =
    selected.length > 0 && !bulk.isPending && (mode === 'move' || ((add.length > 0 || remove.length > 0) && !tagsBad));
  const names = new Map(selected.map((s) => [s.id, s.name]));

  const submit = () => {
    const ids = selected.map((s) => s.id);
    const input =
      mode === 'move'
        ? { ids, folder: folder === FOLDER_NONE ? '' : folder }
        : { ids, addTags: add, removeTags: remove };
    bulk.mutate(input, {
      onSuccess: (res) => {
        if (res.skipped.length === 0) onClose();
        else setResult(res);
      },
    });
  };

  return (
    <Dialog open={mode !== null} onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{mode === 'move' ? t('bulk.move.title') : t('bulk.tag.title')}</DialogTitle>
          <DialogDescription>{t('bulk.description', { count: selected.length })}</DialogDescription>
        </DialogHeader>

        {mode === 'move' ? (
          <FormField label={t('bulk.move.folder')}>
            <Select
              value={folder}
              onChange={setFolder}
              ariaLabel={t('bulk.move.folder')}
              options={[
                { value: FOLDER_NONE, label: t('folders.none') },
                ...folders.filter((f) => f.canManage).map((f) => ({ value: f.path, label: f.path })),
              ]}
            />
          </FormField>
        ) : (
          <div className="space-y-3">
            <FormField label={t('bulk.tag.add')} description={t('lifecycle.tagsHint')}>
              <Input value={addText} onChange={(evt) => setAddText(evt.target.value)} aria-label={t('bulk.tag.add')} />
            </FormField>
            <FormField label={t('bulk.tag.remove')}>
              <Input
                value={removeText}
                onChange={(evt) => setRemoveText(evt.target.value)}
                aria-label={t('bulk.tag.remove')}
              />
            </FormField>
          </div>
        )}

        {mode === 'move' && !result && folder !== FOLDER_NONE && isRestrictedPath(folders, folder) && (
          <MoveWarning users={selected.filter((s) => s.referenceCount > 0).map((s) => s.name)} />
        )}

        {result && (
          <Alert
            variant="warning"
            title={t('bulk.skippedTitle', { updated: result.updated.length, skipped: result.skipped.length })}
            description={
              <ul className="list-disc pl-4">
                {result.skipped.map((skip) => (
                  <li key={skip.id}>
                    <span className="font-mono">{names.get(skip.id) ?? skip.id}</span> —{' '}
                    {t(`bulk.reason.${skip.reason}`)}
                  </li>
                ))}
              </ul>
            }
          />
        )}

        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {result ? t('actions.close', { ns: 'common' }) : t('actions.cancel', { ns: 'common' })}
          </Button>
          {!result && (
            <Button permission={PERM.SECRETS_MANAGE} disabled={!canSubmit} onClick={submit}>
              {mode === 'move' ? t('bulk.move.submit') : t('bulk.tag.submit')}
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
