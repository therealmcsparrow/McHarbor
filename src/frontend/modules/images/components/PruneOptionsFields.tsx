// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Switch } from '@resources/components/ui/Switch';
import { parseKeepLabels, type PruneOptions } from '@resources/hooks/useImageCleanup';

export type PruneFieldValues = {
  olderThanDays: number;
  keepLabelsText: string;
  danglingOnly: boolean;
};

/** The manual prune starts at any age, which is what "remove all unused" always meant; a schedule starts at 14 days. */
export const DEFAULT_PRUNE_FIELDS: PruneFieldValues = {
  olderThanDays: 0,
  keepLabelsText: '',
  danglingOnly: false,
};

export function toPruneOptions(fields: PruneFieldValues): PruneOptions {
  return {
    olderThanDays: fields.olderThanDays,
    keepLabels: parseKeepLabels(fields.keepLabelsText),
    danglingOnly: fields.danglingOnly,
  };
}

type PruneOptionsFieldsProps = {
  value: PruneFieldValues;
  onChange: (patch: Partial<PruneFieldValues>) => void;
};

/** The filters a manual prune and a scheduled cleanup share. */
export function PruneOptionsFields({ value, onChange }: PruneOptionsFieldsProps) {
  const { t } = useTranslation('images');
  const id = useId();
  return (
    <div className="space-y-3">
      <div>
        <Label htmlFor={`${id}-days`} className="mb-1 text-xs text-muted-foreground">
          {t('cleanup.olderThanDays')}
        </Label>
        <NumberInput
          id={`${id}-days`}
          value={value.olderThanDays}
          onChange={(olderThanDays) => onChange({ olderThanDays })}
          min={0}
          max={3650}
          size="sm"
        />
        <p className="mt-1 text-xs text-muted-foreground">{t('cleanup.olderThanHint')}</p>
      </div>
      <div>
        <Label htmlFor={`${id}-labels`} className="mb-1 text-xs text-muted-foreground">
          {t('cleanup.keepLabels')}
        </Label>
        <Input
          id={`${id}-labels`}
          value={value.keepLabelsText}
          onChange={(input) => onChange({ keepLabelsText: input.target.value })}
          placeholder={t('cleanup.keepLabelsPlaceholder')}
        />
        <p className="mt-1 text-xs text-muted-foreground">{t('cleanup.keepLabelsHint')}</p>
      </div>
      <div className="flex items-start justify-between gap-3 rounded-lg border border-border bg-background p-3">
        <div>
          <Label htmlFor={`${id}-dangling`}>{t('cleanup.danglingOnly')}</Label>
          <p className="text-xs text-muted-foreground">{t('cleanup.danglingOnlyHint')}</p>
        </div>
        <Switch
          id={`${id}-dangling`}
          checked={value.danglingOnly}
          onCheckedChange={(danglingOnly) => onChange({ danglingOnly })}
        />
      </div>
    </div>
  );
}
