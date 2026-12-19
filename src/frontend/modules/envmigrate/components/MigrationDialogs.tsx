// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { PERM } from '@core/auth/permissionKeys';
import {
  useCancelMigration,
  useCommitContainers,
  useCommitVolumes,
  useRetireSource,
  useRollbackItem,
  stuckItems,
  type Migration,
  type MigrationItem,
} from '../hooks/useEnvMigrate';

type DialogProps = {
  migration: Migration;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

/** CancelMigrationDialog stops the run and rolls back every stack and container it moved. */
export function CancelMigrationDialog({ migration, open: isOpen, onOpenChange, onSuccess }: DialogProps) {
  const { t } = useTranslation('envmigrate');
  const cancel = useCancelMigration(migration.id);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('cancel.title')}
      description={t('cancel.description')}
      confirmLabel={t('run.cancel')}
      permission={PERM.ENVIRONMENTS_MIGRATE}
      permissionEnvironmentId={migration.sourceEnv}
      mutation={cancel}
      variables={undefined}
      onSuccess={onSuccess}
    />
  );
}

/** RollbackItemDialog returns one moved stack or container to the old host. */
export function RollbackItemDialog({
  migration,
  item,
  open: isOpen,
  onOpenChange,
  onSuccess,
}: DialogProps & { item: MigrationItem }) {
  const { t } = useTranslation('envmigrate');
  const rollback = useRollbackItem(migration.id);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('rollback.title', { name: item.ref })}
      description={t('rollback.description')}
      confirmLabel={t('run.rollback')}
      permission={PERM.ENVIRONMENTS_MIGRATE}
      permissionEnvironmentId={migration.sourceEnv}
      mutation={rollback}
      variables={{ itemId: item.id }}
      onSuccess={onSuccess}
    />
  );
}

/** CommitContainersDialog removes the stopped containers on the old host; no rollback is offered after it. */
export function CommitContainersDialog({ migration, open: isOpen, onOpenChange, onSuccess }: DialogProps) {
  const { t } = useTranslation('envmigrate');
  const commit = useCommitContainers(migration.id);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('finish.containers.title')}
      description={t('finish.containers.description', { source: migration.plan.sourceName })}
      confirmLabel={t('finish.containers.action')}
      permission={PERM.ENVIRONMENTS_MIGRATE}
      permissionEnvironmentId={migration.sourceEnv}
      mutation={commit}
      variables={undefined}
      onSuccess={onSuccess}
    />
  );
}

/** CommitVolumesDialog removes the volumes on the old host once the operator types its name. */
export function CommitVolumesDialog({ migration, open: isOpen, onOpenChange, onSuccess }: DialogProps) {
  const { t } = useTranslation('envmigrate');
  const commit = useCommitVolumes(migration.id);
  const [typed, setTyped] = useState('');
  const sourceName = migration.plan.sourceName;
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={(next) => {
        if (!next) setTyped('');
        onOpenChange(next);
      }}
      title={t('finish.volumes.title')}
      description={t('finish.volumes.description', { source: sourceName })}
      confirmLabel={t('finish.volumes.action')}
      permission={PERM.ENVIRONMENTS_MIGRATE}
      permissionEnvironmentId={migration.sourceEnv}
      mutation={commit}
      variables={{ confirmName: typed }}
      disabled={typed !== sourceName}
      onSuccess={onSuccess}
    >
      <div className="space-y-1.5">
        <Label htmlFor="em-confirm-name">{t('finish.volumes.typeName')}</Label>
        <Input id="em-confirm-name" value={typed} autoComplete="off" onChange={(e) => setTyped(e.target.value)} />
      </div>
    </MutationConfirmDialog>
  );
}

/**
 * RetireDialog offers an instance backup, then merges the old environment into the new one through the
 * existing merge route and its own gate (environments.manage); the new environment's id is kept.
 */
export function RetireDialog({ migration, open: isOpen, onOpenChange, onSuccess }: DialogProps) {
  const { t } = useTranslation('envmigrate');
  const retire = useRetireSource(migration);
  const [backup, setBackup] = useState(true);
  const [passphrase, setPassphrase] = useState('');
  const [typed, setTyped] = useState('');
  const { sourceName: source, targetName: target } = migration.plan;
  const leftBehind = migration.plan.notMoved.length;
  const stuck = stuckItems(migration);
  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={(next) => {
        if (!next) {
          setTyped('');
          setPassphrase('');
        }
        onOpenChange(next);
      }}
      title={t('finish.retire.title')}
      description={t('finish.retire.description', { source, target })}
      confirmLabel={t('finish.retire.action', { source })}
      permission={backup ? [PERM.ENVIRONMENTS_MANAGE, PERM.INSTANCE_BACKUP_MANAGE] : PERM.ENVIRONMENTS_MANAGE}
      mutation={retire}
      variables={{ backup, passphrase }}
      disabled={typed !== source || stuck.length > 0}
      onSuccess={onSuccess}
    >
      <div className="space-y-3">
        {stuck.length > 0 && (
          <Alert
            variant="destructive"
            description={t('finish.retire.blocked', { names: stuck.map((i) => i.ref).join(', ') })}
          />
        )}
        {leftBehind > 0 && (
          <Alert variant="warning" description={t('finish.retire.warning', { count: leftBehind, target })} />
        )}
        <div className="flex items-center gap-2">
          <Checkbox id="em-backup" checked={backup} onCheckedChange={(v) => setBackup(v === true)} />
          <Label htmlFor="em-backup">{t('finish.retire.backup')}</Label>
        </div>
        {backup && (
          <div className="space-y-1.5">
            <Label htmlFor="em-passphrase">{t('finish.retire.passphrase')}</Label>
            <PasswordInput
              id="em-passphrase"
              value={passphrase}
              autoComplete="new-password"
              onChange={(e) => setPassphrase(e.target.value)}
            />
          </div>
        )}
        <div className="space-y-1.5">
          <Label htmlFor="em-retire-name">{t('finish.volumes.typeName')}</Label>
          <Input id="em-retire-name" value={typed} autoComplete="off" onChange={(e) => setTyped(e.target.value)} />
        </div>
      </div>
    </MutationConfirmDialog>
  );
}
