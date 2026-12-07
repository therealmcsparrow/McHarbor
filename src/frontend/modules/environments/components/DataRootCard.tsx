// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { usePermission } from '@core/auth/usePermission';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { HostPathBrowseButton } from '@resources/components/storage/HostPathBrowseButton';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { useDataRoot, type DataRootState } from '@resources/hooks/useDataRoot';
import { errorDetailsOf } from '@resources/utils/api-mutation';
import { formatBytes } from '@resources/utils/format';
import { useDataRootSettings, WARNINGS_NOT_ACKNOWLEDGED, type DataRootValidation } from '../hooks/useDataRootSettings';
import { checkGroup, DataRootChecks } from './DataRootChecks';
import { DataRootCleanupList } from './DataRootCleanupList';
import { DataRootMoveProgress } from './DataRootMoveProgress';
import { DataRootMoveSheet } from './DataRootMoveSheet';

const MAX_GRACE_HOURS = 720;
const UNSUPPORTED_CONNECTIONS = new Set(['tcp', 'tls', 'ssh']);

type DataRootCardProps = {
  envId: string;
  connectionType: string;
};

/** The environment's "Storage defaults": the data root new workloads are placed under. */
export function DataRootCard({ envId, connectionType }: DataRootCardProps) {
  const { t } = useTranslation('environments');
  const query = useDataRoot(envId);
  const [move, setMove] = useState<MoveOffer | null>(null);

  if (query.isError) {
    return (
      <ErrorState
        variant="card"
        title={t('dataRoot.loadFailed')}
        error={query.error}
        onRetry={() => void query.refetch()}
        retrying={query.isFetching}
      />
    );
  }
  if (!query.data) return null;
  return (
    <>
      <DataRootForm
        key={`${query.data.dataRoot}|${query.data.graceHours}`}
        envId={envId}
        connectionType={connectionType}
        state={query.data}
        onRootChanged={setMove}
      />
      <DataRootMoveProgress envId={envId} />
      <DataRootCleanupList envId={envId} />
      {move && (
        <DataRootMoveSheet
          envId={envId}
          toRoot={move.toRoot}
          graceHours={move.graceHours}
          acknowledgeWarnings={move.acknowledgeWarnings}
          open
          onOpenChange={(next) => {
            if (!next) setMove(null);
          }}
        />
      )}
    </>
  );
}

type MoveOffer = { toRoot: string; graceHours: number; acknowledgeWarnings: boolean };

type Checked = { forRoot: string; result: DataRootValidation };

function DataRootForm({
  envId,
  connectionType,
  state,
  onRootChanged,
}: DataRootCardProps & { state: DataRootState; onRootChanged: (offer: MoveOffer) => void }) {
  const { t } = useTranslation('environments');
  const canManage = usePermission(PERM.ENVIRONMENTS_MANAGE);
  const { validate, save } = useDataRootSettings(envId);
  const [root, setRoot] = useState(state.dataRoot);
  const [grace, setGrace] = useState<number | null>(state.graceHours);
  const [checked, setChecked] = useState<Checked | null>(null);
  const [acknowledged, setAcknowledged] = useState(false);

  const unsupported = UNSUPPORTED_CONNECTIONS.has(connectionType) || !state.supported;
  const moving = state.moveRunning;
  const locked = unsupported || moving || !canManage;
  const trimmed = root.trim();
  const rootChanged = trimmed !== state.dataRoot;
  const graceValid = grace !== null && grace >= 0 && grace <= MAX_GRACE_HOURS;
  const dirty = rootChanged || grace !== state.graceHours;
  const current = checked && checked.forRoot === trimmed ? checked.result : null;
  const errors = current?.errors ?? [];
  const warnings = current?.warnings ?? [];
  const needsCheck = rootChanged && trimmed !== '';
  const checkPassed = current !== null && current.ok && errors.length === 0;
  const ready = !needsCheck || (checkPassed && (warnings.length === 0 || acknowledged));
  const canSave = dirty && graceValid && ready && !unsupported && !moving && !save.isPending;

  function changeRoot(next: string) {
    setRoot(next);
    setAcknowledged(false);
    save.reset();
  }

  function runCheck() {
    setAcknowledged(false);
    validate.mutate(trimmed, { onSuccess: (result) => setChecked({ forRoot: trimmed, result }) });
  }

  function submit() {
    if (!canSave || grace === null) return;
    const acknowledge = acknowledged && warnings.length > 0;
    // A stored root is committed by the move itself (or by the sheet's keep), so saving first would leave the plan nothing to move from.
    if (rootChanged && trimmed !== '' && state.dataRoot !== '') {
      onRootChanged({ toRoot: trimmed, graceHours: grace, acknowledgeWarnings: acknowledge });
      return;
    }
    save.mutate(
      { dataRoot: trimmed, graceHours: grace, ...(acknowledge ? { acknowledgeWarnings: true } : {}) },
      {
        onError: (error) => {
          // The host saw warnings the last check did not: show them and ask again.
          if (errorDetailsOf(error).code === WARNINGS_NOT_ACKNOWLEDGED) runCheck();
        },
      },
    );
  }

  const suggestion = state.suggestedRoot !== '' && state.suggestedRoot !== trimmed ? state.suggestedRoot : '';

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('dataRoot.title')}</CardTitle>
        <CardDescription>{t('dataRoot.description')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {unsupported && <Alert variant="info" description={t(unsupportedKey(state))} />}
        {moving && <Alert variant="info" description={t('dataRoot.moveRunning')} />}

        <div className="flex flex-wrap items-center gap-2">
          <DataRootStateBadge state={state} />
        </div>

        <FormField label={t('dataRoot.rootLabel')} htmlFor="data-root-path" description={t('dataRoot.rootHelp')}>
          <div className="flex items-center gap-2">
            <Input
              id="data-root-path"
              value={root}
              onChange={(e) => changeRoot(e.target.value)}
              placeholder={t('dataRoot.rootPlaceholder')}
              aria-label={t('dataRoot.rootLabel')}
              disabled={locked}
              spellCheck={false}
              className="flex-1 font-mono"
            />
            <HostPathBrowseButton envId={envId} value={root} onSelect={changeRoot} disabled={locked} />
            <Button
              variant="outline"
              permission={PERM.ENVIRONMENTS_MANAGE}
              disabled={unsupported || moving || trimmed === '' || validate.isPending}
              onClick={runCheck}
            >
              {t('dataRoot.checkButton')}
            </Button>
          </div>
        </FormField>

        {suggestion !== '' && (
          <div className="flex flex-wrap items-center gap-2 text-sm">
            <span className="text-foreground">
              {t('dataRoot.suggestionText', {
                platform: state.suggestedPlatform,
                path: suggestion,
              })}
            </span>
            <Button variant="ghost" size="sm" disabled={locked} onClick={() => changeRoot(suggestion)}>
              {t('dataRoot.suggestionUse')}
            </Button>
            <span className="w-full text-xs text-muted-foreground">{t('dataRoot.suggestionNote')}</span>
          </div>
        )}

        {checked && checked.forRoot !== trimmed && trimmed !== '' && (
          <p className="text-xs text-muted-foreground">{t('dataRoot.checkStale')}</p>
        )}

        {current && (
          <div className="space-y-3">
            {current.ok && (
              <Alert variant="success" title={t('dataRoot.checkOk')}>
                <p className="font-mono text-xs break-all text-muted-foreground">
                  {t('dataRoot.checkResolved', { path: current.resolved })}
                </p>
                <p className="text-xs text-muted-foreground">
                  {[
                    current.fsType ? t('dataRoot.checkFs', { type: current.fsType }) : '',
                    current.freeBytes > 0 ? t('dataRoot.checkFree', { free: formatBytes(current.freeBytes) }) : '',
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </p>
              </Alert>
            )}
            <DataRootChecks errors={errors} warnings={warnings} platform={state.suggestedPlatform} />
            {warnings.length > 0 && errors.length === 0 && (
              <label className="flex items-start gap-2 text-sm text-foreground">
                <Checkbox
                  checked={acknowledged}
                  onCheckedChange={(value) => setAcknowledged(value === true)}
                  className="mt-0.5"
                />
                <span>{t('dataRoot.acknowledge')}</span>
              </label>
            )}
          </div>
        )}

        <FormField label={t('dataRoot.graceLabel')} description={t('dataRoot.graceHelp')} className="max-w-xs">
          <NumberInput
            value={grace}
            onChange={setGrace}
            nullable
            min={0}
            max={MAX_GRACE_HOURS}
            disabled={locked}
            aria-label={t('dataRoot.graceLabel')}
          />
        </FormField>

        {save.isError && <Alert variant="destructive" description={save.error.message} />}

        <div className="flex flex-wrap items-center gap-3">
          <Button permission={PERM.ENVIRONMENTS_MANAGE} disabled={!canSave} onClick={submit}>
            {t('dataRoot.save')}
          </Button>
          {trimmed === '' && state.dataRoot !== '' && (
            <span className="text-xs text-muted-foreground">{t('dataRoot.clearHint')}</span>
          )}
        </div>
      </CardContent>
    </Card>
  );
}

function unsupportedKey(state: DataRootState): string {
  if (state.reason === 'agent_offline') return 'dataRoot.unsupportedOffline';
  if (state.reason === 'agent_unsupported') return 'dataRoot.unsupportedAgent';
  return 'dataRoot.unsupportedConnection';
}

function DataRootStateBadge({ state }: { state: DataRootState }) {
  const { t } = useTranslation('environments');
  if (state.dataRoot === '') return <Badge variant="outline">{t('dataRoot.stateNotSet')}</Badge>;
  if (state.appliedRoot === state.dataRoot) return <Badge variant="success">{t('dataRoot.stateApplied')}</Badge>;
  return (
    <>
      <Badge variant="warning">{t('dataRoot.stateNotApplied')}</Badge>
      {state.lastErrorCode !== '' && (
        <span className="text-xs text-muted-foreground">
          {t('dataRoot.lastError', {
            message: t(`dataRoot.checks.${checkGroup(state.lastErrorCode)}.title`),
          })}
        </span>
      )}
    </>
  );
}
