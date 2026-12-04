// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconGitPullRequest, IconPlayerPlay, IconRefresh } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { StatusError } from '@resources/components/ui/StatusError';
import { formatDate } from '@resources/utils/format';
import {
  useConfigGitSource,
  usePlanGitConfig,
  type ConfigGitApplyRequest,
  type ConfigGitApplyResult,
  type ConfigGitPlan,
  type ConfigGitSource,
  type ConfigGitStatus,
} from '../hooks/useConfigGitSource';
import { ConfigGitApplyDialog } from './ConfigGitApplyDialog';
import { ConfigGitSourceForm } from './ConfigGitSourceForm';
import { ConfigPlanTable } from './ConfigPlanTable';

const STATUS_VARIANT: Record<ConfigGitStatus, 'success' | 'info' | 'warning' | 'destructive' | 'secondary'> = {
  unchanged: 'secondary',
  proposed: 'info',
  applied: 'success',
  needs_review: 'warning',
  refused: 'warning',
  failed: 'destructive',
};

function short(commit?: string) {
  return (commit ?? '').slice(0, 12);
}

function SourceStatus({ source }: { source: ConfigGitSource }) {
  const { t } = useTranslation('configsync');
  const lastStatus = source.lastStatus || undefined;
  return (
    <dl className="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-[auto_1fr]">
      <dt className="text-muted-foreground">{t('git.status')}</dt>
      <dd className="flex items-center gap-2">
        {lastStatus ? (
          <Badge variant={STATUS_VARIANT[lastStatus]}>{t(`git.statuses.${lastStatus}`)}</Badge>
        ) : (
          t('git.neverChecked')
        )}
        <StatusError error={source.lastError} />
      </dd>
      <dt className="text-muted-foreground">{t('git.lastChecked')}</dt>
      <dd>{source.lastCheckedAt ? formatDate(source.lastCheckedAt) : '—'}</dd>
      <dt className="text-muted-foreground">{t('git.applied')}</dt>
      <dd className="font-mono text-xs">{short(source.appliedCommit) || '—'}</dd>
      <dt className="text-muted-foreground">{t('git.owner')}</dt>
      <dd>{source.ownerName}</dd>
    </dl>
  );
}

/**
 * ConfigGitSourceCard configures the repository directory configuration as code
 * reads, shows what the watcher last did, and plans and applies a commit.
 */
export function ConfigGitSourceCard() {
  const { t } = useTranslation('configsync');
  const source = useConfigGitSource();
  const planGit = usePlanGitConfig();
  const [planned, setPlanned] = useState<ConfigGitPlan | null>(null);
  const [applying, setApplying] = useState<ConfigGitApplyRequest | null>(null);
  const [lastResult, setLastResult] = useState<ConfigGitApplyResult | null>(null);

  const src = source.data;
  const plan = planned?.plan;
  const applicable = plan?.steps.filter((s) => ['create', 'change', 'delete'].includes(s.action)) ?? [];
  const blocked = !plan || plan.summary.invalid > 0 || applicable.every((s) => !s.allowed);
  const runPlan = (commit: string) => {
    setLastResult(null);
    planGit.mutate(commit, { onSuccess: setPlanned });
  };
  const failure = lastResult?.result.results
    .filter((r) => r.status === 'failed')
    .map((r) => `${r.kind} ${r.name}: ${r.error ?? ''}`)
    .join('\n');

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('git.title')}</CardTitle>
        <CardDescription>{t('git.description')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-6">
        {source.isError ? (
          <ErrorState error={source.error} onRetry={() => void source.refetch()} />
        ) : (
          !source.isLoading && <ConfigGitSourceForm key={src?.updatedAt ?? 'new'} source={src} />
        )}
        {src && (
          <div className="space-y-4 border-t border-border pt-4">
            <SourceStatus source={src} />
            {src.pendingCommit && src.pendingSummary && (
              <output className="block text-sm text-foreground">
                {t('git.pending', {
                  commit: short(src.pendingCommit),
                  create: src.pendingSummary.create,
                  change: src.pendingSummary.change,
                  delete: src.pendingSummary.delete,
                })}
              </output>
            )}
            <div className="flex flex-wrap gap-2">
              <Button
                variant="outline"
                permission={PERM.CONFIG_SYNC_VIEW}
                disabled={planGit.isPending}
                onClick={() => runPlan('')}
              >
                <IconRefresh className="size-4" aria-hidden />
                {t('git.planHead')}
              </Button>
              {src.pendingCommit && (
                <Button
                  variant="outline"
                  permission={PERM.CONFIG_SYNC_VIEW}
                  disabled={planGit.isPending}
                  onClick={() => runPlan(src.pendingCommit ?? '')}
                >
                  <IconGitPullRequest className="size-4" aria-hidden />
                  {t('git.reviewProposal')}
                </Button>
              )}
              <Button
                permission={PERM.CONFIG_SYNC_MANAGE}
                disabled={blocked}
                onClick={() =>
                  planned && setApplying({ commit: planned.commit, fingerprint: planned.plan.fingerprint })
                }
              >
                <IconPlayerPlay className="size-4" aria-hidden />
                {t('import.apply')}
              </Button>
            </div>
            {lastResult && (
              <output className="flex items-center gap-2 text-sm text-foreground">
                {t('apply.result', {
                  applied: lastResult.result.applied,
                  skipped: lastResult.result.skipped,
                  failed: lastResult.result.failed,
                })}
                <StatusError error={failure} />
              </output>
            )}
            {planned && (
              <p className="font-mono text-xs text-muted-foreground">
                {t('git.plannedCommit', { commit: planned.commit })}
              </p>
            )}
            {plan && plan.summary.invalid > 0 && (
              <p className="text-sm text-destructive">{t('import.invalidBlocks')}</p>
            )}
            {plan && <ConfigPlanTable plan={plan} />}
            {plan && (
              <ConfigGitApplyDialog
                request={applying}
                summary={plan.summary}
                onOpenChange={(isOpen) => !isOpen && setApplying(null)}
                onSuccess={(result) => {
                  setLastResult(result);
                  setPlanned(null);
                }}
              />
            )}
          </div>
        )}
      </CardContent>
    </Card>
  );
}
