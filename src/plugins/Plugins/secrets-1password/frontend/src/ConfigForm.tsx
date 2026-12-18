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

const ON = 'true';
const OFF = 'false';
const TRANSPORT_KEYS = ['allow_insecure_http', 'allow_loopback'] as const;
const TRANSPORT_LABELS = {
  allow_insecure_http: 'transport.allowInsecureHttp',
  allow_loopback: 'transport.allowLoopback',
} as const;

/**
 * The non-secret half of a 1Password source: service account or Connect, and Connect's address.
 * The service-account token or Connect token is the vault secret the host's dialog picks. A
 * Connect server on plain HTTP or on the McHarbor host itself needs an explicit opt-in.
 */
export function ConfigForm({ value, onChange, onError, t: hostT }: Props) {
  const t = (key: string) => hostT?.(key) ?? key;
  const mode = value.mode === 'connect' ? 'connect' : 'service_account';
  const latest = useRef({ onError, t });
  useEffect(() => {
    latest.current = { onError, t };
  });
  useEffect(() => {
    const { onError: report, t: translate } = latest.current;
    const ok = mode !== 'connect' || /^https?:\/\/\S+$/.test((value.connect_url ?? '').trim());
    report?.('connect_url', ok ? null : translate('errors.connectUrl'));
  }, [mode, value.connect_url]);

  const set = (key: string, next: string) => onChange({ ...value, [key]: next });
  const switchOptions = [
    { value: OFF, label: t('transport.off') },
    { value: ON, label: t('transport.on') },
  ];

  return (
    <div className="space-y-3">
      <div>
        <Label className="mb-1">{t('fields.mode')}</Label>
        <Select
          value={mode}
          onChange={(v) => set('mode', v)}
          options={[
            { value: 'service_account', label: t('modes.service_account') },
            { value: 'connect', label: t('modes.connect') },
          ]}
          ariaLabel={t('fields.mode')}
        />
        <p className="mt-1 text-xs text-muted-foreground">{t(`help.${mode}`)}</p>
      </div>
      {mode === 'connect' && (
        <>
          <div>
            <Label htmlFor="secrets-1password-connect-url" className="mb-1">
              {t('fields.connect_url')}
            </Label>
            <Input
              id="secrets-1password-connect-url"
              value={value.connect_url ?? ''}
              placeholder={t('placeholders.connect_url')}
              onChange={(e) => set('connect_url', e.target.value)}
            />
          </div>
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
      <p className="text-xs text-muted-foreground">{t('help.reference')}</p>
    </div>
  );
}
