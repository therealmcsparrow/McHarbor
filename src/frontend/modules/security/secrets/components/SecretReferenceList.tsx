// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import type { SecretReference } from '../types';

const LINK_PREFIX = 'link:';

/** True for a reference row written by a credential link (`link:<table>`), as opposed to a `${secret:NAME}` use. */
export const isLinkReference = (reference: SecretReference) => reference.resourceType.startsWith(LINK_PREFIX);

/** The label of each store a credential link can sit in, keyed by its table name. */
export function useLinkStoreLabels(): Record<string, string> {
  const { t } = useTranslation('secrets');
  return useMemo<Record<string, string>>(
    () => ({
      registries: t('references.store.registries'),
      git_repos: t('references.store.git_repos'),
      storage_locations: t('references.store.storage_locations'),
      ai_provider_connections: t('references.store.ai_provider_connections'),
      identity_providers: t('references.store.identity_providers'),
      communication_channels: t('references.store.communication_channels'),
      environments: t('references.store.environments'),
    }),
    [t],
  );
}

type SecretReferenceListProps = {
  references: SecretReference[];
};

/**
 * Lists what uses a secret. A credential link shows the store, the row's name and the field;
 * any other reference keeps its resource type and id.
 */
export function SecretReferenceList({ references }: SecretReferenceListProps) {
  const storeLabels = useLinkStoreLabels();

  return (
    <ul className="max-h-40 space-y-1 overflow-auto rounded border border-border p-2">
      {references.map((reference) => {
        if (!isLinkReference(reference)) {
          return (
            <li key={reference.id} className="font-mono text-xs text-muted-foreground">
              {reference.resourceType} / {reference.resourceId}
              {reference.field ? ` · ${reference.field}` : ''}
            </li>
          );
        }
        const table = reference.resourceType.slice(LINK_PREFIX.length);
        return (
          <li key={reference.id} className="flex flex-wrap items-baseline gap-x-2 text-xs">
            <span className="text-muted-foreground">{storeLabels[table] ?? table}</span>
            <span className="font-medium text-foreground">{reference.resourceName ?? reference.resourceId}</span>
            {reference.field && <span className="font-mono text-muted-foreground">{reference.field}</span>}
          </li>
        );
      })}
    </ul>
  );
}
