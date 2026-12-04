// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconArrowRight, IconPlugConnected, IconRoute } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import { Spinner } from '@resources/components/ui/Spinner';
import { useAgents, useDirectTransferTest } from '../hooks/useAgentSettings';
import type { AgentInfo, DirectTransferTestResult } from '../types';
import { AgentDirectTransferTestDialog } from './AgentDirectTransferTestDialog';
import { PERM } from '@core/auth/permissionKeys';

function agentLabel(agent: AgentInfo) {
  return agent.hostname ? `${agent.envName} (${agent.hostname})` : agent.envName;
}

export function AgentDirectTransferTest() {
  const { t } = useTranslation('settings');
  const { data: agents = [], isLoading } = useAgents();
  const transferTest = useDirectTransferTest();
  const [sourceChoice, setSourceEnvId] = useState('');
  const [targetChoice, setTargetEnvId] = useState('');
  const [result, setResult] = useState<DirectTransferTestResult | null>(null);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [requestError, setRequestError] = useState('');

  const connectedAgents = useMemo(() => agents.filter((agent) => agent.status === 'connected'), [agents]);

  const sourceOptions = useMemo(
    () => connectedAgents.map((agent) => ({ value: agent.envId, label: agentLabel(agent) })),
    [connectedAgents],
  );

  const sourceEnvId = sourceChoice || sourceOptions[0]?.value || '';

  const targetOptions = useMemo(
    () =>
      connectedAgents
        .filter((agent) => agent.envId !== sourceEnvId)
        .map((agent) => ({ value: agent.envId, label: agentLabel(agent) })),
    [connectedAgents, sourceEnvId],
  );

  // Derived instead of reset in an effect: picking the current target as the source drops it
  // from targetOptions, and the first remaining agent takes its place on the same render.
  const targetEnvId = targetOptions.some((option) => option.value === targetChoice)
    ? targetChoice
    : (targetOptions[0]?.value ?? '');

  const canRun = Boolean(sourceEnvId && targetEnvId && sourceEnvId !== targetEnvId);

  const handleRun = () => {
    if (!canRun) return;
    setDialogOpen(true);
    setResult(null);
    setRequestError('');
    transferTest.mutate(
      { sourceEnvId, targetEnvId },
      {
        onSuccess: setResult,
        onError: (error) => {
          setRequestError(error instanceof Error ? error.message : t('agent.directTransferTest.requestFailed'));
        },
      },
    );
  };

  return (
    <div className="space-y-4 rounded-lg border border-border p-4">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
        <div>
          <div className="flex items-center gap-2">
            <IconRoute className="size-5 text-primary" />
            <h3 className="text-base font-semibold text-foreground">{t('agent.directTransferTest.title')}</h3>
          </div>
          <p className="mt-1 text-sm text-muted-foreground">{t('agent.directTransferTest.description')}</p>
        </div>
        <Badge variant={connectedAgents.length >= 2 ? 'success' : 'secondary'}>
          {t('agent.directTransferTest.connectedCount', { count: connectedAgents.length })}
        </Badge>
      </div>

      {isLoading ? (
        <div className="flex h-24 items-center justify-center">
          <Spinner />
        </div>
      ) : connectedAgents.length < 2 ? (
        <div className="rounded-lg border border-dashed border-border px-4 py-6 text-sm text-muted-foreground">
          {t('agent.directTransferTest.notEnoughAgents')}
        </div>
      ) : (
        <>
          <div className="grid gap-3 md:grid-cols-[1fr_auto_1fr] md:items-end">
            <div>
              <Label className="mb-2">{t('agent.directTransferTest.sourceAgent')}</Label>
              <Select
                value={sourceEnvId}
                onChange={setSourceEnvId}
                options={sourceOptions}
                placeholder={t('agent.directTransferTest.selectSourceAgent')}
                ariaLabel={t('agent.directTransferTest.sourceAgent')}
              />
            </div>

            <div className="hidden justify-center pb-3 md:flex">
              <IconArrowRight className="size-5 text-muted-foreground" />
            </div>

            <div>
              <Label className="mb-2">{t('agent.directTransferTest.targetAgent')}</Label>
              <Select
                value={targetEnvId}
                onChange={setTargetEnvId}
                options={targetOptions}
                placeholder={t('agent.directTransferTest.selectTargetAgent')}
                ariaLabel={t('agent.directTransferTest.targetAgent')}
              />
            </div>
          </div>

          <Button permission={PERM.SETTINGS_MANAGE} onClick={handleRun} disabled={!canRun || transferTest.isPending}>
            {transferTest.isPending ? (
              <>
                <Spinner decorative className="mr-2 size-4" />
                {t('agent.directTransferTest.testing')}
              </>
            ) : (
              <>
                <IconPlugConnected className="mr-2 size-4" />
                {t('agent.directTransferTest.run')}
              </>
            )}
          </Button>
        </>
      )}

      <AgentDirectTransferTestDialog
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        pending={transferTest.isPending}
        result={result}
        requestError={requestError}
      />
    </div>
  );
}
