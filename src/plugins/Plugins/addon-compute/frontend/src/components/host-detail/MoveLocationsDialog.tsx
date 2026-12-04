// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconAlertTriangle, IconArrowRight } from '@tabler/icons-react';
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
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { COMPUTE_PERM } from '../../permissions';
import { formatBytes } from '../../format';
import { PoolMoveProgress } from '../PoolMoveProgress';
import {
  type LocationRootKind,
  useLocationsMovePlan,
  useLocationsMoveStatus,
  useStartLocationsMove,
} from '../../hooks/useLocationsMove';

export type LocationsDraft = { vmPath: string; diskPath: string; imagePath: string };

// diskPath is what backend/locations.go hands the agent as CTRoot, so a `ct` move row takes its label.
const FIELD_OF: Record<LocationRootKind, keyof LocationsDraft> = {
  vm: 'vmPath',
  ct: 'diskPath',
  image: 'imagePath',
};

interface MoveLocationsDialogProps {
  envId: string;
  draft: LocationsDraft;
  /** Stores the new locations without touching the data, as Save did before. */
  onSaveOnly: () => void;
  onClose: () => void;
}

export function MoveLocationsDialog({ envId, draft, onSaveOnly, onClose }: MoveLocationsDialogProps) {
  const { t } = useTranslation('compute');
  const plan = useLocationsMovePlan(envId, draft);
  const start = useStartLocationsMove();
  const [started, setStarted] = useState(false);
  const moveStatus = useLocationsMoveStatus(envId, started);

  const state = moveStatus.data?.state;
  const running = started && (start.isPending || state === 'running');
  const finished = state === 'done';
  const failed = state === 'failed';
  // `started` is what keeps useLocationsMoveStatus polling every second; a terminal state stops it.
  if (started && (finished || failed || start.isError)) setStarted(false);

  const moves = plan.data?.moves ?? [];
  const showProgress = moveStatus.data && (running || finished || failed);
  const busy = running || start.isPending;

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && !busy && onClose()}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t('hosts.roots.move.title')}</DialogTitle>
          <DialogDescription>{t('hosts.roots.move.body')}</DialogDescription>
        </DialogHeader>

        {plan.isFetching ? (
          <div className="flex items-center gap-2 text-sm text-muted-foreground">
            <Spinner decorative className="size-4" />
            {t('pools.move.planning')}
          </div>
        ) : null}

        {plan.isError ? <ErrorState variant="inline" error={plan.error} onRetry={() => void plan.refetch()} /> : null}

        {plan.data && !plan.isFetching ? (
          <div className="space-y-3">
            {moves.length === 0 ? (
              <p className="text-sm text-muted-foreground">{t('hosts.roots.move.nothing')}</p>
            ) : (
              <>
                <ul className="space-y-2">
                  {moves.map((move) => (
                    <li key={move.kind} className="rounded-md border border-border p-3 text-xs">
                      <p className="mb-1 text-sm text-foreground">{t(`hosts.roots.${FIELD_OF[move.kind]}`)}</p>
                      <div className="flex items-center gap-2">
                        <span className="truncate font-mono text-muted-foreground">{move.from}</span>
                        <IconArrowRight className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
                        <span className="truncate font-mono text-foreground">{move.to}</span>
                      </div>
                    </li>
                  ))}
                </ul>
                <p className="text-sm text-muted-foreground">
                  {t('pools.move.footprint', { entries: plan.data.entries, size: formatBytes(plan.data.bytes) })}
                </p>
                {plan.data.runningGuests.length > 0 ? (
                  <Alert
                    variant="warning"
                    icon={<IconAlertTriangle className="size-4 shrink-0" aria-hidden="true" />}
                    title={t('pools.move.willStop.title', { count: plan.data.runningGuests.length })}
                    description={t('pools.move.willStop.body')}
                  />
                ) : null}
              </>
            )}
          </div>
        ) : null}

        {showProgress && moveStatus.data ? <PoolMoveProgress data={moveStatus.data} /> : null}

        <DialogFooter>
          <Button variant="ghost" disabled={busy} onClick={onClose}>
            {t(finished ? 'actions.close' : 'actions.cancel', { ns: 'common' })}
          </Button>
          {!finished ? (
            <Button variant="outline" permission={COMPUTE_PERM.MANAGE} disabled={busy} onClick={onSaveOnly}>
              {t('hosts.roots.move.saveOnly')}
            </Button>
          ) : null}
          {!finished ? (
            <Button
              variant="destructive"
              permission={COMPUTE_PERM.MANAGE}
              disabled={busy || !plan.data || moves.length === 0}
              onClick={() => {
                if (busy) return;
                setStarted(true);
                start.mutate({ envId, body: draft });
              }}
            >
              {busy && <Spinner decorative className="mr-2 size-4" />}
              {t('pools.move.submit')}
            </Button>
          ) : null}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
