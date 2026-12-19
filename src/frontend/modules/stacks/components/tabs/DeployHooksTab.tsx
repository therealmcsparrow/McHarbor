// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { hasPermission, useCurrentUserPermissions } from '@core/auth/useCurrentUserPermissions';
import { Spinner } from '@resources/components/ui/Spinner';
import {
  useHookWorkflows,
  useStackDeployHooks,
  useStackDeploys,
  useUpdateStackDeployHooks,
} from '@resources/hooks/useStacks';
import { DeployHistory } from './DeployHistory';
import { DeployHooksForm } from './DeployHooksForm';

type DeployHooksTabProps = {
  stackName: string;
  /** The stack's environment, so a grant scoped to it counts. */
  environmentId?: string;
};

export function DeployHooksTab({ stackName, environmentId }: DeployHooksTabProps) {
  const { t } = useTranslation('stacks');
  const { data: view, isLoading } = useStackDeployHooks(stackName);
  const { data: deploys = [] } = useStackDeploys(stackName);
  const { data: granted } = useCurrentUserPermissions();
  // The workflow runs as the system on every deploy, so choosing one takes the right to run
  // workflows as well as to list them; the server asks for the same three keys.
  const canPick =
    hasPermission(granted, PERM.WORKFLOWS_VIEW, environmentId) &&
    hasPermission(granted, PERM.WORKFLOWS_RUN, environmentId);
  const canEdit = canPick && hasPermission(granted, PERM.STACKS_HOOKS_MANAGE, environmentId);
  const { data: workflows = [] } = useHookWorkflows(canPick && !!view?.available);
  const save = useUpdateStackDeployHooks();

  if (isLoading || !view) {
    return (
      <div className="flex h-64 items-center justify-center">
        <Spinner size="lg" />
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div>
        <h3 className="text-sm font-medium">{t('hooks.title')}</h3>
        <p className="text-xs text-muted-foreground">{t('hooks.description')}</p>
        {!view.available && <p className="mt-2 text-sm text-warning">{t('hooks.unavailable')}</p>}
        {view.available && !canPick && (
          <p className="mt-2 text-xs text-muted-foreground">{t('hooks.needsWorkflowsRun')}</p>
        )}
      </div>
      <DeployHooksForm
        // The draft restarts from what the server saved, so a rejected value never lingers after a save.
        key={JSON.stringify(view)}
        view={view}
        workflows={workflows}
        canEdit={canEdit}
        saving={save.isPending}
        onSave={(hooks) => save.mutate({ stackName, hooks })}
      />
      <div className="space-y-2">
        <h3 className="text-sm font-medium">{t('hooks.history.title')}</h3>
        <DeployHistory records={deploys} />
      </div>
    </div>
  );
}
