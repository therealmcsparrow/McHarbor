// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useQueryClient } from '@tanstack/react-query';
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
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { COMPUTE_PERM } from '../permissions';
import { formatBytes } from '../format';
import { PoolMoveProgress } from './PoolMoveProgress';
import { usePoolMovePlan, usePoolMoveStatus, useRepairPool, useStartPoolMove } from '../hooks/usePoolMove';
import type { Pool } from '../types';

/** How long the path has to stay unchanged before the host is asked what moving to it involves. */
const PLAN_DELAY_MS = 600;

/**
 * Edit where a pool keeps its data. The field starts at the pool's own path, and a different
 * path is planned against the host as the operator types, so saving is a confirmation of a
 * known file count rather than a guess.
 */
export function MovePoolDialog({ pool, onClose }: { pool: Pool; onClose: () => void }) {
  const { t } = useTranslation('compute');
  const queryClient = useQueryClient();
  const [target, setTarget] = useState(pool.target);
  const [asked, setAsked] = useState('');
  const plan = usePoolMovePlan(pool.id, asked);
  const start = useStartPoolMove();
  const repair = useRepairPool();
  const [started, setStarted] = useState(false);
  const moveStatus = usePoolMoveStatus(pool.id, started);

  const trimmed = target.trim();
  const changed = trimmed !== '' && trimmed !== pool.target;

  useEffect(() => {
    const timer = window.setTimeout(() => setAsked(changed ? trimmed : ''), PLAN_DELAY_MS);
    return () => window.clearTimeout(timer);
  }, [changed, trimmed]);

  const state = moveStatus.data?.state;
  const running = state === 'running';
  const finished = state === 'done';
  const failed = state === 'failed';
  if (started && (finished || failed || start.isError)) setStarted(false);

  // The pool row is rewritten by the server only once the host reports the move is done.
  useEffect(() => {
    if (finished) void queryClient.invalidateQueries({ queryKey: ['compute', 'pools'] });
  }, [finished, queryClient]);

  const busy = running || start.isPending;
  const planned = plan.data && !plan.isFetching && asked === trimmed && plan.data.from !== plan.data.to;

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && !busy && onClose()}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t('pools.move.title', { name: pool.name })}</DialogTitle>
          <DialogDescription>{t('pools.move.body')}</DialogDescription>
        </DialogHeader>

        <div className="grid gap-1.5">
          <Label htmlFor="pool-move-target">{t('pools.move.target')}</Label>
          <Input
            id="pool-move-target"
            value={target}
            disabled={busy || finished}
            autoComplete="off"
            spellCheck={false}
            onChange={(ev) => setTarget(ev.target.value)}
          />
          <p className="text-xs text-muted-foreground">
            {changed ? t('pools.move.current', { path: pool.target }) : t('pools.move.unchanged')}
          </p>
        </div>

        {plan.isFetching ? (
          <div className="flex items-center gap-2 text-sm text-muted-foreground">
            <Spinner decorative className="size-4" />
            {t('pools.move.planning')}
          </div>
        ) : null}

        {plan.isError && asked === trimmed ? (
          <ErrorState variant="inline" error={plan.error} onRetry={() => void plan.refetch()} />
        ) : null}

        {planned && plan.data ? (
          <div className="space-y-3">
            <div className="flex items-center gap-2 rounded-md border border-border p-3 text-xs">
              <span className="truncate font-mono text-muted-foreground">{plan.data.from}</span>
              <IconArrowRight className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
              <span className="truncate font-mono text-foreground">{plan.data.to}</span>
            </div>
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
          </div>
        ) : null}

        {moveStatus.data && (running || finished || failed) ? <PoolMoveProgress data={moveStatus.data} /> : null}

        <div className="rounded-md border border-border p-3">
          <p className="text-xs text-muted-foreground">{t('pools.move.repairHint')}</p>
          <div className="mt-2 flex flex-wrap items-center gap-3">
            <Button
              size="sm"
              variant="outline"
              permission={COMPUTE_PERM.MANAGE}
              disabled={busy || repair.isPending}
              onClick={() => repair.mutate(pool.id)}
            >
              {repair.isPending && <Spinner decorative className="mr-2 size-4" />}
              {t('pools.move.repair')}
            </Button>
            {repair.data ? (
              <span className="text-xs text-success">
                {t('pools.move.repaired', { count: repair.data.moved?.length ?? 0 })}
              </span>
            ) : null}
            {repair.data?.notes?.length ? (
              <span className="text-xs text-muted-foreground">{repair.data.notes.join(' · ')}</span>
            ) : null}
            {repair.data?.failures?.length ? (
              <StatusError
                error={repair.data.failures.map((failure) => `${failure.path}: ${failure.reason}`).join(' | ')}
              />
            ) : null}
          </div>
        </div>

        <DialogFooter>
          <Button variant="ghost" disabled={busy} onClick={onClose}>
            {t(finished ? 'actions.close' : 'actions.cancel', { ns: 'common' })}
          </Button>
          {!finished ? (
            <Button
              variant="destructive"
              permission={COMPUTE_PERM.MANAGE}
              disabled={busy || !planned}
              onClick={() => {
                if (busy || !plan.data) return;
                setStarted(true);
                start.mutate({ poolId: pool.id, target: plan.data.to });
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
