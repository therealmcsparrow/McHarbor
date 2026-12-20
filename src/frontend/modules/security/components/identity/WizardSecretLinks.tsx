// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import type { IdentityAdapterSpec } from '@resources/hooks/useIdentityAdapters';
import { SecretField } from '@resources/components/secrets/SecretField';
import { declaredSecretFields } from '@resources/components/secrets/schema-secret-fields';
import { ConfigLinksBlock } from '@resources/components/secrets/ConfigLinksBlock';
import type { ProviderWizard } from './useProviderWizard';

const GLOBAL_ONLY: ['global'] = ['global'];
const CLIENT_SECRET_FIELD = ['clientSecret'] as const;

/**
 * Vault links for a provider being created, the same controls the edit dialog offers, so a secret can be
 * linked before the provider exists instead of being typed and linked afterwards.
 */
export function WizardSecretLinks({ wizard, spec }: { wizard: ProviderWizard; spec: IdentityAdapterSpec | null }) {
  const { t } = useTranslation('security');
  const clientSecretDeclared = (declaredSecretFields(spec?.ConfigSchema, CLIENT_SECRET_FIELD) ?? []).length > 0;
  return (
    <>
      {clientSecretDeclared && (
        <SecretField
          label={t('identity.clientSecret')}
          link={null}
          onChange={wizard.setClientSecretEdit}
          allowedScopes={GLOBAL_ONLY}
          linkOnly
        />
      )}
      <ConfigLinksBlock
        schema={spec?.ConfigSchema}
        onChange={wizard.onConfigLinkChange}
        exclude={CLIENT_SECRET_FIELD}
        loading={!spec}
      />
    </>
  );
}
