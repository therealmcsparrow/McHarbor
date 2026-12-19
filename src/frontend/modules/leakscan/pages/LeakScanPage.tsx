// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { IconPlayerPlay, IconSettings } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Select } from '@resources/components/ui/Select';
import { TablePage } from '@resources/layout/TablePage';
import { useEnvironmentStore } from '@resources/stores/environment';
import { PERM } from '@core/auth/permissionKeys';
import { AcknowledgeFindingDialog } from '../components/AcknowledgeFindingDialog';
import { ReplaceLiteralDialog } from '../components/ReplaceLiteralDialog';
import { useFindingColumns } from '../hooks/useFindingColumns';
import { useLeakFindings, useRunLeakScan, type LeakFinding, type LeakStatus } from '../hooks/useLeakscan';

const STATUSES: LeakStatus[] = ['open', 'acknowledged', 'resolved'];

export default function LeakScanPage() {
  const { t } = useTranslation('leakscan');
  const navigate = useNavigate();
  const envId = useEnvironmentStore((s) => s.currentId);
  const [statusFilter, setStatusFilter] = useState<LeakStatus | ''>('open');
  const findings = useLeakFindings({ status: statusFilter, envId });
  const run = useRunLeakScan();
  const [acknowledging, setAcknowledging] = useState<LeakFinding | null>(null);
  const [replacing, setReplacing] = useState<LeakFinding | null>(null);
  const columns = useFindingColumns({ onAcknowledge: setAcknowledging, onReplace: setReplacing });

  if (findings.isError) {
    return <ErrorState error={findings.error} onRetry={() => void findings.refetch()} />;
  }

  return (
    <>
      <TablePage
        id="leak-findings"
        title={t('title')}
        description={t('description')}
        actions={
          <>
            <Button variant="outline" onClick={() => void navigate('/security/leaks/settings')}>
              <IconSettings className="size-4" aria-hidden="true" />
              {t('actions.settings')}
            </Button>
            <Button permission={PERM.LEAKSCAN_MANAGE} onClick={() => run.mutate()} disabled={run.isPending}>
              <IconPlayerPlay className="size-4" aria-hidden="true" />
              {t('actions.runNow')}
            </Button>
          </>
        }
        filters={
          <Select
            value={statusFilter}
            onChange={(value) => setStatusFilter(STATUSES.find((s) => s === value) ?? '')}
            options={[
              { value: '', label: t('filter.all') },
              ...STATUSES.map((s) => ({ value: s, label: t(`status.${s}`) })),
            ]}
            ariaLabel={t('filter.status')}
            className="w-48"
          />
        }
        toolbar={{
          columns: true,
          density: true,
          refresh: { onRefresh: () => void findings.refetch(), isFetching: findings.isFetching },
        }}
        columns={columns}
        data={findings.data ?? []}
        loading={findings.isLoading}
        empty={{ title: t('empty.title'), description: t('empty.description') }}
        getRowId={(f) => f.id}
      />
      <AcknowledgeFindingDialog finding={acknowledging} onOpenChange={(isOpen) => !isOpen && setAcknowledging(null)} />
      <ReplaceLiteralDialog finding={replacing} onOpenChange={(isOpen) => !isOpen && setReplacing(null)} />
    </>
  );
}
