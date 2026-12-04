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
import { useOpenTextValidation, type Mode, type Translate } from './useOpenTextValidation';

type Props = {
  value: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  onError?: (field: string, msg: string | null) => void;
  mode?: Mode;
  t: Translate;
};

export function ConfigForm({ value, onChange, onError, mode = 'create', t }: Props) {
  const errors = useOpenTextValidation(value, mode, t, onError);

  return (
    <Stack gap={4}>
      <Stack gap={2}>
        <Heading as="h3" size="base" weight="semibold">
          {t('form.title')}
        </Heading>
        <Alert>{t('form.intro')}</Alert>
      </Stack>
      <Grid columns="grid-cols-1 sm:grid-cols-2" gap={4}>
        {FIELDS.map((field) => {
          const keepSecret = field.kind === 'secret' && mode === 'edit';
          return (
            <div key={field.key} className={field.wide ? 'sm:col-span-2' : undefined}>
              <Field
                id={`comm-opentext-sm-${field.key}`}
                label={t(field.label)}
                required={field.required && !keepSecret}
                description={keepSecret ? t('form.secretKeep') : field.help ? t(field.help) : undefined}
                error={errors[field.key]}
              >
                <Control field={field} value={value} onChange={onChange} t={t} />
              </Field>
            </div>
          );
        })}
      </Grid>
    </Stack>
  );
}

type ControlProps = {
  field: FieldDecl;
  value: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  t: Translate;
};

function Control({ field, value, onChange, t }: ControlProps) {
  const id = `comm-opentext-sm-${field.key}`;
  const current = value[field.key] ?? field.defaultValue ?? '';
  const set = (next: string) => onChange({ ...value, [field.key]: next });
  const text = (e: ChangeEvent<HTMLInputElement>) => set(e.target.value);

  switch (field.kind) {
    case 'bool':
      return <Switch id={id} checked={current === 'true'} onCheckedChange={(on) => set(on ? 'true' : 'false')} />;
    case 'select':
      return (
        <Select
          value={current.toLowerCase() === 'close' ? 'Close' : 'Review'}
          ariaLabel={t(field.label)}
          onChange={set}
          options={[
            { value: 'Review', label: t('form.phaseReview') },
            { value: 'Close', label: t('form.phaseClose') },
          ]}
        />
      );
    case 'int':
      return (
        <NumberInput
          id={id}
          nullable
          value={current.trim() === '' ? null : Number(current)}
          min={field.min ?? 0}
          max={field.max}
          onChange={(next) => set(next === null ? '' : String(next))}
        />
      );
    case 'secret':
      return <PasswordInput id={id} value={current} autoComplete="off" onChange={text} />;
    default:
      return (
        <Input
          id={id}
          value={current}
          placeholder={field.placeholder}
          autoComplete="off"
          spellCheck={false}
          className={field.kind === 'json' ? 'font-mono' : undefined}
          onChange={text}
        />
      );
  }
}
