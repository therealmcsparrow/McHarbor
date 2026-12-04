// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@resources/components/ui/Table';
import { formatDate } from '@resources/utils/format';
import { useStackGitBackupRuns, type StackGitBackupPlan } from '../hooks/useStackGitBackup';

const STATUS_VARIANT = {
  success: 'success',
  unchanged: 'secondary',
  failed: 'destructive',
} as const;

type StackGitRunsDialogProps = {
  plan: StackGitBackupPlan | null;
  onOpenChange: (open: boolean) => void;
};

/** StackGitRunsDialog lists a plan's recorded runs, newest first, with each failure behind its status. */
export function StackGitRunsDialog({ plan, onOpenChange }: StackGitRunsDialogProps) {
  const { t } = useTranslation('configsync');
  const runs = useStackGitBackupRuns(plan?.id ?? null);

  return (
    <Dialog open={plan !== null} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-3xl">
        <DialogHeader>
          <DialogTitle>{t('stackGit.runs.title', { name: plan?.name ?? '' })}</DialogTitle>
          <DialogDescription>{t('stackGit.runs.description')}</DialogDescription>
        </DialogHeader>
        <DialogBody>
          {runs.isPending && <Spinner />}
          {runs.isError && <ErrorState error={runs.error} onRetry={() => void runs.refetch()} />}
          {runs.data && runs.data.length === 0 && (
            <p className="text-sm text-muted-foreground">{t('stackGit.runs.empty')}</p>
          )}
          {runs.data && runs.data.length > 0 && (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('stackGit.runs.columns.started')}</TableHead>
                  <TableHead>{t('stackGit.runs.columns.trigger')}</TableHead>
                  <TableHead>{t('stackGit.runs.columns.status')}</TableHead>
                  <TableHead>{t('stackGit.runs.columns.commit')}</TableHead>
                  <TableHead>{t('stackGit.runs.columns.stacks')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {runs.data.map((run) => (
                  <TableRow key={run.id}>
                    <TableCell className="text-xs">{formatDate(run.startedAt)}</TableCell>
                    <TableCell>{t(`stackGit.runs.trigger.${run.trigger}`)}</TableCell>
                    <TableCell>
                      <div className="flex items-center gap-2">
                        <Badge variant={STATUS_VARIANT[run.status]}>{t(`stackGit.status.${run.status}`)}</Badge>
                        <StatusError error={run.error} />
                      </div>
                    </TableCell>
                    <TableCell className="font-mono text-xs">{run.commit ? run.commit.slice(0, 8) : '—'}</TableCell>
                    <TableCell>{run.stacks}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </DialogBody>
      </DialogContent>
    </Dialog>
  );
}
