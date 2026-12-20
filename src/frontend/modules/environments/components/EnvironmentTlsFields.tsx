// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { SecretField, type SecretFieldValue } from '@resources/components/secrets/SecretField';
import type { EnvironmentInfo } from '../hooks/useEnvironments';

export type TlsField = 'tlsCa' | 'tlsCert' | 'tlsKey';

interface EnvironmentTlsFieldsProps {
  env: EnvironmentInfo;
  onChange: (field: TlsField) => (edit: SecretFieldValue) => void;
  resetKey?: string | number;
}

/**
 * The CA, client certificate and client key of a TLS environment, each an own PEM or a vault link.
 * Global secrets and this environment's own secrets may be linked; the server re-checks both.
 */
export function EnvironmentTlsFields({ env, onChange, resetKey }: EnvironmentTlsFieldsProps) {
  const { t } = useTranslation('environments');
  const fields: { field: TlsField; label: string; link: 'tlsCaLink' | 'tlsCertLink' | 'tlsKeyLink' }[] = [
    { field: 'tlsCa', label: t('create.tlsCa'), link: 'tlsCaLink' },
    { field: 'tlsCert', label: t('create.tlsCert'), link: 'tlsCertLink' },
    { field: 'tlsKey', label: t('create.tlsKey'), link: 'tlsKeyLink' },
  ];
  return (
    <section className="space-y-3 border-t border-border pt-4" aria-label={t('edit.tlsSection')}>
      <div className="space-y-0.5">
        <p className="text-sm font-medium text-foreground">{t('edit.tlsSection')}</p>
        <p className="text-xs text-muted-foreground">{t('edit.tlsHint')}</p>
      </div>
      {fields.map(({ field, label, link }) => (
        <SecretField
          key={field}
          label={label}
          link={env[link] ?? null}
          onChange={onChange(field)}
          allowedScopes={['global', 'environment']}
          environmentId={env.id}
          multiline
          resetKey={resetKey}
          placeholder={env[field] ? t('edit.tlsStoredPlaceholder') : undefined}
        />
      ))}
    </section>
  );
}
