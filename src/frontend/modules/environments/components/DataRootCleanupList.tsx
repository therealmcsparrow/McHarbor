// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Skeleton } from '@resources/components/ui/Skeleton';
import { StatusError } from '@resources/components/ui/StatusError';
import { formatBytes } from '@resources/utils/format';
import {
  secondsUntil,
  useCanViewMoves,
  useDeleteCopyNow,
  useKeepCopy,
  useNow,
  useOldCopies,
  type DataRootMoveItem,
} from '../hooks/useDataRootMove';
import { DataRootCopyNotes } from './DataRootCopyNotes';
import { formatRemaining, useKindName } from './DataRootMoveRow';

function DeleteCopyDialog({ envId, item, onClose }: { envId: string; item: DataRootMoveItem; onClose: () => void }) {
  const { t } = useTranslation('environments');
  const remove = useDeleteCopyNow(envId);
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');

  function dismiss() {
    remove.reset();
    onClose();
  }

  return (
    <ConfirmDialog
      open
      onOpenChange={(next) => {
        if (!next) dismiss();
      }}
      title={t('dataRoot.cleanup.confirmTitle', { name: item.name })}
      description={t('dataRoot.cleanup.confirmDescription', {
        path: item.oldPath,
        size: formatBytes(item.bytes),
      })}
      confirmLabel={t('dataRoot.cleanup.deleteNow')}
      variant="destructive"
      permission={PERM.DATA_ROOT_MOVE}
      disabled={password === '' && totpCode === ''}
      loading={remove.isPending}
      onConfirm={() =>
        remove.mutate({ moveId: item.moveId, itemId: item.id, password, totpCode }, { onSuccess: dismiss })
      }
    >
      <div className="space-y-3">
        <p className="text-xs text-muted-foreground">{t('dataRoot.cleanup.stepUpHint')}</p>
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="data-root-delete-password">{t('dataRoot.move.stepUpPassword')}</Label>
          <PasswordInput
            id="data-root-delete-password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </div>
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="data-root-delete-totp">{t('dataRoot.move.stepUpTotp')}</Label>
          <Input
            id="data-root-delete-totp"
            inputMode="numeric"
            autoComplete="one-time-code"
            value={totpCode}
            onChange={(e) => setTotpCode(e.target.value)}
          />
        </div>
        {remove.isError && (
          <p
            role="alert"
            className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs break-words whitespace-pre-wrap text-destructive"
          >
            {remove.error.message}
          </p>
        )}
      </div>
    </ConfirmDialog>
  );
}

function GraceText({ item, now, language }: { item: DataRootMoveItem; now: number; language: string }) {
  const { t } = useTranslation('environments');
  if (item.phase === 'kept') return <>{t('dataRoot.cleanup.kept')}</>;
  if (item.phase === 'deleting') return <>{t('dataRoot.cleanup.deleting')}</>;
  if (item.phase === 'failed') return <>{t('dataRoot.cleanup.failedKept')}</>;
  if (item.phase !== 'grace') return <>{t('dataRoot.cleanup.waiting')}</>;
  const left = secondsUntil(item.deleteAfter, now);
  if (left === null) return <>{t('dataRoot.cleanup.graceUnknown')}</>;
  if (left === 0) return <>{t('dataRoot.cleanup.graceDue')}</>;
  return <>{t('dataRoot.cleanup.graceLeft', { time: formatRemaining(left, language) })}</>;
}

function CleanupRow({
  item,
  now,
  language,
  onKeep,
  keeping,
  onDelete,
}: {
  item: DataRootMoveItem;
  now: number;
  language: string;
  onKeep: () => void;
  keeping: boolean;
  onDelete: () => void;
}) {
  const { t } = useTranslation('environments');
  const kindName = useKindName();
  const canKeep = item.phase === 'healthy' || item.phase === 'grace';
  const canDelete = item.phase === 'grace' || item.phase === 'kept' || item.phase === 'failed';
  return (
    <li className="flex flex-wrap items-center gap-3 rounded-md border border-border bg-card p-3">
      <div className="min-w-0 flex-1 space-y-1">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-medium text-foreground">{item.name}</span>
          <Badge variant="outline">{kindName(item.kind, item.labelNs, item.labelKey)}</Badge>
          <span className="text-xs text-foreground">{formatBytes(item.bytes)}</span>
        </div>
        <p className="font-mono text-xs break-all text-muted-foreground">{item.oldPath}</p>
        <p className="text-xs text-muted-foreground">
          <GraceText item={item} now={now} language={language} />
        </p>
        <DataRootCopyNotes item={item} />
        {item.errorMessage && (
          <p className="flex flex-wrap items-center gap-2 text-xs break-words text-destructive">
            {item.errorMessage}
            {(item.errorDetail ?? '').trim() !== '' && (
              <StatusError error={item.errorDetail} title={t('dataRoot.progress.errorTitle', { name: item.name })} />
            )}
          </p>
        )}
      </div>
      <div className="flex gap-2">
        {canKeep && (
          <Button
            variant="outline"
            size="sm"
            permission={PERM.DATA_ROOT_MOVE}
            disabled={keeping}
            aria-label={t('dataRoot.cleanup.keepAria', { name: item.name })}
            onClick={onKeep}
          >
            {t('dataRoot.cleanup.keep')}
          </Button>
        )}
        {canDelete && (
          <Button
            variant="destructive"
            size="sm"
            permission={PERM.DATA_ROOT_MOVE}
            aria-label={t('dataRoot.cleanup.deleteAria', { name: item.name })}
            onClick={onDelete}
          >
            {t('dataRoot.cleanup.deleteNow')}
          </Button>
        )}
      </div>
    </li>
  );
}

/** Old copies a move left behind, each with its grace time and the keep and delete-now choices. */
export function DataRootCleanupList({ envId }: { envId: string }) {
  const { t, i18n } = useTranslation('environments');
  const allowed = useCanViewMoves();
  const query = useOldCopies(envId, allowed);
  const keep = useKeepCopy(envId);
  const [deleting, setDeleting] = useState<DataRootMoveItem | null>(null);
  const copies = (query.data?.pages ?? []).flat();
  const now = useNow(
    copies.some((item) => item.phase === 'grace'),
    30_000,
  );

  if (!allowed) return <Alert variant="info" description={t('dataRoot.manageRequired')} />;
  if (query.isPending) return <Skeleton className="h-16 w-full" />;
  if (query.isError) {
    return (
      <ErrorState
        variant="card"
        title={t('dataRoot.cleanup.loadFailed')}
        error={query.error}
        onRetry={() => void query.refetch()}
        retrying={query.isFetching}
      />
    );
  }
  if (copies.length === 0) return null;
  return (
    <section className="space-y-3" aria-label={t('dataRoot.cleanup.title')}>
      <div>
        <h3 className="text-sm font-semibold text-foreground">{t('dataRoot.cleanup.title')}</h3>
        <p className="text-xs text-muted-foreground">{t('dataRoot.cleanup.description')}</p>
      </div>
      <ul className="space-y-2">
        {copies.map((item) => (
          <CleanupRow
            key={item.id}
            item={item}
            now={now}
            language={i18n.language}
            keeping={keep.isPending && keep.variables?.itemId === item.id}
            onKeep={() => keep.mutate({ moveId: item.moveId, itemId: item.id })}
            onDelete={() => setDeleting(item)}
          />
        ))}
      </ul>
      {query.hasNextPage && (
        <Button
          variant="outline"
          size="sm"
          disabled={query.isFetchingNextPage}
          onClick={() => void query.fetchNextPage()}
        >
          {t('dataRoot.cleanup.loadMore')}
        </Button>
      )}
      {deleting && <DeleteCopyDialog envId={envId} item={deleting} onClose={() => setDeleting(null)} />}
    </section>
  );
}
