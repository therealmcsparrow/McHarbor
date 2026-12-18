// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useRef } from 'react';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';

type Props = {
  value: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  onError?: (field: string, msg: string | null) => void;
  t?: (key: string, vars?: Record<string, unknown>) => string;
};

const FIELDS = ['site_url', 'project_id', 'environment', 'secret_path'] as const;
const REQUIRED = ['project_id', 'environment'] as const;
const ON = 'true';
const OFF = 'false';
const TRANSPORT_KEYS = ['allow_insecure_http', 'allow_loopback'] as const;
const TRANSPORT_LABELS = {
  allow_insecure_http: 'transport.allowInsecureHttp',
  allow_loopback: 'transport.allowLoopback',
} as const;

/**
 * The non-secret half of an Infisical source. The machine identity's client id and secret live
 * in the vault secret the host's dialog picks, as {"client_id": "...", "client_secret": "..."}.
 * Plain HTTP and the McHarbor host itself are refused unless the operator allows them here.
 */
export function ConfigForm({ value, onChange, onError, t: hostT }: Props) {
  const t = (key: string) => hostT?.(key) ?? key;
  const latest = useRef({ onError, t });
  useEffect(() => {
    latest.current = { onError, t };
  });
  useEffect(() => {
    const { onError: report, t: translate } = latest.current;
    for (const key of REQUIRED) {
      report?.(key, (value[key] ?? '').trim() ? null : translate('errors.required'));
    }
  }, [value]);

  const set = (key: string, next: string) => onChange({ ...value, [key]: next });
  const switchOptions = [
    { value: OFF, label: t('transport.off') },
    { value: ON, label: t('transport.on') },
  ];

  return (
    <div className="space-y-3">
      {FIELDS.map((key) => (
        <div key={key}>
          <Label htmlFor={`secrets-infisical-${key}`} className="mb-1">
            {t(`fields.${key}`)}
          </Label>
          <Input
            id={`secrets-infisical-${key}`}
            value={value[key] ?? ''}
            placeholder={t(`placeholders.${key}`)}
            onChange={(e) => set(key, e.target.value)}
          />
          <p className="mt-1 text-xs text-muted-foreground">{t(`help.${key}`)}</p>
        </div>
      ))}
      {TRANSPORT_KEYS.map((key) => (
        <div key={key}>
          <Label className="mb-1">{t(TRANSPORT_LABELS[key])}</Label>
          <Select
            value={value[key] === ON ? ON : OFF}
            onChange={(v) => set(key, v)}
            options={switchOptions}
            ariaLabel={t(TRANSPORT_LABELS[key])}
          />
        </div>
      ))}
      <p className="text-xs text-muted-foreground">{t('transport.loopbackHelp')}</p>
      {value.allow_insecure_http === ON && (
        <p role="alert" className="text-xs text-destructive">
          {t('transport.insecureWarning')}
        </p>
      )}
      <p className="text-xs text-muted-foreground">{t('help.credentials')}</p>
    </div>
  );
}
