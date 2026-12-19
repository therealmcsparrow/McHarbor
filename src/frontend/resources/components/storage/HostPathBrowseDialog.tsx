// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState, type KeyboardEvent } from 'react';
import { IconArrowUp, IconFolder, IconFolderSymlink } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Input } from '@resources/components/ui/Input';
import { Spinner } from '@resources/components/ui/Spinner';
import { joinHostPath, useHostBrowse } from '@resources/hooks/useHostBrowse';

export type HostPathBrowseDialogProps = {
  envId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Where to start; anything but an absolute path opens the data root, or "/" when none is set. */
  initialPath?: string;
  onSelect: (path: string) => void;
};

function parentOf(path: string): string {
  const trimmed = path.replace(/\/+$/, '');
  const cut = trimmed.lastIndexOf('/');
  return cut <= 0 ? '/' : trimmed.slice(0, cut);
}

/** A read-only folder picker over the environment's host: folder names only, never files or contents. */
export function HostPathBrowseDialog({
  envId,
  open: isOpen,
  onOpenChange,
  initialPath,
  onSelect,
}: HostPathBrowseDialogProps) {
  const { t } = useTranslation('common');
  const [path, setPath] = useState(() => (initialPath?.startsWith('/') ? initialPath : ''));
  // null while the field shows the folder on screen; a string once the user types.
  const [draft, setDraft] = useState<string | null>(null);
  const { data, error, isError, isPending, isFetching, isPlaceholderData, refetch } = useHostBrowse(
    envId,
    path,
    isOpen,
  );

  const navigate = (next: string) => {
    setDraft(null);
    setPath(next);
  };
  const shown = draft ?? data?.path ?? path;
  const loadingNext = isFetching && isPlaceholderData;
  // After a failed open, "up" leaves the folder that was asked for, not the last one that loaded.
  const upTarget = isError ? (path === '' ? '' : parentOf(path)) : (data?.parent ?? '');
  const canSelect = data !== undefined && !isError && !loadingNext;

  const onPathKey = (evt: KeyboardEvent<HTMLInputElement>) => {
    if (evt.key === 'Enter' && shown.startsWith('/')) {
      evt.preventDefault();
      navigate(shown);
    }
  };

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('hostBrowse.title')}</DialogTitle>
          <DialogDescription>{t('hostBrowse.description')}</DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-3">
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              size="icon"
              aria-label={t('hostBrowse.up')}
              disabled={upTarget === '' || loadingNext}
              onClick={() => navigate(upTarget)}
            >
              <IconArrowUp className="size-4" />
            </Button>
            <Input
              value={shown}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={onPathKey}
              aria-label={t('hostBrowse.pathLabel')}
              className="flex-1 font-mono"
            />
            <Button variant="outline" disabled={!shown.startsWith('/')} onClick={() => navigate(shown)}>
              {t('hostBrowse.open')}
            </Button>
          </div>
          {data?.containerView && <Alert variant="info">{t('hostBrowse.containerView')}</Alert>}
          <div className="h-72 overflow-y-auto rounded-md border border-border" aria-busy={isFetching}>
            {isPending && (
              <div className="flex h-full items-center justify-center">
                <Spinner />
              </div>
            )}
            {isError && (
              <ErrorState
                variant="inline"
                title={t('hostBrowse.loadFailed')}
                error={error}
                onRetry={() => void refetch()}
                className="m-3"
              />
            )}
            {!isPending && !isError && data && data.entries.length === 0 && (
              <p className="p-3 text-sm text-muted-foreground">{t('hostBrowse.empty')}</p>
            )}
            {!isError && data && data.entries.length > 0 && (
              <ul className="divide-y divide-border">
                {data.entries.map((entry) => (
                  <li key={entry.name}>
                    <Button
                      variant="ghost"
                      disabled={loadingNext}
                      onClick={() => navigate(joinHostPath(data.path, entry.name))}
                      className="h-auto w-full justify-start gap-2 rounded-none px-3 py-2 font-mono text-sm"
                    >
                      {entry.link ? (
                        <IconFolderSymlink className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                      ) : (
                        <IconFolder className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                      )}
                      <span className="truncate">{entry.name}</span>
                      {entry.link && (
                        <Badge variant="outline" className="ml-auto">
                          {t('hostBrowse.link')}
                        </Badge>
                      )}
                    </Button>
                  </li>
                ))}
              </ul>
            )}
          </div>
          {data?.truncated && !isError && (
            <p className="text-xs text-muted-foreground">{t('hostBrowse.truncated', { count: data.entries.length })}</p>
          )}
        </DialogBody>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t('actions.cancel')}
          </Button>
          <Button
            disabled={!canSelect}
            onClick={() => {
              if (data) {
                onSelect(data.path);
                onOpenChange(false);
              }
            }}
          >
            {t('hostBrowse.select')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
