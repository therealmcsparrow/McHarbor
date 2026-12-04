// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { Alert } from '@resources/components/ui/Alert';
import { Grid, Stack } from '@resources/components/ui/Layout';
import { Select } from '@resources/components/ui/Select';
import { Field } from '@resources/components/ui/Form';
import { JsmField, type FieldDecl } from './fields';
import { ALERTS, AUTH, COMMON, EMAIL, REQUEST, TAIL } from './fieldDecls';
import { useJsmValidation, type Mode, type Translate } from './useJsmValidation';

export type { Translate };

type Props = {
  value: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  onError?: (field: string, msg: string | null) => void;
  mode?: Mode;
  t: Translate;
};

export function ConfigForm({ value, onChange, onError, mode = 'create', t }: Props) {
  const errors = useJsmValidation(value, mode, t, onError);
  const deployment = value.deployment || 'cloud';
  const jsmMode = value.mode || 'request';
  const set = (key: string, v: string) => onChange({ ...value, [key]: v });

  const render = (f: FieldDecl) => {
    const secretKeep = f.kind === 'secret' && mode === 'edit';
    const label = f.key === 'api_token' ? t(deployment === 'cloud' ? 'config.api_token.labelCloud' : 'config.api_token.labelDc') : t(`config.${f.key}.label`);
    return (
      <JsmField
        key={f.key}
        field={f}
        value={value[f.key] ?? f.defaultValue ?? ''}
        label={label}
        description={secretKeep ? t('form.secretKeep') : t(`config.${f.key}.help`)}
        error={errors[f.key]}
        required={f.required && !secretKeep}
        onChange={(v) => set(f.key, v)}
      />
    );
  };

  return (
    <Stack gap={4}>
      <Alert>{t('form.intro')}</Alert>
      <Grid columns="grid-cols-1 sm:grid-cols-2" gap={4}>
        {COMMON.map(render)}
        <Field id="comm-jira-service-management-deployment" label={t('config.deployment.label')} description={t('config.deployment.help')}>
          <Select
            value={deployment}
            onChange={(v) => set('deployment', v)}
            options={[
              { value: 'cloud', label: t('config.deployment.cloud') },
              { value: 'datacenter', label: t('config.deployment.datacenter') },
            ]}
          />
        </Field>
        <Field id="comm-jira-service-management-mode" label={t('config.mode.label')} description={t('config.mode.help')} error={errors.mode}>
          <Select
            value={jsmMode}
            onChange={(v) => set('mode', v)}
            options={[
              { value: 'request', label: t('config.mode.request') },
              { value: 'alerts', label: t('config.mode.alerts') },
            ]}
          />
        </Field>
        {deployment === 'cloud' ? render(EMAIL) : null}
        {AUTH.map(render)}
        {(jsmMode === 'alerts' ? ALERTS : REQUEST).map(render)}
        {TAIL.map(render)}
      </Grid>
    </Stack>
  );
}
