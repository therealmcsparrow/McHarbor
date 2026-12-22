// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useCallback, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPlus } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { SectionHeader } from '@resources/components/ui/SectionHeader';
import { TablePage } from '@resources/layout/TablePage';
import { PERM } from '@core/auth/permissionKeys';
import { useAnyPermission } from '@core/auth/usePermission';
import { useWorkloadPolicies, type WorkloadPolicy } from '../hooks/useWorkloadPolicies';
import { DeleteWorkloadPolicyDialog } from './DeleteWorkloadPolicyDialog';
import { WorkloadPolicyDialog } from './WorkloadPolicyDialog';
import { WorkloadStepUpDialog } from './WorkloadStepUpDialog';
import { useWorkloadPolicyColumns } from './workloadPolicyColumns';

/**
 * Settings → API keys → Workload identity: the trust policies that let a CI job trade its OIDC
 * token for a short-lived key, with no long-lived secret stored in the CI system.
 */
export function WorkloadPoliciesSection() {
  const { t } = useTranslation('security');
  const canView = useAnyPermission([PERM.API_KEYS_VIEW, PERM.API_KEYS_WORKLOAD_MANAGE]);
  const { data: policies = [], isLoading, isError, error, isFetching, refetch } = useWorkloadPolicies(canView);
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<WorkloadPolicy | null>(null);
  const [deleting, setDeleting] = useState<string | null>(null);

  // The server needs a step-up window for every change; the window lasts five minutes, so the
  // prompt is skipped for a little less than that after a confirmation.
  const [pending, setPending] = useState<(() => void) | null>(null);
  const stepUpUntil = useRef(0);
  const withStepUp = useCallback((action: () => void) => {
    if (Date.now() < stepUpUntil.current) {
      action();
      return;
    }
    setPending(() => action);
  }, []);

  const onEdit = useCallback(
    (policy: WorkloadPolicy) =>
      withStepUp(() => {
        setEditing(policy);
        setFormOpen(true);
      }),
    [withStepUp],
  );
  const onDelete = useCallback((policy: WorkloadPolicy) => withStepUp(() => setDeleting(policy.id)), [withStepUp]);
  const columns = useWorkloadPolicyColumns({ onEdit, onDelete });

  if (!canView) return null;

  return (
    <section className="mt-8 space-y-3" aria-label={t('workloadIdentity.title')}>
      <SectionHeader
        title={t('workloadIdentity.title')}
        description={t('workloadIdentity.description')}
        action={
          <Button
            permission={PERM.API_KEYS_WORKLOAD_MANAGE}
            size="sm"
            onClick={() =>
              withStepUp(() => {
                setEditing(null);
                setFormOpen(true);
              })
            }
          >
            <IconPlus className="mr-1 size-3.5" />
            {t('workloadIdentity.addPolicy')}
          </Button>
        }
      />

      {isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : (
        <TablePage
          id="workload-policies"
          header={false}
          title={t('workloadIdentity.title')}
          toolbar={{ refresh: { onRefresh: () => void refetch(), isFetching } }}
          columns={columns}
          data={policies}
          loading={isLoading}
          empty={{ title: t('workloadIdentity.empty'), description: t('workloadIdentity.emptyHint') }}
          getRowId={(policy) => policy.id}
        />
      )}

      <WorkloadPolicyDialog
        open={formOpen}
        onOpenChange={(openState) => {
          setFormOpen(openState);
          if (!openState) setEditing(null);
        }}
        existing={editing}
      />
      <WorkloadStepUpDialog
        open={pending !== null}
        onOpenChange={(openState) => !openState && setPending(null)}
        onConfirmed={() => {
          stepUpUntil.current = Date.now() + 4 * 60_000;
          pending?.();
          setPending(null);
        }}
      />
      <DeleteWorkloadPolicyDialog
        policyId={deleting}
        onOpenChange={(openState) => !openState && setDeleting(null)}
        onSuccess={() => setDeleting(null)}
      />
    </section>
  );
}
