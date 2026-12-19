// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { StatusError } from '@resources/components/ui/StatusError';
import type { SecretApplyStatus, SecretImpactResource } from '../types';

/** What a rotation does to one referencing resource. */
export type RotateEffect = 'restarts' | 'nextUse' | 'cannotApply' | 'missing';

/**
 * Classifies a reference the way the rotation dialog explains it: a stack or container with an
 * applier restarts; a credential link, workflow or build reads the value on its next use; any
 * other type cannot be applied; a resource that is gone is missing.
 */
export function rotateEffect(resource: SecretImpactResource): RotateEffect {
  if (resource.missing) return 'missing';
  if (
    resource.resourceType.startsWith('link:') ||
    resource.resourceType === 'workflow' ||
    resource.resourceType === 'module'
  ) {
    return 'nextUse';
  }
  return resource.supported ? 'restarts' : 'cannotApply';
}

export const resourceKey = (resource: { resourceType: string; resourceId: string }) =>
  `${resource.resourceType}/${resource.resourceId}`;

const EFFECT_VARIANT: Record<RotateEffect, 'warning' | 'secondary' | 'destructive'> = {
  restarts: 'warning',
  nextUse: 'secondary',
  cannotApply: 'secondary',
  missing: 'destructive',
};

type RotateImpactListProps = {
  resources: SecretImpactResource[];
  selected: string[];
  onToggle: (key: string, next: boolean) => void;
  /** False without secrets.apply: rows show but cannot be selected. */
  selectable: boolean;
  statuses: Record<string, SecretApplyStatus>;
};

export function RotateImpactList({ resources, selected, onToggle, selectable, statuses }: RotateImpactListProps) {
  const { t } = useTranslation('secrets');
  return (
    <ul className="max-h-72 space-y-2 overflow-auto">
      {resources.map((resource) => {
        const key = resourceKey(resource);
        const effect = rotateEffect(resource);
        const outcome = statuses[key];
        return (
          <li key={key} className="flex items-center gap-3 rounded-md border border-border p-2">
            <Checkbox
              checked={selected.includes(key)}
              disabled={!selectable || effect !== 'restarts'}
              onCheckedChange={(next) => onToggle(key, next === true)}
              aria-label={t('impact.select', { name: resource.resourceName })}
            />
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-medium">{resource.resourceName}</p>
              <p className="truncate text-xs text-muted-foreground">
                {resource.resourceType.startsWith('link:')
                  ? t('vaultUx.rotate.credentialLink')
                  : t(`impact.type.${resource.resourceType}`)}
                {resource.fields.length > 0 ? ` · ${resource.fields.join(', ')}` : ''}
              </p>
            </div>
            <Badge variant={EFFECT_VARIANT[effect]}>{t(`vaultUx.rotate.effect.${effect}`)}</Badge>
            {outcome && outcome !== 'failed' && (
              <Badge variant={outcome === 'applied' ? 'success' : 'secondary'}>{t(`apply.status.${outcome}`)}</Badge>
            )}
            {outcome === 'failed' && (
              <StatusError
                error={t('apply.failedBody')}
                title={t('vaultUx.rotate.failedRow', { name: resource.resourceName })}
              />
            )}
          </li>
        );
      })}
    </ul>
  );
}
