// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { IconEdit, IconTrash } from '@tabler/icons-react';
import type { ColumnDef } from '@resources/components/table-features';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import type { TableColumnMeta } from '@resources/layout/table-page/types';
import { dateColumn, textColumn } from '@resources/layout/table-page/optional-columns';
import { PERM } from '@core/auth/permissionKeys';
import type { WorkloadPolicy } from '../hooks/useWorkloadPolicies';

type WorkloadPolicyColumnActions = {
  onEdit: (policy: WorkloadPolicy) => void;
  onDelete: (policy: WorkloadPolicy) => void;
};

/** Column definitions for the workload identity trust policy table. */
export function useWorkloadPolicyColumns({ onEdit, onDelete }: WorkloadPolicyColumnActions) {
  const { t } = useTranslation('security');

  return useMemo<ColumnDef<WorkloadPolicy, unknown>[]>(() => {
    const presetLabel: Record<WorkloadPolicy['issuerPreset'], string> = {
      github: t('workloadIdentity.form.presetGitHub'),
      gitlab: t('workloadIdentity.form.presetGitLab'),
      custom: t('workloadIdentity.form.presetCustom'),
    };
    return [
      {
        id: 'name',
        accessorFn: (p) => p.name,
        header: t('workloadIdentity.columns.name'),
        meta: { wrap: true } satisfies TableColumnMeta,
        cell: ({ row }) => (
          <div className="min-w-0">
            <div className="truncate font-medium">{row.original.name}</div>
            {row.original.description && (
              <div className="truncate text-xs text-muted-foreground">{row.original.description}</div>
            )}
          </div>
        ),
      },
      {
        id: 'issuer',
        accessorFn: (p) => p.issuer,
        header: t('workloadIdentity.columns.issuer'),
        meta: { wrap: true } satisfies TableColumnMeta,
        cell: ({ row }) => (
          <div className="min-w-0">
            <div className="text-sm">{presetLabel[row.original.issuerPreset]}</div>
            <div className="truncate font-mono text-xs text-muted-foreground">{row.original.issuer}</div>
          </div>
        ),
      },
      {
        id: 'rules',
        accessorFn: (p) => p.claimRules.map((r) => `${r.claim}=${r.pattern}`).join(' '),
        header: t('workloadIdentity.columns.rules'),
        meta: { wrap: true } satisfies TableColumnMeta,
        cell: ({ row }) => (
          <div className="flex flex-wrap gap-1">
            {row.original.claimRules.map((rule) => (
              <Badge key={`${rule.claim}=${rule.pattern}`} variant="secondary" className="font-mono">
                {rule.claim} = {rule.pattern}
              </Badge>
            ))}
          </div>
        ),
      },
      {
        id: 'ttl',
        accessorFn: (p) => p.ttlMinutes,
        header: t('workloadIdentity.columns.ttl'),
        meta: { width: 'xs' } satisfies TableColumnMeta,
        cell: ({ row }) => t('workloadIdentity.ttlValue', { count: row.original.ttlMinutes }),
      },
      {
        id: 'status',
        accessorFn: (p) => (p.enabled ? 1 : 0),
        header: t('workloadIdentity.columns.status'),
        meta: { width: 'sm' } satisfies TableColumnMeta,
        cell: ({ row }) =>
          row.original.enabled ? (
            <Badge variant="success">{t('workloadIdentity.enabled')}</Badge>
          ) : (
            <Badge variant="outline">{t('workloadIdentity.disabled')}</Badge>
          ),
      },
      dateColumn<WorkloadPolicy>('lastExchangeAt', t('workloadIdentity.columns.lastExchange'), (p) => p.lastExchangeAt),
      textColumn<WorkloadPolicy>(
        'createdBy',
        t('workloadIdentity.columns.createdBy'),
        (p) => p.createdByUsername || p.createdBy,
      ),
      {
        id: 'actions',
        header: t('workloadIdentity.columns.actions'),
        enableSorting: false,
        meta: {
          width: 'sm',
          locked: true,
          noExport: true,
          label: t('workloadIdentity.columns.actions'),
        } satisfies TableColumnMeta,
        cell: ({ row }) => (
          <div className="flex justify-end gap-1">
            <Button
              permission={PERM.API_KEYS_WORKLOAD_MANAGE}
              variant="ghost"
              size="icon-sm"
              onClick={() => onEdit(row.original)}
              aria-label={t('workloadIdentity.editPolicy')}
            >
              <IconEdit className="size-3.5" />
            </Button>
            <Button
              permission={PERM.API_KEYS_WORKLOAD_MANAGE}
              variant="ghost"
              size="icon-sm"
              onClick={() => onDelete(row.original)}
              aria-label={t('workloadIdentity.deletePolicy')}
            >
              <IconTrash className="size-3.5 text-destructive" />
            </Button>
          </div>
        ),
      },
    ];
  }, [t, onEdit, onDelete]);
}
