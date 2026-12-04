// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  IconArchive,
  IconHistory,
  IconListDetails,
  IconPencil,
  IconPlayerPlay,
  IconPlus,
  IconTrash,
} from '@tabler/icons-react';
import { toast } from 'sonner';
import { PERM } from '@core/auth/permissionKeys';
import { ANY_ENVIRONMENT } from '@core/auth/usePermission';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@resources/components/ui/Table';
import { formatDate } from '@resources/utils/format';
import { describeCron } from '@resources/utils/schedule';
import { useEnvironmentList } from '@resources/hooks/useEnvironmentList';
import { useRunStackGitBackup, useStackGitBackupPlans, type StackGitBackupPlan } from '../hooks/useStackGitBackup';
import { StackGitDeleteDialog } from './StackGitDeleteDialog';
import { StackGitPlanDialog } from './StackGitPlanDialog';
import { StackGitRestoreFlow } from './StackGitRestoreFlow';
import { StackGitRunsDialog } from './StackGitRunsDialog';

const STATUS_VARIANT = {
  success: 'success',
  unchanged: 'secondary',
  failed: 'destructive',
} as const;

/** StackGitBackupCard lists the stack-config backup plans and opens their create, run, restore and delete flows. */
export function StackGitBackupCard() {
  const { t } = useTranslation('configsync');
  const { t: tc } = useTranslation('common');
  const plans = useStackGitBackupPlans();
  const run = useRunStackGitBackup();
  const environments = useEnvironmentList();
  const environmentName = (id?: string) => (environments.data ?? []).find((e) => e.id === id)?.name ?? id ?? '';
  const [editing, setEditing] = useState<{ plan: StackGitBackupPlan | null } | null>(null);
  const [restoring, setRestoring] = useState<StackGitBackupPlan | null>(null);
  const [deleting, setDeleting] = useState<StackGitBackupPlan | null>(null);
  const [historyPlan, setHistoryPlan] = useState<StackGitBackupPlan | null>(null);

  const runNow = (plan: StackGitBackupPlan) =>
    run.mutate(plan.id, {
      onSuccess: (r) =>
        toast.success(
          r.changed
            ? t('stackGit.toast.runCommitted', { commit: (r.commit ?? '').slice(0, 8) })
            : t('stackGit.toast.runUnchanged'),
        ),
    });

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('stackGit.title')}</CardTitle>
        <CardDescription>{t('stackGit.description')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {/* The environment is picked inside the dialog, so a backups.manage grant on any
            environment opens it; StackGitPlanDialog's Save gates on the one chosen. */}
        <Button
          variant="outline"
          permission={PERM.BACKUPS_MANAGE}
          permissionEnvironmentId={ANY_ENVIRONMENT}
          onClick={() => setEditing({ plan: null })}
        >
          <IconPlus className="size-4" aria-hidden />
          {t('stackGit.add')}
        </Button>
        {plans.isPending && <Spinner />}
        {plans.isError && <ErrorState error={plans.error} onRetry={() => void plans.refetch()} />}
        {plans.data && plans.data.length === 0 && (
          <p className="text-sm text-muted-foreground">{t('stackGit.empty')}</p>
        )}
        {plans.data && plans.data.length > 0 && (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('stackGit.columns.name')}</TableHead>
                <TableHead>{t('stackGit.columns.schedule')}</TableHead>
                <TableHead>{t('stackGit.columns.lastRun')}</TableHead>
                <TableHead>
                  <span className="sr-only">{t('stackGit.columns.actions')}</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {plans.data.map((plan) => (
                <TableRow key={plan.id}>
                  <TableCell>
                    <div className="flex items-center gap-2 font-medium">
                      {plan.name}
                      {plan.environmentId && <Badge variant="secondary">{environmentName(plan.environmentId)}</Badge>}
                    </div>
                    <div className="font-mono text-xs text-muted-foreground">
                      {plan.branch}/{plan.pathPrefix || '.'}
                    </div>
                  </TableCell>
                  <TableCell>
                    {plan.cron ? (
                      <>
                        {describeCron(plan.cron, tc)}
                        <span className="ml-2 font-mono text-xs opacity-70">{plan.cron}</span>
                        {plan.nextRunAt && (
                          <div className="text-xs text-muted-foreground">
                            {t('stackGit.nextRun', { when: formatDate(plan.nextRunAt) })}
                          </div>
                        )}
                      </>
                    ) : (
                      t('stackGit.manualOnly')
                    )}
                  </TableCell>
                  <TableCell>
                    {plan.lastStatus ? (
                      <div className="flex items-center gap-2">
                        <Badge variant={STATUS_VARIANT[plan.lastStatus]}>
                          {t(`stackGit.status.${plan.lastStatus}`)}
                        </Badge>
                        <StatusError error={plan.lastError} />
                        {plan.lastRunAt && (
                          <span className="text-xs text-muted-foreground">{formatDate(plan.lastRunAt)}</span>
                        )}
                      </div>
                    ) : (
                      t('stackGit.never')
                    )}
                  </TableCell>
                  <TableCell>
                    <div className="flex justify-end gap-1">
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={t('stackGit.run')}
                        permission={PERM.BACKUPS_MANAGE}
                        permissionEnvironmentId={plan.environmentId}
                        disabled={run.isPending}
                        onClick={() => runNow(plan)}
                      >
                        <IconPlayerPlay className="size-4" aria-hidden />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={t('stackGit.runsAction')}
                        permission={PERM.BACKUPS_VIEW}
                        permissionEnvironmentId={plan.environmentId}
                        onClick={() => setHistoryPlan(plan)}
                      >
                        <IconListDetails className="size-4" aria-hidden />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={t('stackGit.restoreAction')}
                        permission={PERM.RESTORE_VIEW}
                        permissionEnvironmentId={plan.environmentId}
                        onClick={() => setRestoring(plan)}
                      >
                        <IconHistory className="size-4" aria-hidden />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={t('stackGit.edit')}
                        permission={PERM.BACKUPS_MANAGE}
                        permissionEnvironmentId={plan.environmentId}
                        onClick={() => setEditing({ plan })}
                      >
                        <IconPencil className="size-4" aria-hidden />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={t('stackGit.deleteAction')}
                        permission={PERM.BACKUPS_DELETE}
                        permissionEnvironmentId={plan.environmentId}
                        onClick={() => setDeleting(plan)}
                      >
                        <IconTrash className="size-4" aria-hidden />
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
        <p className="flex items-center gap-2 text-xs text-muted-foreground">
          <IconArchive className="size-4" aria-hidden />
          {t('stackGit.secretsNote')}
        </p>
      </CardContent>
      {editing && (
        <StackGitPlanDialog
          key={editing.plan?.id ?? 'new'}
          isOpen
          plan={editing.plan}
          onOpenChange={(isOpen) => !isOpen && setEditing(null)}
        />
      )}
      <StackGitRestoreFlow key={restoring?.id ?? 'none'} plan={restoring} onClose={() => setRestoring(null)} />
      <StackGitDeleteDialog plan={deleting} onOpenChange={(isOpen) => !isOpen && setDeleting(null)} />
      <StackGitRunsDialog plan={historyPlan} onOpenChange={(isOpen) => !isOpen && setHistoryPlan(null)} />
    </Card>
  );
}
