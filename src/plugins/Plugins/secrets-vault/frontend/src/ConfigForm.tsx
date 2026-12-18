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

const TEXT_FIELDS = ['address', 'namespace', 'mount'] as const;
const ON = 'true';
const OFF = 'false';
const TRANSPORT_KEYS = ['allow_insecure_http', 'allow_loopback'] as const;
const TRANSPORT_LABELS = {
  allow_insecure_http: 'transport.allowInsecureHttp',
  allow_loopback: 'transport.allowLoopback',
} as const;

/**
 * The non-secret half of a Vault or OpenBao source. The token or AppRole is a vault secret the
 * host's dialog picks; nothing typed here is a credential, and the host refuses one if it is.
 */
export function ConfigForm({ value, onChange, onError, t: hostT }: Props) {
  const t = (key: string) => hostT?.(key) ?? key;
  const method = value.auth_method === 'approle' ? 'approle' : 'token';
  const latest = useRef({ onError, t });
  useEffect(() => {
    latest.current = { onError, t };
  });
  useEffect(() => {
    const { onError: report, t: translate } = latest.current;
    report?.('address', /^https?:\/\/\S+$/.test((value.address ?? '').trim()) ? null : translate('errors.address'));
  }, [value.address]);

  const set = (key: string, next: string) => onChange({ ...value, [key]: next });
  const switchOptions = [
    { value: OFF, label: t('transport.off') },
    { value: ON, label: t('transport.on') },
  ];

  return (
    <div className="space-y-3">
      {TEXT_FIELDS.map((key) => (
        <div key={key}>
          <Label htmlFor={`secrets-vault-${key}`} className="mb-1">
            {t(`fields.${key}`)}
          </Label>
          <Input
            id={`secrets-vault-${key}`}
            value={value[key] ?? ''}
            placeholder={t(`placeholders.${key}`)}
            onChange={(e) => set(key, e.target.value)}
          />
          <p className="mt-1 text-xs text-muted-foreground">{t(`help.${key}`)}</p>
        </div>
      ))}
      <div>
        <Label className="mb-1">{t('fields.authMethod')}</Label>
        <Select
          value={method}
          onChange={(v) => set('auth_method', v)}
          options={[
            { value: 'token', label: t('auth.token') },
            { value: 'approle', label: t('auth.approle') },
          ]}
          ariaLabel={t('fields.authMethod')}
        />
        <p className="mt-1 text-xs text-muted-foreground">{t(`help.auth.${method}`)}</p>
      </div>
      {method === 'approle' && (
        <div>
          <Label htmlFor="secrets-vault-approle-mount" className="mb-1">
            {t('fields.approleMount')}
          </Label>
          <Input
            id="secrets-vault-approle-mount"
            value={value.approle_mount ?? ''}
            placeholder={t('placeholders.approleMount')}
            onChange={(e) => set('approle_mount', e.target.value)}
          />
        </div>
      )}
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
    </div>
  );
}
