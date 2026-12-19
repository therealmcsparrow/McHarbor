// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { Card } from '@resources/components/ui/Card';
import { useEnvironmentList } from '@resources/hooks/useEnvironmentList';
import { PageBody } from '@resources/layout/PageBody';
import { FinishView } from '../components/FinishView';
import { PlanView } from '../components/PlanView';
import { RunView } from '../components/RunView';
import { TargetStep } from '../components/TargetStep';
import {
  useMigration,
  useMigrationEvents,
  useMigrations,
  usePlanMigration,
  type Migration,
  type PlanInput,
} from '../hooks/useEnvMigrate';

type Step = 'target' | 'plan' | 'run' | 'finish';
const STEPS: readonly Step[] = ['target', 'plan', 'run', 'finish'];

function stepOf(m: Migration | undefined): Step {
  if (!m) return 'target';
  if (m.status === 'planned') return 'plan';
  if (m.status === 'done' || m.status === 'failed') return 'finish';
  return 'run';
}

function MigrationHistory({ envId, current }: { envId: string; current: string }) {
  const { t } = useTranslation('envmigrate');
  const list = useMigrations(envId);
  const rows = (list.data ?? []).filter((m) => m.id !== current);
  return (
    <section className="space-y-2">
      <h2 className="text-lg font-semibold text-foreground">{t('history.title')}</h2>
      {list.isError && <Alert variant="destructive" description={list.error.message} />}
      {rows.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('history.empty')}</p>
      ) : (
        <ul className="divide-y divide-border rounded-lg border border-border">
          {rows.map((m) => (
            <li key={m.id} className="flex flex-wrap items-center gap-3 px-3 py-2 text-sm">
              <span className="text-foreground">
                {m.plan.sourceName} → {m.plan.targetName}
              </span>
              <Badge variant="secondary">{t(`run.status.${m.status}`)}</Badge>
              <span className="text-xs text-muted-foreground">{m.createdAt}</span>
              <div className="flex-1" />
              <Link className="text-primary underline-offset-2 hover:underline" to={`?m=${encodeURIComponent(m.id)}`}>
                {t('history.open')}
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/** An environment's "Move to another host" page: target, plan, run and finish in four steps. */
export default function MigratePage() {
  const { t } = useTranslation('envmigrate');
  const { id: sourceEnv = '' } = useParams();
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const migrationId = params.get('m') ?? '';
  const migration = useMigration(migrationId);
  const envs = useEnvironmentList();
  const plan = usePlanMigration();
  const m = migration.data;
  const step = stepOf(m);
  useMigrationEvents(migrationId, m?.status === 'running');

  const sourceName = envs.data?.find((e) => e.id === sourceEnv)?.name ?? sourceEnv;
  const onPlan = (input: PlanInput) => plan.mutate(input, { onSuccess: (created) => setParams({ m: created.id }) });

  return (
    <PageBody className="space-y-6 p-6">
      <header className="space-y-1">
        <h1 className="text-2xl font-semibold text-foreground">{t('title')}</h1>
        <p className="max-w-3xl text-sm text-muted-foreground">{t('description', { name: sourceName })}</p>
      </header>

      <Card className="space-y-4 p-4">
        <ol className="flex flex-wrap gap-4 text-xs text-muted-foreground" aria-label={t('title')}>
          {STEPS.map((s, i) => (
            <li
              key={s}
              aria-current={s === step ? 'step' : undefined}
              className={s === step ? 'font-semibold text-foreground' : undefined}
            >
              {i + 1}. {t(`steps.${s}`)}
            </li>
          ))}
        </ol>
        {migration.isError && <Alert variant="destructive" description={migration.error.message} />}
        {!migrationId && (
          <TargetStep sourceEnv={sourceEnv} pending={plan.isPending} error={plan.error?.message} onPlan={onPlan} />
        )}
        {m && step === 'plan' && (
          <>
            {plan.isError && <Alert variant="destructive" description={plan.error.message} />}
            <PlanView migration={m} replanning={plan.isPending} onReplan={onPlan} />
          </>
        )}
        {m && (step === 'run' || step === 'finish') && <RunView migration={m} />}
        {m && step === 'finish' && (
          <FinishView
            migration={m}
            onRetired={() => void navigate(`/environments/${encodeURIComponent(m.targetEnv)}`)}
          />
        )}
      </Card>

      <MigrationHistory envId={sourceEnv} current={migrationId} />
    </PageBody>
  );
}
