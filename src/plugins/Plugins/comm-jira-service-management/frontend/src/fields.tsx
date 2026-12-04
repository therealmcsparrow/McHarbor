// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ChangeEvent } from 'react';
import { Field } from '@resources/components/ui/Form';
import { Input } from '@resources/components/ui/Input';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Switch } from '@resources/components/ui/Switch';
import type { Translate } from './useJsmValidation';

export type FieldKind = 'string' | 'secret' | 'int' | 'bool';

export type FieldDecl = {
  key: string;
  kind: FieldKind;
  defaultValue?: string;
  placeholder?: string;
  max?: number;
  wide?: boolean;
  required?: boolean;
};

type Props = {
  field: FieldDecl;
  value: string;
  label: string;
  description?: string;
  error?: string;
  required?: boolean;
  onChange: (next: string) => void;
};

export function JsmField({ field, value, label, description, error, required, onChange }: Props) {
  const id = `comm-jira-service-management-${field.key}`;
  if (field.kind === 'bool') {
    return (
      <Field id={id} label={label} description={description}>
        <Switch id={id} checked={value === 'true'} onCheckedChange={(on) => onChange(on ? 'true' : 'false')} />
      </Field>
    );
  }
  return (
    <div className={field.wide ? 'sm:col-span-2' : undefined}>
      <Field id={id} label={label} required={required} description={description} error={error}>
        {field.kind === 'int' ? (
          <NumberInput
            id={id}
            nullable
            value={value.trim() === '' ? null : Number(value)}
            min={0}
            max={field.max}
            onChange={(next) => onChange(next === null ? '' : String(next))}
          />
        ) : (
          <Input
            id={id}
            type={field.kind === 'secret' ? 'password' : 'text'}
            value={value}
            placeholder={field.placeholder}
            autoComplete="off"
            spellCheck={false}
            onChange={(e: ChangeEvent<HTMLInputElement>) => onChange(e.target.value)}
          />
        )}
      </Field>
    </div>
  );
}

export type { Translate };
