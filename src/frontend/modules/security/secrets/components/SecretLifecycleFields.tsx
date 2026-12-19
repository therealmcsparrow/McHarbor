// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Select } from '@resources/components/ui/Select';
import { ROTATE_EVERY_PRESETS, invalidTags, type LifecycleDraft } from '../lifecycle';

const CUSTOM = 'custom';

type SecretLifecycleFieldsProps = {
  value: LifecycleDraft;
  onChange: (next: LifecycleDraft) => void;
};

export function SecretLifecycleFields({ value, onChange }: SecretLifecycleFieldsProps) {
  const { t } = useTranslation('secrets');
  const preset = ROTATE_EVERY_PRESETS.includes(value.rotateEveryDays as (typeof ROTATE_EVERY_PRESETS)[number]);
  const selected = value.rotateEveryDays === 0 ? '0' : preset ? String(value.rotateEveryDays) : CUSTOM;
  const bad = invalidTags(value);

  return (
    <div className="grid gap-3 sm:grid-cols-2">
      <FormField label={t('lifecycle.expiresAt')} description={t('lifecycle.expiresAtHint')}>
        <Input
          type="date"
          value={value.expiresAt}
          onChange={(evt) => onChange({ ...value, expiresAt: evt.target.value })}
          aria-label={t('lifecycle.expiresAt')}
        />
      </FormField>
      <FormField label={t('lifecycle.rotateEvery')} description={t('lifecycle.rotateEveryHint')}>
        <div className="flex gap-2">
          <Select
            value={selected}
            ariaLabel={t('lifecycle.rotateEvery')}
            searchable={false}
            onChange={(next) =>
              onChange({ ...value, rotateEveryDays: next === CUSTOM ? value.rotateEveryDays || 60 : Number(next) })
            }
            options={[
              { value: '0', label: t('lifecycle.never') },
              ...ROTATE_EVERY_PRESETS.map((days) => ({
                value: String(days),
                label: t('lifecycle.days', { count: days }),
              })),
              { value: CUSTOM, label: t('lifecycle.custom') },
            ]}
          />
          {selected === CUSTOM && (
            <NumberInput
              value={value.rotateEveryDays}
              min={1}
              max={3650}
              onChange={(days) => onChange({ ...value, rotateEveryDays: days })}
              aria-label={t('lifecycle.customDays')}
            />
          )}
        </div>
      </FormField>
      <FormField
        className="sm:col-span-2"
        label={t('lifecycle.tags')}
        description={bad.length > 0 ? t('lifecycle.tagsInvalid', { tags: bad.join(', ') }) : t('lifecycle.tagsHint')}
      >
        <Input
          value={value.tagsText}
          onChange={(evt) => onChange({ ...value, tagsText: evt.target.value })}
          placeholder={t('lifecycle.tagsPlaceholder')}
          aria-label={t('lifecycle.tags')}
          aria-invalid={bad.length > 0 || undefined}
        />
      </FormField>
    </div>
  );
}
