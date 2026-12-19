// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { ProgressBar } from '@resources/components/ui/ProgressBar';
import { StatusError } from '@resources/components/ui/StatusError';
import { PERM } from '@core/auth/permissionKeys';
import {
  formatBytes,
  usePauseMigration,
  useResumeMigration,
  type Migration,
  type MigrationItem,
} from '../hooks/useEnvMigrate';
import { CancelMigrationDialog, RollbackItemDialog } from './MigrationDialogs';

const ITEM_VARIANT: Record<string, 'success' | 'destructive' | 'warning' | 'info' | 'secondary'> = {
  done: 'success',
  failed: 'destructive',
  rolled_back: 'warning',
  skipped: 'secondary',
  pending: 'secondary',
};

function Verification({ item }: { item: MigrationItem }) {
  const { t } = useTranslation('envmigrate');
  const volumes = item.verify.volumes ?? [];
  const allMatch = volumes.length > 0 && volumes.every((v) => v.ok);
  return (
    <div className="flex flex-wrap gap-2 text-xs text-muted-foreground">
      {volumes.length > 0 && (
        <span>{allMatch ? t('run.filesMatch', { files: item.dstFiles }) : t('run.filesDiffer')}</span>
      )}
      {item.verify.servicesOk && <span>{t('run.servicesOk')}</span>}
      {item.verify.portsOk && <span>{t('run.portsOk')}</span>}
    </div>
  );
}

type RowProps = { migration: Migration; item: MigrationItem; onRollback: (item: MigrationItem) => void };

function ItemRow({ migration, item, onRollback }: RowProps) {
  const { t } = useTranslation('envmigrate');
  const canRollBack =
    item.kind !== 'secret' &&
    !migration.committedContainers &&
    !item.verify.sourceRemoved &&
    migration.status !== 'running' &&
    (item.status === 'done' || item.status === 'failed');
  const pct = item.bytesTotal > 0 ? Math.min(100, Math.round((item.bytesDone / item.bytesTotal) * 100)) : 0;
  return (
    <li className="space-y-1.5 px-3 py-2.5">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <Badge variant="outline">{t(`run.kinds.${item.kind}`)}</Badge>
        <span className="font-medium text-foreground">{item.ref}</span>
        <Badge variant={ITEM_VARIANT[item.status] ?? 'info'}>{t(`run.itemStatus.${item.status}`)}</Badge>
        {item.status === 'failed' || item.status === 'rolled_back' ? (
          <StatusError error={item.error} title={t('run.failedTitle')} />
        ) : null}
        {item.verify.sourceRemoved ? (
          <Badge variant="warning" title={t('run.sourceRemovedHint')}>
            {t('run.sourceRemoved')}
          </Badge>
        ) : null}
        {item.verify.commitError ? (
          <>
            <Badge variant="destructive">{t('run.commitFailed')}</Badge>
            <StatusError error={item.verify.commitError} title={t('run.commitFailedTitle')} />
          </>
        ) : null}
        <div className="flex-1" />
        {canRollBack && (
          <Button
            size="sm"
            variant="outline"
            permission={PERM.ENVIRONMENTS_MIGRATE}
            permissionEnvironmentId={migration.sourceEnv}
            onClick={() => onRollback(item)}
          >
            {t('run.rollback')}
          </Button>
        )}
      </div>
      {item.bytesTotal > 0 && (
        <div className="flex items-center gap-3">
          <ProgressBar value={pct} size="sm" className="max-w-xs flex-1" aria-label={item.ref} />
          <span className="text-xs text-muted-foreground">
            {t('run.copied', { done: formatBytes(item.bytesDone), total: formatBytes(item.bytesTotal) })}
          </span>
        </div>
      )}
      <Verification item={item} />
    </li>
  );
}

/** RunView is the live per-item timeline with pause, resume, cancel and per-stack rollback. */
export function RunView({ migration }: { migration: Migration }) {
  const { t } = useTranslation('envmigrate');
  const pause = usePauseMigration(migration.id);
  const resume = useResumeMigration(migration.id);
  const [cancelOpen, setCancelOpen] = useState(false);
  const [rollbackItem, setRollbackItem] = useState<MigrationItem | null>(null);
  const cancellable =
    !migration.committedContainers &&
    migration.status !== 'cancelled' &&
    migration.status !== 'rolled_back' &&
    !migration.items.some((i) => i.verify.sourceRemoved);

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="text-sm font-semibold text-foreground">{t('run.items')}</h3>
        <Badge variant="info">{t(`run.status.${migration.status}`)}</Badge>
        <StatusError error={migration.lastError} title={t('run.failedTitle')} />
        <div className="flex-1" />
        {migration.status === 'running' && (
          <Button
            size="sm"
            variant="outline"
            permission={PERM.ENVIRONMENTS_MIGRATE}
            permissionEnvironmentId={migration.sourceEnv}
            disabled={pause.isPending}
            onClick={() => pause.mutate()}
          >
            {t('run.pause')}
          </Button>
        )}
        {migration.status === 'paused' && (
          <Button
            size="sm"
            variant="outline"
            permission={PERM.ENVIRONMENTS_MIGRATE}
            permissionEnvironmentId={migration.sourceEnv}
            disabled={resume.isPending}
            onClick={() => resume.mutate()}
          >
            {t('run.resume')}
          </Button>
        )}
        {cancellable && (
          <Button
            size="sm"
            variant="destructive"
            permission={PERM.ENVIRONMENTS_MIGRATE}
            permissionEnvironmentId={migration.sourceEnv}
            onClick={() => setCancelOpen(true)}
          >
            {t('run.cancel')}
          </Button>
        )}
      </div>
      <ul className="divide-y divide-border rounded-lg border border-border">
        {migration.items.map((item) => (
          <ItemRow key={item.id} migration={migration} item={item} onRollback={setRollbackItem} />
        ))}
      </ul>
      <CancelMigrationDialog migration={migration} open={cancelOpen} onOpenChange={setCancelOpen} />
      {rollbackItem && (
        <RollbackItemDialog
          migration={migration}
          item={rollbackItem}
          open
          onOpenChange={(next) => {
            if (!next) setRollbackItem(null);
          }}
        />
      )}
    </div>
  );
}
