// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { PERM } from '@core/auth/permissionKeys';
import { stuckItems, type Migration } from '../hooks/useEnvMigrate';
import { CommitContainersDialog, CommitVolumesDialog, RetireDialog } from './MigrationDialogs';

type Step = 'containers' | 'volumes' | 'retire';

function StepRow({
  title,
  description,
  done,
  doneLabel,
  children,
}: {
  title: string;
  description: string;
  done: boolean;
  doneLabel: string;
  children: ReactNode;
}) {
  return (
    <li className="flex flex-wrap items-start gap-3 px-3 py-3">
      <div className="min-w-0 flex-1 space-y-0.5">
        <p className="text-sm font-medium text-foreground">{title}</p>
        <p className="text-xs text-muted-foreground">{description}</p>
      </div>
      {done ? <span className="text-xs text-muted-foreground">{doneLabel}</span> : children}
    </li>
  );
}

/** FinishView holds the three separate, confirmed commit steps that end a migration. */
export function FinishView({ migration, onRetired }: { migration: Migration; onRetired: () => void }) {
  const { t } = useTranslation('envmigrate');
  const [openStep, setOpenStep] = useState<Step | null>(null);
  const { sourceName: source, targetName: target } = migration.plan;
  const committed = Boolean(migration.committedContainers);
  const closeStep = (next: boolean) => {
    if (!next) setOpenStep(null);
  };
  return (
    <section className="space-y-2">
      <h3 className="text-sm font-semibold text-foreground">{t('finish.title')}</h3>
      <p className="text-xs text-muted-foreground">{t('finish.description')}</p>
      <ol className="divide-y divide-border rounded-lg border border-border">
        <StepRow
          title={t('finish.containers.title')}
          description={t('finish.containers.description', { source })}
          done={committed}
          doneLabel={t('finish.containers.done')}
        >
          <Button
            size="sm"
            variant="destructive"
            permission={PERM.ENVIRONMENTS_MIGRATE}
            permissionEnvironmentId={migration.sourceEnv}
            onClick={() => setOpenStep('containers')}
          >
            {t('finish.containers.action')}
          </Button>
        </StepRow>
        <StepRow
          title={t('finish.volumes.title')}
          description={committed ? t('finish.volumes.description', { source }) : t('finish.volumes.needsContainers')}
          done={Boolean(migration.committedVolumes)}
          doneLabel={t('finish.volumes.done')}
        >
          <Button
            size="sm"
            variant="destructive"
            permission={PERM.ENVIRONMENTS_MIGRATE}
            permissionEnvironmentId={migration.sourceEnv}
            disabled={!committed}
            onClick={() => setOpenStep('volumes')}
          >
            {t('finish.volumes.action')}
          </Button>
        </StepRow>
        <StepRow
          title={t('finish.retire.title')}
          description={t('finish.retire.description', { source, target })}
          done={false}
          doneLabel=""
        >
          <Button
            size="sm"
            variant="destructive"
            permission={PERM.ENVIRONMENTS_MANAGE}
            disabled={!committed || stuckItems(migration).length > 0}
            onClick={() => setOpenStep('retire')}
          >
            {t('finish.retire.action', { source })}
          </Button>
        </StepRow>
      </ol>
      <CommitContainersDialog migration={migration} open={openStep === 'containers'} onOpenChange={closeStep} />
      <CommitVolumesDialog migration={migration} open={openStep === 'volumes'} onOpenChange={closeStep} />
      <RetireDialog migration={migration} open={openStep === 'retire'} onOpenChange={closeStep} onSuccess={onRetired} />
    </section>
  );
}
