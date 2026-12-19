// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Select } from '@resources/components/ui/Select';
import { DUE_FILTERS, type DueFilter } from '../lifecycle';

const ANY_TAG = '__any__';

type VaultFilterControlsProps = {
  due: DueFilter;
  onDueChange: (due: DueFilter) => void;
  tag: string;
  onTagChange: (tag: string) => void;
  tags: string[];
};

/** The due and tag filters in the vault toolbar. */
export function VaultFilterControls({ due, onDueChange, tag, onTagChange, tags }: VaultFilterControlsProps) {
  const { t } = useTranslation('secrets');
  return (
    <>
      <Select
        value={due}
        searchable={false}
        ariaLabel={t('lifecycle.filter.due')}
        className="w-44"
        onChange={(next) => onDueChange(DUE_FILTERS.find((d) => d === next) ?? 'all')}
        options={DUE_FILTERS.map((d) => ({ value: d, label: t(`lifecycle.filter.${d}`) }))}
      />
      {tags.length > 0 && (
        <Select
          value={tag || ANY_TAG}
          ariaLabel={t('lifecycle.filter.tag')}
          className="w-40"
          onChange={(next) => onTagChange(next === ANY_TAG ? '' : next)}
          options={[
            { value: ANY_TAG, label: t('lifecycle.filter.anyTag') },
            ...tags.map((x) => ({ value: x, label: x })),
          ]}
        />
      )}
    </>
  );
}
