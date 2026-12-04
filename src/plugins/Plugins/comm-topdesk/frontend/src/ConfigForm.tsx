// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ChangeEvent } from 'react';
import { Field } from '@resources/components/ui/Form';
import { Input } from '@resources/components/ui/Input';
import { Grid, Stack } from '@resources/components/ui/Layout';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Switch } from '@resources/components/ui/Switch';
import { Heading } from '@resources/components/ui/Typography';
import { SECTIONS, type FieldDecl } from './fields';
import { useTopdeskValidation, type Mode, type Translate } from './useTopdeskValidation';

type Props = {
  value: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  onError?: (field: string, msg: string | null) => void;
  mode?: Mode;
  t: Translate;
};

export function ConfigForm({ value, onChange, onError, mode = 'create', t }: Props) {
  const errors = useTopdeskValidation(value, mode, t, onError);
  const read = (f: FieldDecl) => value[f.key] ?? f.defaultValue ?? '';
  const set = (key: string, v: string) => onChange({ ...value, [key]: v });

  const control = (f: FieldDecl, id: string) => {
    const current = read(f);
    switch (f.kind) {
      case 'bool':
        return <Switch id={id} checked={current === 'true'} onCheckedChange={(on) => set(f.key, on ? 'true' : 'false')} />;
      case 'int':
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
      case 'secret':
        return (
          <PasswordInput
            id={id}
            value={current}
            autoComplete="off"
            onChange={(e: ChangeEvent<HTMLInputElement>) => set(f.key, e.target.value)}
          />
        );
      default:
        return (
          <Input
            id={id}
            value={current}
            placeholder={f.placeholderKey ? t(f.placeholderKey) : f.placeholder}
            autoComplete="off"
            spellCheck={false}
            className={f.kind === 'json' ? 'font-mono' : undefined}
            onChange={(e: ChangeEvent<HTMLInputElement>) => set(f.key, e.target.value)}
          />
        );
    }
  };

  return (
    <Stack gap={5}>
      {SECTIONS.map((section) => (
        <Stack key={section.id} gap={3}>
          <Heading as="h3" size="base" weight="semibold">
            {t(`form.sections.${section.id}`)}
          </Heading>
          <Grid columns="grid-cols-1 sm:grid-cols-2" gap={4}>
            {section.fields.map((f) => {
              const id = `comm-topdesk-${f.key}`;
              const secretKeep = f.kind === 'secret' && mode === 'edit';
              const description = secretKeep ? t('form.secretKeep') : f.help ? t(`config.${f.key}.help`) : undefined;
              return (
                <div key={f.key} className={f.wide ? 'sm:col-span-2' : undefined}>
                  <Field
                    id={id}
                    label={t(`config.${f.key}.label`)}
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
      ))}
    </Stack>
  );
}
