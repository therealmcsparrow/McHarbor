// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// ContainerUpdatesTab — the Updates > Containers section: the image update
// policies that decide which containers get pulled and recreated, and on what
// schedule. Was the bottom half of the old single `UpdatesTab`.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPlus } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { PERM } from '@core/auth/permissionKeys';
import {
  useUpdatePolicies,
  useCreateUpdatePolicy,
  useUpdateUpdatePolicy,
  useDeleteUpdatePolicy,
  type CreatePolicyInput,
  type UpdatePolicy,
} from '../hooks/useUpdates';
import { useRunUpdatePolicy } from '../hooks/useContainerUpdateRunner';
import { UpdatePolicyCard } from './UpdatePolicyCard';
import { CreateUpdatePolicyForm } from './CreateUpdatePolicyForm';
import { ContainerUpdateRunnerSwitch } from './ContainerUpdateRunnerSwitch';
import { ContainerUpdateWebhooks } from './ContainerUpdateWebhooks';
import type { PolicySafety } from './PolicySafetyFields';

export function ContainerUpdatesTab() {
  const { t } = useTranslation('settings');
  const { data: policies = [] } = useUpdatePolicies();
  const createPolicy = useCreateUpdatePolicy();
  const updatePolicy = useUpdateUpdatePolicy();
  const deletePolicy = useDeleteUpdatePolicy();
  const runPolicy = useRunUpdatePolicy();
  const [showDialog, setShowDialog] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<UpdatePolicy | null>(null);

  const handleCreate = (input: CreatePolicyInput) =>
    createPolicy.mutateAsync(input).then((res) => {
      setShowDialog(false);
      return res;
    });

  const handleToggle = (id: string, enabled: boolean) => {
    updatePolicy.mutate({ id, enabled: !enabled });
  };

  const handleSaveContainers = (id: string, containerMatch: string) => {
    updatePolicy.mutate({ id, containerMatch });
  };

  const handleSaveSafety = (id: string, value: PolicySafety) => updatePolicy.mutateAsync({ id, ...value });

  const handleDelete = (id: string) => {
    setPendingDelete(policies.find((p) => p.id === id) ?? null);
  };

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h3 className="text-sm font-semibold text-foreground">{t('updates.title')}</h3>
          <p className="text-sm text-muted-foreground">{t('updates.description')}</p>
        </div>
        <Button permission={PERM.UPDATES_MANAGE} onClick={() => setShowDialog(true)}>
          <IconPlus className="size-4" />
          {t('updates.addPolicy')}
        </Button>
      </div>

      <ContainerUpdateRunnerSwitch />

      <ContainerUpdateWebhooks />

      {policies.length === 0 && !showDialog && (
        <p className="py-8 text-center text-sm text-muted-foreground">{t('updates.noPolicies')}</p>
      )}

      <div className="space-y-3">
        {policies.map((policy) => (
          <UpdatePolicyCard
            key={policy.id}
            policy={policy}
            saving={updatePolicy.isPending}
            onToggle={handleToggle}
            onDelete={handleDelete}
            onSaveContainers={handleSaveContainers}
            onSaveSafety={handleSaveSafety}
            onRun={(id) => runPolicy.mutate(id)}
            running={runPolicy.isPending && runPolicy.variables === policy.id}
          />
        ))}
      </div>

      {showDialog && (
        <CreateUpdatePolicyForm
          creating={createPolicy.isPending}
          onCreate={handleCreate}
          onCancel={() => setShowDialog(false)}
        />
      )}
      <MutationConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(isOpen) => {
          if (!isOpen) setPendingDelete(null);
        }}
        title={t('updates.deleteTitle', { name: pendingDelete?.name ?? '' })}
        description={t('updates.deleteDescription')}
        confirmLabel={t('actions.delete', { ns: 'common' })}
        permission={PERM.UPDATES_MANAGE}
        mutation={deletePolicy}
        variables={pendingDelete?.id ?? ''}
      />
    </div>
  );
}
