// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Badge } from '@resources/components/ui/Badge';
import { StatusError } from '@resources/components/ui/StatusError';
import { timeAgo } from '@resources/utils/format';
import type { DeployRecord, DeployStatus } from '@resources/types/stack-hooks';

const STATUS_VARIANT: Record<DeployStatus, 'success' | 'destructive' | 'warning' | 'secondary'> = {
  before_hook: 'secondary',
  deploying: 'secondary',
  succeeded: 'success',
  failed: 'destructive',
  refused: 'warning',
  cancelled: 'warning',
};

/** The sentence a refused deploy carries; an operator reads it through StatusError, with the run link beside it. */
export function refusalMessage(record: DeployRecord, t: (key: string, options?: Record<string, unknown>) => string) {
  if (record.errorCode === 'err.stack.deploy_hook_recursion') return t('hooks.refused.recursion');
  if (record.errorCode === 'err.stack.deploy_in_progress') return t('hooks.refused.inProgress');
  return t('hooks.refused.summary', {
    workflow: record.beforeWorkflowName || record.beforeWorkflowId,
    outcome: t(`hooks.history.outcome.${record.beforeOutcome || 'error'}`),
    run: record.beforeRunId,
  });
}

type HookRunProps = { workflowId: string; workflowName: string; runId: string; detail?: string };

function HookRun({ workflowId, workflowName, runId, detail }: HookRunProps) {
  const { t } = useTranslation('stacks');
  if (!workflowId) return <span className="text-muted-foreground">{t('hooks.history.none')}</span>;
  const label = workflowName || workflowId;
  return (
    <div className="flex flex-col">
      <Link
        to={`/workflows/${encodeURIComponent(workflowId)}/runs`}
        className="text-primary hover:underline"
        aria-label={t('hooks.history.viewRun', { name: label })}
      >
        {label}
      </Link>
      <span className="font-mono text-xs text-muted-foreground">{runId}</span>
      {detail && <span className="text-xs text-muted-foreground">{detail}</span>}
    </div>
  );
}

export function DeployHistory({ records }: { records: DeployRecord[] }) {
  const { t } = useTranslation('stacks');
  if (records.length === 0) {
    return <p className="py-6 text-center text-sm text-muted-foreground">{t('hooks.history.empty')}</p>;
  }
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-sm">
        <thead>
          <tr className="border-b border-border text-xs text-muted-foreground">
            <th className="px-2 py-2 font-medium">{t('hooks.history.when')}</th>
            <th className="px-2 py-2 font-medium">{t('hooks.history.action')}</th>
            <th className="px-2 py-2 font-medium">{t('hooks.history.actor')}</th>
            <th className="px-2 py-2 font-medium">{t('hooks.history.status')}</th>
            <th className="px-2 py-2 font-medium">{t('hooks.history.beforeHook')}</th>
            <th className="px-2 py-2 font-medium">{t('hooks.history.afterHook')}</th>
          </tr>
        </thead>
        <tbody>
          {records.map((r) => (
            <tr key={r.id} className="border-b border-border/50 align-top">
              <td className="px-2 py-2 text-muted-foreground">{timeAgo(r.startedAt)}</td>
              <td className="px-2 py-2">
                {t(`hooks.history.actions.${r.action}`)}
                {r.detail && <span className="block text-xs text-muted-foreground">{r.detail}</span>}
              </td>
              <td className="px-2 py-2 text-muted-foreground">{r.actor}</td>
              <td className="px-2 py-2">
                <div className="flex items-center gap-1">
                  <Badge variant={STATUS_VARIANT[r.status]}>{t(`hooks.history.statusLabel.${r.status}`)}</Badge>
                  {r.status === 'refused' && (
                    <StatusError error={refusalMessage(r, t)} title={t('hooks.refused.title')} />
                  )}
                  {r.status === 'failed' && r.errorDetail !== '' && (
                    <StatusError error={r.errorDetail} title={t('hooks.refused.failedTitle')} />
                  )}
                  {r.hookWarning && (
                    <StatusError error={t('hooks.history.warning')} title={t('hooks.history.beforeHook')} />
                  )}
                </div>
              </td>
              <td className="px-2 py-2">
                <HookRun
                  workflowId={r.beforeWorkflowId}
                  workflowName={r.beforeWorkflowName}
                  runId={r.beforeRunId}
                  detail={r.beforeOutcome ? t(`hooks.history.outcome.${r.beforeOutcome}`) : undefined}
                />
              </td>
              <td className="px-2 py-2">
                <HookRun workflowId={r.afterWorkflowId} workflowName={r.afterWorkflowName} runId={r.afterRunId} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
