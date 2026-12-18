// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconGitBranch, IconLock } from '@tabler/icons-react';
import { EmptyState } from '@resources/components/ui/EmptyState';
import type { GitOpsDenied } from '../../gitops-types';

/** A controller the cluster does not serve: an empty state, never an error. */
export function GitOpsNotInstalled({ controller }: { controller: 'argocd' | 'flux' }) {
  const { t } = useTranslation('kubernetes');
  return (
    <EmptyState
      icon={<IconGitBranch className="size-6" />}
      title={controller === 'argocd' ? t('gitops.empty.argocdTitle') : t('gitops.empty.fluxTitle')}
      description={controller === 'argocd' ? t('gitops.empty.argocdDescription') : t('gitops.empty.fluxDescription')}
    />
  );
}

/** The cluster credential's RBAC refused a read: name what it lacks. */
export function GitOpsAccessDenied({ denied }: { denied: GitOpsDenied }) {
  const { t } = useTranslation('kubernetes');
  return (
    <EmptyState
      icon={<IconLock className="size-6" />}
      title={t('gitops.denied.title')}
      description={t('gitops.denied.description', { verb: denied.verb, resource: denied.resource })}
    />
  );
}
