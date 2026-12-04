// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import type { ScanGate } from '../hooks/useUpdates';

/** Must match MaxImageAgeHours in modules/updates/container_gates.go. */
export const MAX_IMAGE_AGE_HOURS = 720;

export type PolicySafety = { minImageAgeHours: number; scanGate: ScanGate };

type Props = {
  value: PolicySafety;
  onChange: (value: PolicySafety) => void;
};

function clampHours(raw: number): number {
  const n = Math.floor(raw);
  if (!Number.isFinite(n) || n < 0) return 0;
  return Math.min(n, MAX_IMAGE_AGE_HOURS);
}

const SCAN_GATES: readonly ScanGate[] = ['off', 'no_new_critical', 'no_new_high'];

function toScanGate(v: string): ScanGate {
  return SCAN_GATES.find((g) => g === v) ?? 'off';
}

export function PolicySafetyFields({ value, onChange }: Props) {
  const { t } = useTranslation('settings');
  const gateOptions = [
    { value: 'off', label: t('updates.safety.gateOff') },
    { value: 'no_new_critical', label: t('updates.safety.gateNoNewCritical') },
    { value: 'no_new_high', label: t('updates.safety.gateNoNewHigh') },
  ];

  return (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
      <div>
        <Label htmlFor="policy-min-age" className="mb-1.5">
          {t('updates.safety.minAgeLabel')}
        </Label>
        <NumberInput
          id="policy-min-age"
          min={0}
          max={MAX_IMAGE_AGE_HOURS}
          value={value.minImageAgeHours}
          onChange={(n) => onChange({ ...value, minImageAgeHours: clampHours(n) })}
        />
        <p className="mt-1 text-xs text-muted-foreground">{t('updates.safety.minAgeHint')}</p>
      </div>
      <div>
        <Label className="mb-1.5">{t('updates.safety.gateLabel')}</Label>
        <Select
          value={value.scanGate}
          onChange={(v) => onChange({ ...value, scanGate: toScanGate(v) })}
          options={gateOptions}
          className="w-full"
          ariaLabel={t('updates.safety.gateLabel')}
        />
        <p className="mt-1 text-xs text-muted-foreground">{t('updates.safety.gateHint')}</p>
      </div>
    </div>
  );
}
