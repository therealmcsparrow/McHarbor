// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ChangeEvent } from 'react';
import { Alert } from '@resources/components/ui/Alert';
import { Field } from '@resources/components/ui/Form';
import { Input } from '@resources/components/ui/Input';
import { Grid, Stack } from '@resources/components/ui/Layout';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Select } from '@resources/components/ui/Select';
import { Switch } from '@resources/components/ui/Switch';
import { Heading } from '@resources/components/ui/Typography';
import { FIELDS, type FieldDecl } from './fields';
import { useFreshserviceValidation, type Mode, type Translate } from './useFreshserviceValidation';

type Props = {
  value: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  onError?: (field: string, msg: string | null) => void;
  mode?: Mode;
  t: Translate;
};

export function ConfigForm({ value, onChange, onError, mode = 'create', t }: Props) {
  const errors = useFreshserviceValidation(value, mode, t, onError);
  const read = (f: FieldDecl) => value[f.key] ?? f.defaultValue ?? '';
  const set = (key: string, v: string) => onChange({ ...value, [key]: v });

  const control = (f: FieldDecl, id: string) => {
    const current = read(f);
    if (f.kind === 'bool') {
      return <Switch id={id} checked={current === 'true'} onCheckedChange={(on) => set(f.key, on ? 'true' : 'false')} />;
    }
    if (f.kind === 'select') {
      return (
        <Select
          value={current}
          ariaLabel={t(f.label)}
          onChange={(next) => set(f.key, next)}
          options={[
            { value: 'tag', label: t('form.correlationTag') },
            { value: 'custom_field', label: t('form.correlationCustomField') },
          ]}
        />
      );
    }
    if (f.kind === 'int') {
      return (
        <NumberInput
          id={id}
          nullable
          value={current.trim() === '' ? null : Number(current)}
          min={0}
          max={f.max}
          onChange={(next) => set(f.key, next === null ? '' : String(next))}
        />
      );
    }
    if (f.kind === 'secret') {
      return (
        <PasswordInput
          id={id}
          value={current}
          autoComplete="off"
          onChange={(e: ChangeEvent<HTMLInputElement>) => set(f.key, e.target.value)}
        />
      );
    }
    return (
      <Input
        id={id}
        value={current}
        placeholder={f.placeholder}
        autoComplete="off"
        spellCheck={false}
        className={f.kind === 'json' ? 'font-mono' : undefined}
        onChange={(e: ChangeEvent<HTMLInputElement>) => set(f.key, e.target.value)}
      />
    );
  };

  return (
    <Stack gap={4}>
      <Stack gap={2}>
        <Heading as="h3" size="base" weight="semibold">
          {t('form.title')}
        </Heading>
        <Alert>{t('form.intro')}</Alert>
      </Stack>
      <Grid columns="grid-cols-1 sm:grid-cols-2" gap={4}>
        {FIELDS.filter((f) => !f.onlyWhen || (value[f.onlyWhen.key] ?? '') === f.onlyWhen.equals).map((f) => {
          const id = `comm-freshservice-${f.key}`;
          const secretKeep = f.kind === 'secret' && mode === 'edit';
          const description = secretKeep ? t('form.secretKeep') : f.help ? t(f.help) : undefined;
          return (
            <div key={f.key} className={f.wide ? 'sm:col-span-2' : undefined}>
              <Field
                id={id}
                label={t(f.label)}
                required={f.required && !secretKeep}
                description={description}
                error={errors[f.key]}
              >
                {control(f, id)}
              </Field>
            </div>
          );
        })}
      </Grid>
    </Stack>
  );
}
