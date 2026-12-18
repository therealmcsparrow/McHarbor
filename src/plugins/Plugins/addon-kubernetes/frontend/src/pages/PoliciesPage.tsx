// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Select } from '@resources/components/ui/Select';
import { Spinner } from '@resources/components/ui/Spinner';
import { PageHeader } from '@resources/layout/PageHeader';
import { ClusterSelect } from '../components/ClusterSelect';
import { ApplyPackDialog } from '../components/policies/ApplyPackDialog';
import { PoliciesTable } from '../components/policies/PoliciesTable';
import { PolicyNamespaceDrawer } from '../components/policies/PolicyNamespaceDrawer';
import { RevertPackDialog } from '../components/policies/RevertPackDialog';
import { usePolicyOverview } from '../hooks/usePolicies';
import type { CniInfo, PolicyOverview, PssLevel } from '../policy-types';

/** The CNI caveat is always shown: coverage is only real on a plugin that enforces it. */
function CniCaveat({ overview }: { overview: PolicyOverview }) {
  const { t } = useTranslation('kubernetes');
  const ignoring = overview.cni.filter((c: CniInfo) => !c.enforcesPolicy);
  let found: string;
  if (overview.cniUnknown) found = t('policies.cni.unknown');
  else if (overview.cni.length === 0) found = t('policies.cni.none');
  else found = t('policies.cni.detected', { names: overview.cni.map((c) => c.name).join(', ') });
  return (
    <Alert variant={ignoring.length > 0 ? 'warning' : 'info'} title={t('policies.cni.title')}>
      <p className="text-sm">{t('policies.cni.caveat')}</p>
      <p className="text-sm">{found}</p>
      {ignoring.map((c) => (
        <p key={c.name} className="text-sm">
          {t('policies.cni.ignores', { name: c.name })}
        </p>
      ))}
      <p className="text-xs opacity-80">{t('policies.cni.heuristic')}</p>
    </Alert>
  );
}

export function PoliciesPage() {
  const { t } = useTranslation('kubernetes');
  const [target, setTarget] = useState<PssLevel>('restricted');
  const overview = usePolicyOverview(target);
  const [details, setDetails] = useState<string | null>(null);
  const [applyTo, setApplyTo] = useState<string | null>(null);
  const [revertOn, setRevertOn] = useState<string | null>(null);
  const data = overview.data;

  return (
    <div className="flex h-full min-h-0 w-full flex-col gap-4">
      <PageHeader
        title={t('policies.title')}
        description={t('policies.description')}
        actions={
          <div className="flex items-center gap-2">
            <Select
              ariaLabel={t('policies.target.label')}
              value={target}
              onChange={(value) => setTarget(value === 'baseline' ? 'baseline' : 'restricted')}
              searchable={false}
              options={[
                { value: 'restricted', label: t('policies.target.restricted') },
                { value: 'baseline', label: t('policies.target.baseline') },
              ]}
            />
            <ClusterSelect />
          </div>
        }
      />
      {overview.isLoading && <Spinner />}
      {overview.error && (
        <ErrorState variant="card" title={t('policies.errors.loadFailed')} error={overview.error} onRetry={() => void overview.refetch()} />
      )}
      {data && (
        <div className="flex min-h-0 flex-col gap-4 overflow-y-auto">
          <CniCaveat overview={data} />
          {data.truncated && <Alert variant="warning" description={t('policies.truncated')} />}
          {data.version && <p className="text-xs text-muted-foreground">{t('policies.version', { version: data.version })}</p>}
          {data.namespaces.length === 0 ? (
            <p className="p-4 text-sm text-muted-foreground">{t('policies.empty')}</p>
          ) : (
            <PoliciesTable namespaces={data.namespaces} onDetails={setDetails} onApply={setApplyTo} onRevert={setRevertOn} />
          )}
          <PolicyNamespaceDrawer
            ns={data.namespaces.find((n) => n.name === details) ?? null}
            target={target}
            onOpenChange={(nextOpen) => {
              if (!nextOpen) setDetails(null);
            }}
          />
          {applyTo && <ApplyPackDialog key={applyTo} namespace={applyTo} onClose={() => setApplyTo(null)} />}
          {revertOn && (
            <RevertPackDialog
              key={revertOn}
              namespace={revertOn}
              assignments={data.assignments.filter((a) => a.namespace === revertOn)}
              open
              onOpenChange={(nextOpen) => {
                if (!nextOpen) setRevertOn(null);
              }}
            />
          )}
        </div>
      )}
    </div>
  );
}
