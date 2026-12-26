// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { AllowanceFigurePicker, AllowanceRow, AllowanceTargetText } from '@resources/components/AllowanceRow';
import { Button } from '@resources/components/ui/Button';
import { EmptyState } from '@resources/components/ui/EmptyState';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Input } from '@resources/components/ui/Input';
import { Select } from '@resources/components/ui/Select';
import { Skeleton } from '@resources/components/ui/Skeleton';
import { PageBody } from '@resources/layout/PageBody';
import { PageHeader } from '@resources/layout/PageHeader';
import { useEnvironmentStore } from '@resources/stores/environment';
import { percentText, pickAllowance, type AllowanceFigure } from '@resources/utils/allowance';
import { SlaDefaults } from '../components/SlaDefaults';
import { SlaTargetDialog } from '@resources/components/sla/SlaTargetDialog';
import { useAvailabilitySubjectTypes } from '../hooks/useAvailability';
import { useSubjectTypeLabel } from '../hooks/useSubjectTypeLabel';
import { allowancesOf, useSlaStatuses, useSlaTargets, type SlaStatus, type SlaTarget } from '@resources/hooks/useSla';

type Editing = { target: SlaTarget; exists: boolean; title: string };

export default function SlaTargetsPage() {
  const { t } = useTranslation('availability');
  const envId = useEnvironmentStore((s) => s.currentId);
  const [type, setType] = useState('');
  const [search, setSearch] = useState('');
  const [figure, setFigure] = useState<AllowanceFigure>('uptime');
  const [editing, setEditing] = useState<Editing | null>(null);
  const statuses = useSlaStatuses(envId, { type });
  const targets = useSlaTargets(envId);
  const types = useAvailabilitySubjectTypes(envId);
  const typeLabel = useSubjectTypeLabel(types.data);

  const error = statuses.error ?? targets.error ?? types.error;
  const needle = search.trim().toLowerCase();
  const items = statuses.data?.items ?? [];
  const shown = needle ? items.filter((s) => s.subjectName.toLowerCase().includes(needle)) : items;

  const edit = (subjectType: string, subjectId: string, title: string) => {
    const own = targets.data?.find((x) => x.subjectType === subjectType && x.subjectId === subjectId);
    const blank = { environmentId: envId, subjectType, subjectId, uptimeTarget: null, availabilityTarget: null };
    setEditing({ target: own ?? blank, exists: own !== undefined, title });
  };

  let body;
  if (!envId) {
    body = <EmptyState title={t('sla.needEnvironment')} />;
  } else if (error) {
    body = (
      <ErrorState
        title={t('sla.loadFailed')}
        error={error}
        onRetry={() => void Promise.all([statuses.refetch(), targets.refetch(), types.refetch()])}
      />
    );
  } else if (statuses.isLoading || targets.isLoading || types.isLoading) {
    body = <Skeleton className="h-96 w-full" />;
  } else {
    body = (
      <>
        <SlaDefaults
          types={types.data ?? []}
          targets={targets.data ?? []}
          typeLabel={typeLabel}
          envId={envId}
          onEdit={(subjectType) => edit(subjectType, '', t('sla.dialogTitleType', { type: typeLabel(subjectType) }))}
        />
        <section>
          <div className="mb-3 flex flex-wrap items-end justify-between gap-4">
            <div className="flex flex-wrap items-center gap-3">
              <h2 className="text-lg font-semibold text-foreground">{t('sla.workloads')}</h2>
              <Select
                value={type}
                onChange={setType}
                ariaLabel={t('sla.typeLabel')}
                className="w-48"
                options={[
                  { value: '', label: t('sla.allTypes') },
                  ...(types.data ?? []).map((x) => ({ value: x.type, label: typeLabel(x.type) })),
                ]}
              />
              <Input
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                aria-label={t('sla.search')}
                placeholder={t('sla.search')}
                className="w-56"
              />
            </div>
            <AllowanceFigurePicker value={figure} onChange={setFigure} />
          </div>
          {shown.length === 0 ? (
            <EmptyState title={needle ? t('sla.noMatch') : t('sla.empty')} />
          ) : (
            <ul className="mc-glass rounded-lg px-5">
              {shown.map((s) => (
                <SlaRow
                  key={`${s.subjectType}/${s.subjectId}`}
                  standing={s}
                  figure={figure}
                  typeLabel={typeLabel(s.subjectType)}
                  onEdit={() =>
                    edit(s.subjectType, s.subjectId, t('sla.dialogTitle', { name: s.subjectName || s.subjectId }))
                  }
                />
              ))}
            </ul>
          )}
          {(statuses.data?.total ?? 0) > items.length && (
            <p className="mt-3 text-sm text-muted-foreground">
              {t('sla.truncated', { shown: items.length, total: statuses.data?.total })}
            </p>
          )}
        </section>
      </>
    );
  }

  return (
    <>
      <PageHeader title={t('sla.title')} description={t('sla.description')} />
      <PageBody className="gap-8 pb-8">{body}</PageBody>
      {editing && <SlaTargetDialog {...editing} onClose={() => setEditing(null)} />}
    </>
  );
}

type SlaRowProps = { standing: SlaStatus; figure: AllowanceFigure; typeLabel: string; onEdit: () => void };

function SlaRow({ standing, figure, typeLabel, onEdit }: SlaRowProps) {
  const { t } = useTranslation('availability');
  const picked = pickAllowance(allowancesOf(standing), figure);
  const label = standing.subjectName || standing.subjectId;
  const measured = standing[figure].percent;
  const source = standing.source ? t(`sla.source.${standing.source}`) : t('sla.noTarget');
  return (
    <AllowanceRow
      name={label}
      meta={
        <>
          {typeLabel}, {t(`status.${standing.status}`).toLowerCase()}
          <span className="block text-xs">{picked ? <AllowanceTargetText {...picked} /> : source}</span>
        </>
      }
      allowance={picked?.allowance ?? null}
      fallback={<span className="block h-px w-full bg-border" />}
      fallbackText={measured === null ? t('sla.notObserved') : t('sla.measured', { percent: percentText(measured) })}
      actions={
        <Button
          variant="outline"
          size="sm"
          permission={PERM.AVAILABILITY_MANAGE}
          permissionEnvironmentId={standing.environmentId}
          aria-label={t('sla.setFor', { name: label })}
          onClick={onEdit}
        >
          {standing.source === 'subject' ? t('sla.edit') : t('sla.set')}
        </Button>
      }
    />
  );
}
