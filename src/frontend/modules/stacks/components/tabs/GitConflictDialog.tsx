// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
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
import { PERM } from '@core/auth/permissionKeys';
import { shortSha, type WritebackConflict } from '../../hooks/useStackGitSource';

type GitConflictDialogProps = {
  conflict: WritebackConflict | null;
  pending: boolean;
  onClose: () => void;
  onCommitOnTop: (remoteCommit: string) => void;
};

function lineTone(line: string): string {
  if (line.startsWith('+')) return 'text-success';
  if (line.startsWith('-')) return 'text-destructive';
  return 'text-muted-foreground';
}

export function GitConflictDialog({ conflict, pending, onClose, onCommitOnTop }: GitConflictDialogProps) {
  const { t } = useTranslation('gitops');
  const lines = (conflict?.diff ?? '').split('\n').filter((line, index, all) => line !== '' || index < all.length - 1);

  return (
    <Dialog open={!!conflict} onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="max-w-4xl">
        <DialogHeader>
          <DialogTitle>{t('writeback.conflict.title')}</DialogTitle>
          <DialogDescription>
            {t('writeback.conflict.description', {
              branch: conflict?.branch ?? '',
              recorded: shortSha(conflict?.recordedCommit),
            })}
          </DialogDescription>
        </DialogHeader>
        {conflict && (
          <DialogBody className="flex flex-col gap-3">
            <p className="text-sm text-muted-foreground">{t('writeback.conflict.hint')}</p>
            <section aria-label={t('writeback.conflict.diff')} className="flex flex-col gap-1">
              <h4 className="text-xs font-medium">
                {t('writeback.conflict.diff')} · <span className="font-mono">{conflict.path}</span>
              </h4>
              <pre className="max-h-[320px] overflow-auto rounded-md border border-border bg-muted p-3 font-mono text-xs">
                {lines.map((line, index) => (
                  // A diff can repeat a line verbatim, so position is the only stable identity here.
                  // eslint-disable-next-line react/no-array-index-key -- diff lines are positional and never reorder
                  <div key={`${index}:${line}`} className={lineTone(line)}>
                    {line || ' '}
                  </div>
                ))}
              </pre>
            </section>
            <div className="grid gap-3 md:grid-cols-2">
              <section className="flex min-w-0 flex-col gap-1">
                <h4 className="text-xs font-medium">
                  {t('writeback.conflict.remote', { commit: shortSha(conflict.remoteCommit) })}
                </h4>
                <pre className="max-h-[240px] overflow-auto rounded-md border border-border bg-card p-3 font-mono text-xs">
                  {conflict.remote}
                </pre>
              </section>
              <section className="flex min-w-0 flex-col gap-1">
                <h4 className="text-xs font-medium">{t('writeback.conflict.local')}</h4>
                <pre className="max-h-[240px] overflow-auto rounded-md border border-border bg-card p-3 font-mono text-xs">
                  {conflict.local}
                </pre>
              </section>
            </div>
          </DialogBody>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('actions.close', { ns: 'common' })}
          </Button>
          <Button
            permission={PERM.GITOPS_MANAGE}
            disabled={pending || !conflict?.remoteCommit}
            onClick={() => conflict && onCommitOnTop(conflict.remoteCommit)}
          >
            {t('writeback.conflict.commitOnTop')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
