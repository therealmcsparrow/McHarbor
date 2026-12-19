// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Select } from '@resources/components/ui/Select';
import { useCreateSecret } from '@resources/hooks/useSecrets';
import { useFirstMissingPermission } from '@resources/hooks/useFirstMissingPermission';
import { useEnvironmentStore } from '@resources/stores/environment';
import { SECRET_NAME_PATTERN } from '@resources/utils/secret-name';
import { PERM } from '@core/auth/permissionKeys';
import { SECRET_KINDS, type Secret, type SecretKind, type SecretValueResponse } from '@core/types/secrets';
import { kindLabel } from '@resources/utils/secret-kind';
import type { LinkScope } from './secret-field-registry';

const NARROWEST_FIRST: readonly LinkScope[] = ['stack', 'environment', 'global'];

/** Returns the narrowest of the allowed scopes, which is the safest default to create in. */
export function narrowestScope(allowed: readonly LinkScope[]): LinkScope {
  return NARROWEST_FIRST.find((scope) => allowed.includes(scope)) ?? 'global';
}

type NewSecretPaneProps = {
  defaultScope: LinkScope;
  allowedScopes: readonly LinkScope[];
  environmentId?: string;
  /** False when the secret is only inserted as text; the backend then checks secrets.use at save. */
  needsUse?: boolean;
  /** Prefills, for the move-to-vault nudge on a create form: the value was typed in this browser. */
  initialName?: string;
  initialValue?: string;
  onCreated: (secret: Secret) => void;
  onCancel: () => void;
};

function createdSecret(data: SecretValueResponse | Secret | undefined): Secret | null {
  if (!data) return null;
  return 'secret' in data && data.secret ? data.secret : 'id' in data ? data : null;
}

/**
 * Creates a vault secret from inside a picker.
 *
 * It reuses the vault's create mutation, whose failure the global mutation
 * cache already toasts with the server's message; the pane stays open so the
 * name or scope can be corrected without retyping the value.
 */
export function NewSecretPane({
  defaultScope,
  allowedScopes,
  environmentId,
  needsUse = true,
  initialName = '',
  initialValue = '',
  onCreated,
  onCancel,
}: NewSecretPaneProps) {
  const { t } = useTranslation('secrets');
  const ids = useId();
  const createSecret = useCreateSecret();
  const currentEnvironmentId = useEnvironmentStore((s) => s.currentId);

  const [secretName, setSecretName] = useState(initialName);
  const [value, setValue] = useState(initialValue);
  const [kind, setKind] = useState<SecretKind>('password');
  const [scope, setScope] = useState<LinkScope>(defaultScope);
  const [stackName, setStackName] = useState('');

  const required = [
    PERM.SECRETS_MANAGE,
    ...(scope === 'global' ? [PERM.SECRETS_MANAGE_GLOBAL] : []),
    ...(needsUse ? [PERM.SECRETS_USE] : []),
  ];
  const missing = useFirstMissingPermission(required);

  const valid = SECRET_NAME_PATTERN.test(secretName) && value !== '' && (scope !== 'stack' || stackName.trim() !== '');

  const submit = () => {
    if (!valid || missing) return;
    createSecret.mutate(
      {
        name: secretName,
        kind,
        scope,
        value,
        environmentId: scope === 'global' ? null : (environmentId ?? currentEnvironmentId ?? null),
        stackName: scope === 'stack' ? stackName.trim() : null,
      },
      {
        onSuccess: (data) => {
          const secret = createdSecret(data);
          if (secret) onCreated(secret);
        },
      },
    );
  };

  return (
    <div className="space-y-3">
      <FormField label={t('fields.name')} htmlFor={`${ids}-name`} description={t('fields.nameHint')}>
        <Input
          id={`${ids}-name`}
          variant="outline"
          value={secretName}
          onChange={(evt) => setSecretName(evt.target.value.toUpperCase())}
          placeholder={t('fields.namePlaceholder')}
          aria-invalid={secretName !== '' && !SECRET_NAME_PATTERN.test(secretName)}
          autoComplete="off"
        />
      </FormField>

      <FormField label={t('fields.value')} htmlFor={`${ids}-value`}>
        <PasswordInput
          id={`${ids}-value`}
          value={value}
          onChange={(evt) => setValue(evt.target.value)}
          placeholder={t('fields.valuePlaceholder')}
          autoComplete="new-password"
        />
      </FormField>

      <FormField label={t('fields.kind')}>
        <Select
          value={kind}
          onChange={(next) => setKind(next as SecretKind)}
          options={SECRET_KINDS.map((option) => ({ value: option, label: kindLabel(t, option) }))}
          searchable={false}
          ariaLabel={t('fields.kind')}
        />
      </FormField>

      <FormField label={t('fields.scope')}>
        <fieldset className="flex flex-wrap gap-2">
          <legend className="sr-only">{t('fields.scope')}</legend>
          {allowedScopes.map((option) => (
            <Button
              key={option}
              type="button"
              size="sm"
              variant={scope === option ? 'default' : 'outline'}
              aria-pressed={scope === option}
              permission={option === 'global' ? PERM.SECRETS_MANAGE_GLOBAL : undefined}
              onClick={() => setScope(option)}
            >
              {t(`scope.${option}`)}
            </Button>
          ))}
        </fieldset>
      </FormField>

      {scope === 'stack' && (
        <FormField label={t('fields.stackName')} htmlFor={`${ids}-stack`}>
          <Input
            id={`${ids}-stack`}
            variant="outline"
            value={stackName}
            onChange={(evt) => setStackName(evt.target.value)}
            placeholder={t('fields.stackNamePlaceholder')}
            autoComplete="off"
          />
        </FormField>
      )}

      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={onCancel}>
          {t('actions.cancel', { ns: 'common' })}
        </Button>
        <Button
          type="button"
          permission={missing ?? PERM.SECRETS_MANAGE}
          onClick={submit}
          disabled={!valid || createSecret.isPending}
        >
          {t('create.submit')}
        </Button>
      </div>
    </div>
  );
}
