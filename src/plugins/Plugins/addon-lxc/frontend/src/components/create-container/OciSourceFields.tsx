// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { useRegistries } from '../../hooks/useRegistries';
import { useVaultSecrets } from '../../hooks/useVaultSecrets';
import { REGISTRY_PERM, SECRETS_PERM } from '../../permissions';
import type { CreateContainerForm } from './useCreateContainerForm';

/** An example reference shown as the placeholder; not translatable copy. */
const OCI_IMAGE_EXAMPLE = 'ghcr.io/owner/app:1.2';

/** The empty choice: a public image needs no credential. */
const NO_SECRET = '';
const NO_REGISTRY = '';

/** The registry credential is a vault secret chosen by name, so its value never reaches the browser. */
export function OciSourceFields({ form }: { form: CreateContainerForm }) {
  const { t } = useTranslation('ct');
  // The backend needs both: view to list the names, reveal because the value leaves the vault
  // for the registry. usePermissionGate with an array means "any", so the two are gated apart.
  const viewGate = usePermissionGate(SECRETS_PERM.VIEW);
  const revealGate = usePermissionGate(SECRETS_PERM.REVEAL);
  const gate = viewGate.allowed ? revealGate : viewGate;
  // A stored login needs only registry.view: the host resolves it and the password never
  // reaches the browser or a person, so secrets.reveal does not apply.
  const registryGate = usePermissionGate(REGISTRY_PERM.VIEW);
  const { environmentId, ociImage, setOciImage, registrySecret, setRegistrySecret, registryId, setRegistryId } = form;
  const { data: secrets = [] } = useVaultSecrets(environmentId, gate.allowed);
  const { data: registries = [] } = useRegistries(registryGate.allowed);

  return (
    <>
      <div>
        <Label htmlFor="ct-oci-image">{t('create.source.ociImage')}</Label>
        <Input
          id="ct-oci-image"
          value={ociImage}
          onChange={(ev) => setOciImage(ev.target.value)}
          placeholder={OCI_IMAGE_EXAMPLE}
          autoComplete="off"
          spellCheck={false}
        />
        <p className="mt-1 text-xs text-muted-foreground">{t('create.source.ociImageHint')}</p>
      </div>
      <div title={registryGate.allowed ? undefined : registryGate.reason}>
        <Label>{t('create.source.ociRegistry')}</Label>
        <Select
          value={registryId}
          onChange={setRegistryId}
          options={[
            { value: NO_REGISTRY, label: t('create.source.ociRegistryNone') },
            ...registries.map((row) => ({ value: row.id, label: row.name, description: row.url })),
          ]}
          ariaLabel={t('create.source.ociRegistry')}
          disabled={!registryGate.allowed}
        />
        <p className="mt-1 text-xs text-muted-foreground">
          {registryGate.allowed ? t('create.source.ociRegistryHint') : registryGate.reason}
        </p>
      </div>
      <div title={gate.allowed ? undefined : gate.reason}>
        <Label>{t('create.source.ociSecret')}</Label>
        <Select
          value={registrySecret}
          onChange={setRegistrySecret}
          options={[
            { value: NO_SECRET, label: t('create.source.ociSecretNone') },
            ...secrets.map((secret) => ({ value: secret.name, label: secret.name, description: secret.kind })),
          ]}
          ariaLabel={t('create.source.ociSecret')}
          disabled={!gate.allowed}
        />
        {gate.allowed ? (
          <p className="mt-1 text-xs text-muted-foreground">{t('create.source.ociSecretHint')}</p>
        ) : (
          <p className="mt-1 text-xs text-muted-foreground">{gate.reason}</p>
        )}
      </div>
      <p className="text-xs text-muted-foreground">{t('create.source.ociInitNote')}</p>
    </>
  );
}
