// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import {
  IconArrowRight,
  IconDownload,
  IconFile,
  IconFolder,
  IconLink,
  IconCursorText,
  IconPencil,
  IconTrash,
} from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { PlainButton } from '@resources/components/ui/PlainButton';
import { StatusError } from '@resources/components/ui/StatusError';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@resources/components/ui/Table';
import { useEnvironmentStore } from '@resources/stores/environment';
import { formatBytes, formatDate } from '@resources/utils/format';
import { MAX_EDIT_BYTES, type VolumeFileEntry } from '../hooks/useVolumeFiles';

export type VolumeFileAction = 'open' | 'download' | 'edit' | 'rename' | 'delete';

type VolumeFilesTableProps = {
  entries: VolumeFileEntry[];
  /** The last failure of an action on a row, by entry name; shown behind the row's error icon. */
  rowErrors: Record<string, string>;
  busy: boolean;
  onAction: (action: VolumeFileAction, entry: VolumeFileEntry) => void;
};

function EntryIcon({ entry }: { entry: VolumeFileEntry }) {
  const cls = 'size-4 shrink-0 text-muted-foreground';
  if (entry.type === 'dir') return <IconFolder className={cls} aria-hidden="true" />;
  if (entry.type === 'symlink') return <IconLink className={cls} aria-hidden="true" />;
  return <IconFile className={cls} aria-hidden="true" />;
}

export function VolumeFilesTable({ entries, rowErrors, busy, onAction }: VolumeFilesTableProps) {
  const { t } = useTranslation('volumes');
  const envId = useEnvironmentStore((s) => s.currentId) || undefined;

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t('files.columns.name')}</TableHead>
          <TableHead className="w-28 text-right">{t('files.columns.size')}</TableHead>
          <TableHead className="w-44">{t('files.columns.modified')}</TableHead>
          <TableHead className="w-20">{t('files.columns.mode')}</TableHead>
          <TableHead className="w-44 text-right">{t('files.columns.actions')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {entries.map((entry) => {
          const editable = entry.type === 'file' && entry.size <= MAX_EDIT_BYTES;
          const downloadable = entry.type === 'file' || entry.type === 'dir';
          return (
            <TableRow key={entry.name}>
              <TableCell>
                <div className="flex min-w-0 items-center gap-2">
                  <EntryIcon entry={entry} />
                  {entry.type === 'dir' ? (
                    <PlainButton
                      className="truncate font-mono text-sm text-foreground hover:underline"
                      disabled={busy}
                      onClick={() => onAction('open', entry)}
                    >
                      {entry.name}
                    </PlainButton>
                  ) : (
                    <span className="truncate font-mono text-sm">{entry.name}</span>
                  )}
                  {entry.type === 'symlink' && (
                    <span
                      className="flex min-w-0 items-center gap-1 text-xs text-muted-foreground"
                      title={t('files.symlink')}
                    >
                      <IconArrowRight className="size-3 shrink-0" aria-hidden="true" />
                      <span className="truncate font-mono">{entry.linkTarget}</span>
                    </span>
                  )}
                  <StatusError error={rowErrors[entry.name]} />
                </div>
              </TableCell>
              <TableCell className="text-right font-mono text-xs">
                {entry.type === 'file' ? formatBytes(entry.size) : '-'}
              </TableCell>
              <TableCell className="text-xs">{formatDate(entry.modTime)}</TableCell>
              <TableCell className="font-mono text-xs">{entry.mode}</TableCell>
              <TableCell>
                <div className="flex justify-end gap-1">
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={t('files.download')}
                    permission={PERM.VOLUMES_BROWSE}
                    permissionEnvironmentId={envId}
                    disabled={!downloadable}
                    onClick={() => onAction('download', entry)}
                  >
                    <IconDownload className="size-4" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={t('actions.edit', { ns: 'common' })}
                    title={editable ? undefined : t('files.editUnavailable')}
                    permission={PERM.VOLUMES_WRITE}
                    permissionEnvironmentId={envId}
                    disabled={!editable}
                    onClick={() => onAction('edit', entry)}
                  >
                    <IconPencil className="size-4" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={t('files.rename')}
                    permission={PERM.VOLUMES_WRITE}
                    permissionEnvironmentId={envId}
                    onClick={() => onAction('rename', entry)}
                  >
                    <IconCursorText className="size-4" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={t('actions.delete', { ns: 'common' })}
                    permission={PERM.VOLUMES_WRITE}
                    permissionEnvironmentId={envId}
                    onClick={() => onAction('delete', entry)}
                  >
                    <IconTrash className="size-4 text-destructive" />
                  </Button>
                </div>
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}
