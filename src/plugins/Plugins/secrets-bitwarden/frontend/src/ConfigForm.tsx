// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';

type Props = {
  value: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  t?: (key: string, vars?: Record<string, unknown>) => string;
};

const REGIONS = ['us', 'eu', 'custom'] as const;
const CUSTOM_FIELDS = ['api_url', 'identity_url'] as const;
const ON = 'true';
const OFF = 'false';
const TRANSPORT_KEYS = ['allow_insecure_http', 'allow_loopback'] as const;
const TRANSPORT_LABELS = {
  allow_insecure_http: 'transport.allowInsecureHttp',
  allow_loopback: 'transport.allowLoopback',
} as const;

/**
 * The non-secret half of a Bitwarden Secrets Manager source: which cloud, or a self-hosted
 * server's two addresses. The machine account's access token is the vault secret the host picks.
 * A self-hosted server on plain HTTP or on the McHarbor host itself needs an explicit opt-in.
 */
export function ConfigForm({ value, onChange, t: hostT }: Props) {
  const t = (key: string) => hostT?.(key) ?? key;
  const region = REGIONS.find((r) => r === value.region) ?? 'us';
  const set = (key: string, next: string) => onChange({ ...value, [key]: next });
  const switchOptions = [
    { value: OFF, label: t('transport.off') },
    { value: ON, label: t('transport.on') },
  ];

  return (
    <div className="space-y-3">
      <div>
        <Label className="mb-1">{t('fields.region')}</Label>
        <Select
          value={region}
          onChange={(v) => set('region', v)}
          options={REGIONS.map((r) => ({ value: r, label: t(`regions.${r}`) }))}
          ariaLabel={t('fields.region')}
        />
      </div>
      {region === 'custom' && (
        <>
          {CUSTOM_FIELDS.map((key) => (
            <div key={key}>
              <Label htmlFor={`secrets-bitwarden-${key}`} className="mb-1">
                {t(`fields.${key}`)}
              </Label>
              <Input
                id={`secrets-bitwarden-${key}`}
                value={value[key] ?? ''}
                placeholder={t(`placeholders.${key}`)}
                onChange={(e) => set(key, e.target.value)}
              />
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
        </>
      )}
      <p className="text-xs text-muted-foreground">{t('help.credentials')}</p>
      <p className="text-xs text-muted-foreground">{t('help.reference')}</p>
    </div>
  );
}
