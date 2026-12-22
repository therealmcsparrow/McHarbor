// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Label } from '@resources/components/ui/Label';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Select } from '@resources/components/ui/Select';
import { MAX_SHARES, MIN_SHARES, type SealMode, type SealOpeners } from '../hooks/useSeal';
import { emptyNewPassphrase, newPassphraseValid, NewPassphraseFields, type NewPassphraseState } from './SealFields';

export type OpenerState = { mode: SealMode; passphrase: NewPassphraseState; threshold: number; count: number };

export const emptyOpeners: OpenerState = { mode: 'passphrase', passphrase: emptyNewPassphrase, threshold: 2, count: 3 };

export function openersValid(o: OpenerState): boolean {
  if (o.mode === 'passphrase') return newPassphraseValid(o.passphrase);
  return o.threshold >= MIN_SHARES && o.threshold <= o.count && o.count <= MAX_SHARES;
}

export function openersOf(o: OpenerState): SealOpeners {
  return o.mode === 'passphrase'
    ? { passphrase: o.passphrase.first }
    : { mode: 'shamir', shareThreshold: o.threshold, shareCount: o.count };
}

/** Chooses what people open the seal with: one passphrase, or a number of key shares. */
export function OpenerFields({ value, onChange }: { value: OpenerState; onChange: (next: OpenerState) => void }) {
  const { t } = useTranslation('unseal');
  const countId = useId();
  const thresholdId = useId();
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-1.5">
        <Label>{t('fields.openWith')}</Label>
        <Select
          value={value.mode}
          onChange={(mode) => onChange({ ...value, mode: mode as SealMode })}
          options={[
            { value: 'passphrase', label: t('fields.onePassphrase') },
            { value: 'shamir', label: t('fields.keyShares') },
          ]}
          ariaLabel={t('fields.openWith')}
        />
      </div>
      {value.mode === 'passphrase' ? (
        <NewPassphraseFields value={value.passphrase} onChange={(passphrase) => onChange({ ...value, passphrase })} />
      ) : (
        <>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor={countId}>{t('fields.shareCount')}</Label>
              <NumberInput
                id={countId}
                min={MIN_SHARES}
                max={MAX_SHARES}
                value={value.count}
                onChange={(count) => onChange({ ...value, count, threshold: Math.min(value.threshold, count) })}
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor={thresholdId}>{t('fields.shareThreshold')}</Label>
              <NumberInput
                id={thresholdId}
                min={MIN_SHARES}
                max={value.count}
                value={value.threshold}
                onChange={(threshold) => onChange({ ...value, threshold })}
              />
            </div>
          </div>
          <p className="text-xs text-muted-foreground">
            {t('fields.shareHint', { spare: value.count - value.threshold })}
          </p>
        </>
      )}
    </div>
  );
}
