// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import type { SecretImpactResource } from '../types';

/** Where an operator unlinks or edits a resource that resolves a secret; null when it has no page. */
export function resourceHref(
  resource: Pick<SecretImpactResource, 'resourceType' | 'resourceId' | 'resourceName' | 'environmentId'>,
): string | null {
  const env = resource.environmentId ? `?env=${encodeURIComponent(resource.environmentId)}` : '';
  switch (resource.resourceType) {
    case 'stack':
      return `/stacks/${encodeURIComponent(resource.resourceName || resource.resourceId)}${env}`;
    case 'container':
      return `/containers/${encodeURIComponent(resource.resourceId)}${env}`;
    case 'workflow':
      return `/workflows/${encodeURIComponent(resource.resourceId)}`;
    default:
      return null;
  }
}

/** The live references that block a delete, each with a link to where it is unlinked or edited. */
export function LiveReferenceList({ resources }: { resources: SecretImpactResource[] }) {
  const { t } = useTranslation('secrets');
  return (
    <ul className="max-h-40 space-y-1 overflow-auto rounded border border-border p-2">
      {resources.map((resource) => {
        const href = resourceHref(resource);
        return (
          <li
            key={`${resource.resourceType}/${resource.resourceId}`}
            className="flex flex-wrap items-baseline gap-x-2 text-xs"
          >
            <span className="text-muted-foreground">{t(`impact.type.${resource.resourceType}`)}</span>
            <span className="font-medium text-foreground">{resource.resourceName}</span>
            {resource.fields.length > 0 && (
              <span className="font-mono text-muted-foreground">{resource.fields.join(', ')}</span>
            )}
            {resource.missing && <span className="text-destructive">{t('impact.missing')}</span>}
            {href && !resource.missing && (
              <Link to={href} className="text-primary underline-offset-2 hover:underline">
                {t('vaultUx.delete.openResource')}
              </Link>
            )}
          </li>
        );
      })}
    </ul>
  );
}
