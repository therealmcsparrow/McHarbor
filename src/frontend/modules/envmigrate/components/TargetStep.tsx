// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import { useEnvironmentList } from '@resources/hooks/useEnvironmentList';
import { PERM } from '@core/auth/permissionKeys';
import type { MigrationMode, PlanInput } from '../hooks/useEnvMigrate';

type Props = {
  sourceEnv: string;
  pending: boolean;
  error?: string;
  onPlan: (input: PlanInput) => void;
};

/** TargetStep picks the new host and the run options, then asks for the dry-run plan. */
export function TargetStep({ sourceEnv, pending, error, onPlan }: Props) {
  const { t } = useTranslation('envmigrate');
  const envs = useEnvironmentList();
  const [target, setTarget] = useState('');
  const [mode, setMode] = useState<MigrationMode>('per_stack');
  const [autoRollback, setAutoRollback] = useState(true);
  const [deepVerify, setDeepVerify] = useState(false);

  const options = (envs.data ?? []).filter((e) => e.id !== sourceEnv).map((e) => ({ value: e.id, label: e.name }));

  return (
    <div className="space-y-4">
      <div className="space-y-1.5">
        <Label>{t('target.label')}</Label>
        <Select
          value={target}
          onChange={setTarget}
          options={options}
          placeholder={t('target.placeholder')}
          ariaLabel={t('target.label')}
        />
        <Link className="text-xs text-primary underline-offset-2 hover:underline" to="/environments">
          {t('target.addEnvironment')}
        </Link>
      </div>
      <fieldset className="space-y-2">
        <legend className="text-sm font-medium text-foreground">{t('target.mode')}</legend>
        <Select
          value={mode}
          onChange={(v) => setMode(v as MigrationMode)}
          ariaLabel={t('target.mode')}
          options={(['per_stack', 'window'] as const).map((m) => ({
            value: m,
            label: t(`target.modes.${m}`),
            description: t(`target.modeHints.${m}`),
          }))}
        />
      </fieldset>
      <div className="flex items-center gap-2">
        <Checkbox id="em-auto-rollback" checked={autoRollback} onCheckedChange={(v) => setAutoRollback(v === true)} />
        <Label htmlFor="em-auto-rollback">{t('target.autoRollback')}</Label>
      </div>
      <div className="flex items-center gap-2">
        <Checkbox id="em-deep" checked={deepVerify} onCheckedChange={(v) => setDeepVerify(v === true)} />
        <Label htmlFor="em-deep">{t('target.deepVerify')}</Label>
      </div>
      {error && <Alert variant="destructive" description={error} />}
      <Button
        permission={PERM.ENVIRONMENTS_MIGRATE}
        permissionEnvironmentId={sourceEnv}
        disabled={target === '' || pending}
        onClick={() => onPlan({ sourceEnv, targetEnv: target, mode, folders: [], autoRollback, deepVerify })}
      >
        {pending ? t('target.planning') : t('target.plan')}
      </Button>
    </div>
  );
}
