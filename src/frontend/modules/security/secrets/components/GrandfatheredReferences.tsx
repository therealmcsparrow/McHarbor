// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { useSecretReferences } from '@resources/hooks/useSecrets';
import type { SecretReference } from '../types';
import { UnlinkReferenceDialog } from './UnlinkReferenceDialog';
import { isLinkReference, useLinkStoreLabels } from './SecretReferenceList';

type GrandfatheredReferencesProps = {
  secretId: string;
  environmentId?: string;
};

/** The credential links a secret kept from before its policy, each with its own Unlink behind a confirmation. */
export function GrandfatheredReferences({ secretId, environmentId }: GrandfatheredReferencesProps) {
  const { t } = useTranslation('secrets');
  const { data: references = [] } = useSecretReferences(secretId);
  const storeLabels = useLinkStoreLabels();
  const [pending, setPending] = useState<SecretReference | null>(null);
  const links = references.filter(isLinkReference);
  if (links.length === 0) return null;

  const storeOf = (reference: SecretReference) => {
    const table = reference.resourceType.slice('link:'.length);
    return storeLabels[table] ?? table;
  };
  const nameOf = (reference: SecretReference) => reference.resourceName ?? reference.resourceId;

  return (
    <>
      <ul className="mt-2 space-y-1">
        {links.map((reference) => (
          <li key={reference.id} className="flex items-center justify-between gap-2 text-xs">
            <span className="min-w-0 truncate">
              <span className="text-muted-foreground">{storeOf(reference)}</span>{' '}
              <span className="font-medium text-foreground">{nameOf(reference)}</span>
              {reference.field && <span className="font-mono text-muted-foreground"> {reference.field}</span>}
            </span>
            <Button
              size="sm"
              variant="outline"
              permission={PERM.SECRETS_MANAGE}
              permissionEnvironmentId={environmentId}
              aria-label={t('policy.grandfathered.unlinkAria', { name: nameOf(reference) })}
              onClick={() => setPending(reference)}
            >
              {t('policy.grandfathered.unlink')}
            </Button>
          </li>
        ))}
      </ul>
      {pending && (
        <UnlinkReferenceDialog
          open
          onOpenChange={(isOpen) => {
            if (!isOpen) setPending(null);
          }}
          secretId={secretId}
          reference={pending}
          rowName={nameOf(pending)}
          store={storeOf(pending)}
          environmentId={environmentId}
        />
      )}
    </>
  );
}
