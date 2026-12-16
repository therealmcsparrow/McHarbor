// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { SecretField, type SecretFieldValue } from '@resources/components/secrets/SecretField';
import { declaredSecretFields } from '@resources/components/secrets/schema-secret-fields';
import { useStorageAdapters } from '@resources/hooks/useStorageAdapters';
import {
  STORAGE_CREDENTIAL_FIELDS,
  type StorageCredentialField,
  type StorageLocation,
} from '@resources/hooks/storageLocationTypes';

const GLOBAL_ONLY: ['global'] = ['global'];

type StorageLinkedCredentialsProps = {
  storageLocation: StorageLocation;
  onChange: (field: StorageCredentialField) => (edit: SecretFieldValue) => void;
};

/**
 * Link and unlink for the credentials this destination's type uses.
 *
 * Typing a credential belongs to the plugin's own form, which the host cannot give a vault picker,
 * so this block only links, unlinks or creates a secret. The fields come from the secret fields the
 * plugin's ConfigSchema declares, plus any already linked. When the type declares no schema the host
 * cannot tell which fields it uses, so every field the response carries a `<field>Link` key for is
 * listed, except for the built-in local type, which has no credentials.
 */
export function StorageLinkedCredentials({ storageLocation, onChange }: StorageLinkedCredentialsProps) {
  const { t } = useTranslation('settings');
  const adapters = useStorageAdapters();
  const labels: Record<StorageCredentialField, string> = {
    password: t('storage.passwordLabel'),
    privateKey: t('storage.privateKeyLabel'),
    passphrase: t('storage.passphraseLabel'),
    caCertificate: t('storage.caCertificateLabel'),
    clientCertificate: t('storage.clientCertificateLabel'),
    clientKey: t('storage.clientKeyLabel'),
    accessKeyId: t('storage.accessKeyIdLabel'),
    secretAccessKey: t('storage.secretAccessKeyLabel'),
    clientSecret: t('storage.clientSecretLabel'),
  };
  // While the adapter catalog loads only the saved links show, so the list does not flicker from nine to few.
  const declared = adapters.isLoading
    ? []
    : declaredSecretFields(adapters.data?.[storageLocation.locationType]?.ConfigSchema, STORAGE_CREDENTIAL_FIELDS);
  const listed = STORAGE_CREDENTIAL_FIELDS.filter((field) => {
    if (storageLocation[`${field}Link`]) return true;
    if (declared) return declared.includes(field);
    return storageLocation.locationType !== 'local' && `${field}Link` in storageLocation;
  });
  if (listed.length === 0) return null;

  return (
    <div className="space-y-3 rounded-lg border border-border bg-muted/30 p-3">
      <p className="text-xs font-medium text-foreground">{t('storage.linkedCredentialsTitle')}</p>
      {listed.map((field) => (
        <SecretField
          key={field}
          label={labels[field]}
          link={storageLocation[`${field}Link`] ?? null}
          onChange={onChange(field)}
          allowedScopes={GLOBAL_ONLY}
          linkOnly
        />
      ))}
    </div>
  );
}
