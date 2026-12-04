// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Dialog, DialogBody, DialogContent, DialogHeader, DialogTitle } from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { PERM } from '@core/auth/permissionKeys';
import { formatDate } from '@resources/utils/format';
import { useBuildRuns, useCancelBuildRun, type BuildDefinition, type BuildRun } from '../hooks/useBuilds';
import { BuildLogViewer } from './BuildLogViewer';
import { BuildRunOutcomes } from './BuildRunOutcomes';
import { BuildStatusBadge } from './BuildStatusBadge';

type BuildHistoryDialogProps = {
  definition: BuildDefinition | null;
  onClose: () => void;
};

export function BuildHistoryDialog({ definition, onClose }: BuildHistoryDialogProps) {
  const { t } = useTranslation('images');
  return (
    <Dialog open={definition !== null} onOpenChange={(next) => !next && onClose()}>
      {definition && (
        <DialogContent className="max-w-4xl">
          <DialogHeader>
            <DialogTitle>{t('builds.history.title', { name: definition.name })}</DialogTitle>
          </DialogHeader>
          <DialogBody>
            <BuildHistoryBody definitionId={definition.id} />
          </DialogBody>
        </DialogContent>
      )}
    </Dialog>
  );
}

function BuildHistoryBody({ definitionId }: { definitionId: string }) {
  const { t } = useTranslation('images');
  const runs = useBuildRuns(definitionId);
  const cancel = useCancelBuildRun();
  const [selected, setSelected] = useState<string | null>(null);
  const items = runs.data?.items ?? [];
  const shown = selected ?? items[0]?.id ?? null;

  if (runs.isError) return <ErrorState error={runs.error} onRetry={() => void runs.refetch()} />;
  if (runs.isLoading) return <Spinner decorative />;
  if (items.length === 0) return <p className="text-sm text-muted-foreground">{t('builds.history.empty')}</p>;

  const active = (run: BuildRun) => run.status === 'queued' || run.status === 'running';

  return (
    <div className="grid gap-4 md:grid-cols-[280px_1fr]">
      <ul className="max-h-[460px] space-y-1 overflow-auto" aria-label={t('builds.history.runs')}>
        {items.map((run) => (
          <li key={run.id}>
            <div
              className={`flex items-center gap-2 rounded-md border p-2 ${run.id === shown ? 'border-primary' : 'border-border'}`}
            >
              <Button
                variant="ghost"
                size="sm"
                className="min-w-0 flex-1 justify-start"
                onClick={() => setSelected(run.id)}
              >
                <span className="truncate text-xs">{formatDate(run.createdAt)}</span>
              </Button>
              <BuildStatusBadge state={run.status} />
              <StatusError error={run.error} title={t('builds.history.errorTitle')} />
            </div>
            <div className="mt-1 flex flex-wrap items-center gap-1 px-2 text-xs text-muted-foreground">
              <Badge variant="outline">{t(`builds.trigger.${run.trigger}`)}</Badge>
              {run.commitSha && <span className="font-mono">{run.commitSha.slice(0, 7)}</span>}
              {active(run) && (
                <Button
                  variant="outline"
                  size="sm"
                  permission={PERM.BUILDS_MANAGE}
                  disabled={cancel.isPending || run.cancelRequested}
                  onClick={() => cancel.mutate(run.id)}
                >
                  {t('builds.history.cancel')}
                </Button>
              )}
            </div>
          </li>
        ))}
      </ul>
      <div className="min-w-0 space-y-2">
        {items
          .filter((run) => run.id === shown)
          .map((run) => (
            <div key={run.id} className="space-y-2">
              {run.imageRefs.length > 0 && (
                <p className="font-mono text-xs break-all text-muted-foreground">{run.imageRefs.join('  ')}</p>
              )}
              {run.imageDigest && (
                <p className="font-mono text-xs break-all text-muted-foreground">{run.imageDigest}</p>
              )}
              <BuildRunOutcomes run={run} />
              <BuildLogViewer runId={run.id} />
            </div>
          ))}
      </div>
    </div>
  );
}
