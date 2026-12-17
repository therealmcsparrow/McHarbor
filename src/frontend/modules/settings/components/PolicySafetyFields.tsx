// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import { Switch } from '@resources/components/ui/Switch';
import type { ScanGate } from '../hooks/useUpdates';

/** Must match MaxImageAgeHours in modules/updates/container_gates.go. */
export const MAX_IMAGE_AGE_HOURS = 720;

/** Must match the health-wait bounds and defaults in modules/updates/container_gates.go. */
export const HEALTH_TIMEOUT_SECONDS = { min: 10, max: 900, default: 120 } as const;
export const SETTLE_SECONDS = { min: 1, max: 600, default: 30 } as const;

export type PolicySafety = {
  minImageAgeHours: number;
  scanGate: ScanGate;
  rollbackOnUnhealthy: boolean;
  healthTimeoutSeconds: number;
  settleSeconds: number;
};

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

// The server refuses a settle time longer than the health wait, so a shorter wait pulls
// the settle time down with it rather than leaving the form unsavable.
function withTimeout(value: PolicySafety, healthTimeoutSeconds: number): PolicySafety {
  return { ...value, healthTimeoutSeconds, settleSeconds: Math.min(value.settleSeconds, healthTimeoutSeconds) };
}

export function PolicySafetyFields({ value, onChange }: Props) {
  const { t } = useTranslation('settings');
  const gateOptions = [
    { value: 'off', label: t('updates.safety.gateOff') },
    { value: 'no_new_critical', label: t('updates.safety.gateNoNewCritical') },
    { value: 'no_new_high', label: t('updates.safety.gateNoNewHigh') },
  ];
  const waitsLocked = !value.rollbackOnUnhealthy;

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
      <div className="sm:col-span-2">
        <div className="flex items-center gap-3">
          <Switch
            id="policy-rollback"
            checked={value.rollbackOnUnhealthy}
            onCheckedChange={(rollbackOnUnhealthy) => onChange({ ...value, rollbackOnUnhealthy })}
          />
          <Label htmlFor="policy-rollback">{t('updates.safety.rollbackLabel')}</Label>
        </div>
        <p className="mt-1 text-xs text-muted-foreground">{t('updates.safety.rollbackHint')}</p>
      </div>
      <div>
        <Label htmlFor="policy-health-timeout" className="mb-1.5">
          {t('updates.safety.healthTimeoutLabel')}
        </Label>
        <NumberInput
          id="policy-health-timeout"
          min={HEALTH_TIMEOUT_SECONDS.min}
          max={HEALTH_TIMEOUT_SECONDS.max}
          disabled={waitsLocked}
          value={value.healthTimeoutSeconds}
          onChange={(n) => onChange(withTimeout(value, Math.floor(n)))}
        />
        <p className="mt-1 text-xs text-muted-foreground">{t('updates.safety.healthTimeoutHint')}</p>
      </div>
      <div>
        <Label htmlFor="policy-settle" className="mb-1.5">
          {t('updates.safety.settleLabel')}
        </Label>
        <NumberInput
          id="policy-settle"
          min={SETTLE_SECONDS.min}
          max={Math.min(SETTLE_SECONDS.max, value.healthTimeoutSeconds)}
          disabled={waitsLocked}
          value={value.settleSeconds}
          onChange={(n) => onChange({ ...value, settleSeconds: Math.floor(n) })}
        />
        <p className="mt-1 text-xs text-muted-foreground">{t('updates.safety.settleHint')}</p>
      </div>
    </div>
  );
}
