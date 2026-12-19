// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import {
  blockingFindings,
  formatBytes,
  useStartMigration,
  type Migration,
  type PlanInput,
} from '../hooks/useEnvMigrate';
import { ContainerTable, FindingList, FolderTable, NotMovedTable, SecretTable, StackTable } from './PlanSections';

type Props = {
  migration: Migration;
  replanning: boolean;
  onReplan: (input: PlanInput) => void;
};

/** PlanView shows the dry run: what moves, what was found, the measured size and downtime, and starts it. */
export function PlanView({ migration, replanning, onReplan }: Props) {
  const { t } = useTranslation('envmigrate');
  const plan = migration.plan;
  const [folders, setFolders] = useState<string[]>(plan.folders.filter((f) => f.selected).map((f) => f.path));
  const [confirmStart, setConfirmStart] = useState(false);
  const start = useStartMigration(migration.id);
  const blocking = blockingFindings(plan);

  const toggle = (path: string, on: boolean) =>
    setFolders((cur) => (on ? [...new Set([...cur, path])] : cur.filter((p) => p !== path)));

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap gap-x-6 gap-y-1 text-sm text-muted-foreground">
        <span>
          {t('plan.summary', {
            stacks: plan.stacks.length,
            containers: plan.containers.length,
            size: formatBytes(plan.totalBytes),
          })}
        </span>
        <span>
          {plan.throughputBps > 0
            ? t('plan.throughput', { rate: formatBytes(plan.throughputBps) })
            : t('plan.noThroughput')}
        </span>
        {plan.route && (
          <span>
            {t('plan.routeLabel')}: {t(`plan.route.${plan.route}`)}
          </span>
        )}
      </div>

      <section className="space-y-2">
        <h3 className="text-sm font-semibold text-foreground">{t('plan.findings')}</h3>
        <FindingList findings={plan.findings} />
      </section>

      <StackTable plan={plan} />
      <ContainerTable plan={plan} />
      <SecretTable plan={plan} />
      <FolderTable plan={plan} selected={folders} onToggle={toggle} />
      <NotMovedTable plan={plan} />

      {blocking.length > 0 && <Alert variant="warning" description={t('plan.blockedHint')} />}
      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          permission={PERM.ENVIRONMENTS_MIGRATE}
          permissionEnvironmentId={migration.sourceEnv}
          disabled={replanning}
          onClick={() =>
            onReplan({
              sourceEnv: migration.sourceEnv,
              targetEnv: migration.targetEnv,
              mode: migration.mode,
              folders,
              autoRollback: migration.autoRollback,
              deepVerify: migration.deepVerify,
            })
          }
        >
          {t('plan.replan')}
        </Button>
        <Button
          permission={PERM.ENVIRONMENTS_MIGRATE}
          permissionEnvironmentId={migration.sourceEnv}
          disabled={blocking.length > 0}
          onClick={() => setConfirmStart(true)}
        >
          {t('plan.start')}
        </Button>
      </div>

      <MutationConfirmDialog
        open={confirmStart}
        onOpenChange={setConfirmStart}
        title={t('plan.startTitle', { source: plan.sourceName, target: plan.targetName })}
        description={t('plan.startDescription')}
        confirmLabel={t('plan.start')}
        variant="caution"
        permission={PERM.ENVIRONMENTS_MIGRATE}
        permissionEnvironmentId={migration.sourceEnv}
        mutation={start}
        variables={undefined}
      />
    </div>
  );
}
