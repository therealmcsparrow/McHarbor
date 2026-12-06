// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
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
import { Label } from '@resources/components/ui/Label';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Skeleton } from '@resources/components/ui/Skeleton';
import { formatBytes } from '@resources/utils/format';
import { useMovePlan, useStartMove, type MovePlanItem } from '../hooks/useDataRootMove';
import { useDataRootSettings } from '../hooks/useDataRootSettings';
import { checkGroup } from './DataRootChecks';
import { DataRootUnavailable } from './DataRootUnavailable';
import { formatDuration, itemKey, MoveRow } from './DataRootMoveRow';

/** The new root must hold the ticked data plus this much headroom, the same factor the server checks. */
const SPACE_HEADROOM = 1.2;

const itemBytes = (item: MovePlanItem) => (item.allocBytes > 0 ? item.allocBytes : item.bytes);

type MoveSheetProps = {
  envId: string;
  toRoot: string;
  graceHours: number;
  /** Sent with the keep-everything save, as the card's own save would. */
  acknowledgeWarnings?: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

/**
 * Offered before a changed data root is stored: pick which existing workloads to copy to it. Keeping
 * everything saves the root; starting a move commits it on the server; closing changes nothing.
 */
export function DataRootMoveSheet({
  envId,
  toRoot,
  graceHours,
  acknowledgeWarnings,
  open: isOpen,
  onOpenChange,
}: MoveSheetProps) {
  const { t, i18n } = useTranslation('environments');
  const planQuery = useMovePlan(envId, toRoot, isOpen);
  const start = useStartMove(envId);
  const { save } = useDataRootSettings(envId);
  const [ticked, setTicked] = useState<ReadonlySet<string>>(new Set());
  const [confirming, setConfirming] = useState(false);
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');

  const plan = planQuery.data;
  const crossFilesystem = plan
    ? !plan.sameFs || (plan.warnings ?? []).some((c) => c.code === 'cross_filesystem')
    : false;
  const listedWarnings = (plan?.warnings ?? []).filter((c) => c.code !== 'cross_filesystem');
  const items = plan?.items ?? [];
  const selected = items.filter((item) => item.movable && ticked.has(itemKey(item)));
  const needed = Math.ceil(selected.reduce((sum, item) => sum + itemBytes(item), 0) * SPACE_HEADROOM);
  const enoughSpace = plan !== undefined && needed <= plan.freeBytes;
  const downtime = selected.reduce((sum, item) => sum + item.downtimeSeconds, 0);
  const canStart = selected.length > 0 && enoughSpace;

  function toggle(item: MovePlanItem, on: boolean) {
    setTicked((current) => {
      const next = new Set(current);
      if (on) next.add(itemKey(item));
      else next.delete(itemKey(item));
      return next;
    });
  }

  function closeAll(next: boolean) {
    if (!next) {
      setConfirming(false);
      setPassword('');
      setTotpCode('');
      setTicked(new Set());
      start.reset();
      save.reset();
    }
    onOpenChange(next);
  }

  const startVariables = {
    toRoot,
    items: selected.map(({ kind, ref }) => ({ kind, ref })),
    graceHours,
    password,
    totpCode,
  };

  function keepEverything() {
    save.mutate(
      { dataRoot: toRoot, graceHours, ...(acknowledgeWarnings ? { acknowledgeWarnings: true } : {}) },
      { onSuccess: () => closeAll(false) },
    );
  }

  function confirmStart() {
    start.mutate(startVariables, { onSuccess: () => closeAll(false) });
  }

  return (
    <>
      <Dialog open={isOpen} onOpenChange={closeAll}>
        <DialogContent className="max-w-3xl">
          <DialogHeader>
            <DialogTitle>{t('dataRoot.move.title')}</DialogTitle>
            <DialogDescription>{t('dataRoot.move.description', { root: toRoot })}</DialogDescription>
          </DialogHeader>
          <DialogBody className="space-y-4">
            {planQuery.isPending && (
              <output className="block space-y-2">
                <p className="text-sm text-muted-foreground">{t('dataRoot.move.planning')}</p>
                <Skeleton className="h-16 w-full" />
                <Skeleton className="h-16 w-full" />
              </output>
            )}
            {planQuery.isError && (
              <ErrorState
                variant="card"
                title={t('dataRoot.move.planFailed')}
                error={planQuery.error}
                onRetry={() => void planQuery.refetch()}
                retrying={planQuery.isFetching}
              />
            )}
            {save.isError && <Alert variant="destructive" description={save.error.message} />}
            {plan && (
              <>
                {crossFilesystem && (
                  <Alert
                    variant="warning"
                    title={t('dataRoot.checks.cross_filesystem.title')}
                    description={t('dataRoot.move.crossFilesystem')}
                  />
                )}
                {listedWarnings.length > 0 && (
                  <Alert variant="warning" title={t('dataRoot.warningsTitle')}>
                    <ul className="space-y-1">
                      {listedWarnings.map((check) => (
                        <li key={`${check.code}:${check.detail ?? ''}`}>
                          {t(`dataRoot.checks.${checkGroup(check.code)}.title`)}
                        </li>
                      ))}
                    </ul>
                  </Alert>
                )}
                <DataRootUnavailable participants={plan.unavailable ?? []} />
                {items.length === 0 ? (
                  <p className="text-sm text-muted-foreground">{t('dataRoot.move.empty')}</p>
                ) : (
                  <>
                    <div className="flex flex-wrap gap-2">
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() =>
                          setTicked(new Set(items.filter((item) => item.movable).map((item) => itemKey(item))))
                        }
                      >
                        {t('dataRoot.move.selectAll')}
                      </Button>
                      <Button variant="ghost" size="sm" onClick={() => setTicked(new Set())}>
                        {t('dataRoot.move.selectNone')}
                      </Button>
                    </div>
                    <ul className="space-y-2">
                      {items.map((item) => (
                        <MoveRow
                          key={itemKey(item)}
                          item={item}
                          checked={ticked.has(itemKey(item))}
                          onCheckedChange={(on) => toggle(item, on)}
                          language={i18n.language}
                        />
                      ))}
                    </ul>
                  </>
                )}
                {(plan.volumes ?? []).length > 0 && (
                  <Alert variant="info" title={t('dataRoot.move.volumesTitle')}>
                    <p className="text-xs text-muted-foreground">{t('dataRoot.move.volumesBody')}</p>
                    <ul className="mt-1 font-mono text-xs">
                      {(plan.volumes ?? []).map((volume) => (
                        <li key={`${volume.name}:${volume.workload ?? ''}`}>
                          {volume.workload ? `${volume.name} (${volume.workload})` : volume.name}
                        </li>
                      ))}
                    </ul>
                  </Alert>
                )}
                {selected.length > 0 && (
                  <Alert
                    variant={enoughSpace ? 'success' : 'destructive'}
                    description={t(enoughSpace ? 'dataRoot.move.spaceOk' : 'dataRoot.move.spaceShort', {
                      needed: formatBytes(needed),
                      free: formatBytes(plan.freeBytes),
                    })}
                  />
                )}
              </>
            )}
          </DialogBody>
          <DialogFooter>
            <Button
              variant="outline"
              permission={PERM.ENVIRONMENTS_MANAGE}
              disabled={save.isPending || start.isPending}
              onClick={keepEverything}
            >
              {t('dataRoot.move.keepButton')}
            </Button>
            <Button permission={PERM.DATA_ROOT_MOVE} disabled={!canStart} onClick={() => setConfirming(true)}>
              {t('dataRoot.move.start')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={isOpen && confirming}
        onOpenChange={(next) => {
          setConfirming(next);
          if (!next) start.reset();
        }}
        title={t('dataRoot.move.confirmTitle', { count: selected.length })}
        description={t('dataRoot.move.confirmDescription', {
          time: formatDuration(downtime, i18n.language),
        })}
        confirmLabel={t('dataRoot.move.start')}
        variant="caution"
        permission={PERM.DATA_ROOT_MOVE}
        disabled={password === '' && totpCode === ''}
        loading={start.isPending}
        onConfirm={confirmStart}
      >
        <div className="space-y-3">
          <Alert variant="warning" description={t('dataRoot.move.rollbackNote')} />
          <p className="text-xs text-muted-foreground">{t('dataRoot.move.stepUpHint')}</p>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="data-root-move-password">{t('dataRoot.move.stepUpPassword')}</Label>
            <PasswordInput
              id="data-root-move-password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="data-root-move-totp">{t('dataRoot.move.stepUpTotp')}</Label>
            <Input
              id="data-root-move-totp"
              inputMode="numeric"
              autoComplete="one-time-code"
              value={totpCode}
              onChange={(e) => setTotpCode(e.target.value)}
            />
          </div>
          {start.isError && (
            <p
              role="alert"
              className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs break-words whitespace-pre-wrap text-destructive"
            >
              {start.error.message}
            </p>
          )}
        </div>
      </ConfirmDialog>
    </>
  );
}
