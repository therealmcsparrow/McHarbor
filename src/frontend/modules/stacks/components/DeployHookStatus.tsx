// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useRef } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { useStackDeployHooks, useStackDeploys } from '@resources/hooks/useStacks';
import { refusalMessage } from './tabs/DeployHistory';

const IN_FLIGHT = new Set(['before_hook', 'deploying']);

/**
 * The deploy step a hook adds to a stack page. A stack with a before-deploy hook deploys in the
 * background, so this follows its history row: a spinner while the hook runs, then the outcome,
 * a refused or failed deploy through StatusError with a link to the hook workflow's runs.
 */
export function DeployHookStatus({ stackName }: { stackName: string }) {
  const { t } = useTranslation('stacks');
  const queryClient = useQueryClient();
  const { data: hooks } = useStackDeployHooks(stackName);
  const hasHook = !!hooks?.available && hooks.beforeWorkflowId !== '';
  const { data: deploys = [] } = useStackDeploys(stackName, hasHook);
  const latest = deploys[0];

  // The stack list and detail only learn the deploy ended when something refreshes them.
  const wasInFlight = useRef(false);
  const inFlight = !!latest && IN_FLIGHT.has(latest.status);
  useEffect(() => {
    if (wasInFlight.current && !inFlight) void queryClient.invalidateQueries({ queryKey: ['stacks'] });
    wasInFlight.current = inFlight;
  }, [inFlight, queryClient]);

  if (!hasHook || !latest) return null;

  if (latest.status === 'before_hook') {
    return (
      <output className="flex items-center gap-2 rounded-lg border border-border bg-card px-4 py-2 text-sm">
        <Spinner size="sm" decorative />
        <span>{t('hooks.progress.running')}</span>
        <span className="text-muted-foreground">{latest.beforeWorkflowName || hooks.beforeWorkflowName}</span>
      </output>
    );
  }
  if (latest.status === 'refused') {
    return (
      <div role="alert" className="flex items-center gap-2 rounded-lg border border-border bg-card px-4 py-2 text-sm">
        <span className="font-medium text-destructive">{t('hooks.refused.title')}</span>
        <StatusError error={refusalMessage(latest, t)} title={t('hooks.refused.title')} />
        {latest.beforeWorkflowId && (
          <Link
            to={`/workflows/${encodeURIComponent(latest.beforeWorkflowId)}/runs`}
            className="text-primary hover:underline"
          >
            {t('hooks.refused.viewRuns')}
          </Link>
        )}
        <span className="font-mono text-xs text-muted-foreground">{latest.beforeRunId}</span>
      </div>
    );
  }
  if (latest.status === 'failed' && latest.errorDetail !== '') {
    return (
      <div role="alert" className="flex items-center gap-2 rounded-lg border border-border bg-card px-4 py-2 text-sm">
        <span className="font-medium text-destructive">{t('hooks.refused.failedTitle')}</span>
        <StatusError error={latest.errorDetail} title={t('hooks.refused.failedTitle')} />
      </div>
    );
  }
  return null;
}
