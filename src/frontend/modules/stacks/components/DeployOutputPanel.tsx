// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useRef, useState } from 'react';
import { useIsMutating, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { IconPlayerStop, IconX } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { PERM } from '@core/auth/permissionKeys';
import { DEPLOY_IN_FLIGHT, STACK_ACTION_KEY, useDeployOutput, useStackDeploys } from '@resources/hooks/useStacks';
import type { DeployRecord } from '@resources/types/stack-hooks';
import { CancelDeployDialog } from './CancelDeployDialog';

type PanelHeaderProps = {
  record: DeployRecord;
  running: boolean;
  onCancel: () => void;
  onClose: () => void;
};

function PanelHeader({ record, running, onCancel, onClose }: PanelHeaderProps) {
  const { t } = useTranslation('stacks');
  return (
    <div className="flex items-center gap-2 border-b border-border px-4 py-2">
      {running && <Spinner size="sm" decorative />}
      <h2 className="text-sm font-medium">{t('deployOutput.title')}</h2>
      <span className="text-xs text-muted-foreground">
        {t(`hooks.history.actions.${record.action}`)} · {t(`hooks.history.statusLabel.${record.status}`)}
      </span>
      <div className="ml-auto flex items-center gap-1">
        {running && (
          <Button size="sm" variant="outline" permission={PERM.STACKS_MANAGE} onClick={onCancel}>
            <IconPlayerStop className="size-3.5" aria-hidden="true" />
            {t('deployOutput.cancel')}
          </Button>
        )}
        {!running && (
          <Button size="icon" variant="ghost" aria-label={t('deployOutput.close')} onClick={onClose}>
            <IconX className="size-3.5" aria-hidden="true" />
          </Button>
        )}
      </div>
    </div>
  );
}

/**
 * A stack's running deploy, live: compose's output as it prints it, and Cancel. It follows the
 * newest deploy in the stack's history while one is in flight, and keeps the finished one on screen
 * until it is closed, so the end of the output and why it ended stay readable.
 */
export function DeployOutputPanel({ stackName }: { stackName: string }) {
  const { t } = useTranslation('stacks');
  const queryClient = useQueryClient();
  const starting = useIsMutating({ mutationKey: STACK_ACTION_KEY }) > 0;
  const { data: deploys = [] } = useStackDeploys(stackName, true, starting);
  const latest = deploys[0];
  const inFlight = !!latest && DEPLOY_IN_FLIGHT.has(latest.status);
  const [shownId, setShownId] = useState<string | null>(null);
  const [closedId, setClosedId] = useState<string | null>(null);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const logRef = useRef<HTMLPreElement>(null);

  // A newly started deploy takes the panel over; a closed one stays closed.
  if (inFlight && latest.id !== shownId && latest.id !== closedId) setShownId(latest.id);

  const record = deploys.find((d) => d.id === shownId);
  const output = useDeployOutput(record ? stackName : null, record?.id ?? null);
  const running = !!record && DEPLOY_IN_FLIGHT.has(record.status) && !output.ended;

  // The stack list and detail only learn the deploy ended when something refreshes them.
  useEffect(() => {
    if (output.ended) {
      void queryClient.invalidateQueries({ queryKey: ['stack-deploys'] });
      void queryClient.invalidateQueries({ queryKey: ['stacks'] });
    }
  }, [output.ended, queryClient]);

  useEffect(() => {
    const el = logRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [output.text]);

  if (!record) return null;
  const state = output.state;
  const shownStatus = state?.finished ? state.status : record.status;

  return (
    <section aria-label={t('deployOutput.title')} className="rounded-lg border border-border bg-card">
      <PanelHeader
        record={{ ...record, status: shownStatus }}
        running={running}
        onCancel={() => setConfirmOpen(true)}
        onClose={() => {
          setClosedId(record.id);
          setShownId(null);
        }}
      />
      {state?.notice && (
        <p className="border-b border-border px-4 py-2 text-xs text-muted-foreground">
          {t(`deployOutput.notice.${state.notice}`)}
        </p>
      )}
      {output.truncated && <p className="px-4 pt-2 text-xs text-muted-foreground">{t('deployOutput.truncated')}</p>}
      {output.unavailable ? (
        <p className="px-4 py-3 text-sm text-muted-foreground">{t('deployOutput.unavailable')}</p>
      ) : (
        <pre
          ref={logRef}
          role="log"
          aria-live="polite"
          aria-label={t('deployOutput.logLabel')}
          className="max-h-[320px] min-h-[120px] overflow-auto px-4 py-3 font-mono text-xs break-words whitespace-pre-wrap text-foreground"
        >
          {output.text || t('deployOutput.waiting')}
        </pre>
      )}
      {shownStatus === 'cancelled' && (
        <p className="border-t border-border px-4 py-2 text-sm text-muted-foreground">
          {t('deployOutput.cancelledBy', { user: state?.cancelledBy || record.actor })}
        </p>
      )}
      {shownStatus === 'failed' && (
        <div role="alert" className="flex items-center gap-2 border-t border-border px-4 py-2 text-sm">
          <span className="font-medium text-destructive">{t('deployOutput.failedTitle')}</span>
          <StatusError
            error={record.errorDetail || t('deployOutput.failedNoDetail')}
            title={t('deployOutput.failedTitle')}
          />
        </div>
      )}
      <CancelDeployDialog
        open={confirmOpen}
        stackName={stackName}
        deployId={record.id}
        onOpenChange={setConfirmOpen}
        onSuccess={() => setConfirmOpen(false)}
      />
    </section>
  );
}
