// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { useSaveSleepPolicy, useStackDeploys, useStackSleep, useWakeStack } from '@resources/hooks/useStacks';
import type { SleepState, SleepView } from '@resources/types/stack-sleep';
import { timeAgo } from '@resources/utils/format';
import { SleepPolicyForm } from './SleepPolicyForm';

type SleepTabProps = { stackName: string };

const STATE_VARIANT: Record<SleepState, 'success' | 'secondary' | 'warning'> = {
  awake: 'success',
  asleep: 'secondary',
  waking: 'warning',
};

/** A condition the server stores as a bare code reads in the viewer's language; anything else is a cause and shows as sent. */
function isNote(raw: string): boolean {
  return /^[a-z_]+$/.test(raw);
}

function SleepStatus({ view, stackName }: { view: SleepView; stackName: string }) {
  const { t } = useTranslation('stacks');
  const wake = useWakeStack();
  return (
    <section className="mc-glass space-y-3 rounded-lg p-4" aria-label={t('sleep.status')}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <h4 className="text-sm font-medium">{t('sleep.status')}</h4>
          <Badge variant={STATE_VARIANT[view.state]}>{t(`sleep.state.${view.state}`)}</Badge>
        </div>
        <Button
          variant="outline"
          size="sm"
          permission={PERM.STACKS_SLEEP_MANAGE}
          disabled={view.state === 'awake' || wake.isPending}
          onClick={() => wake.mutate(stackName)}
        >
          {t('sleep.wake')}
        </Button>
      </div>
      <div className="grid gap-1 text-xs text-muted-foreground sm:grid-cols-3">
        <span>
          {view.lastRequestAt ? t('sleep.lastRequest', { when: timeAgo(view.lastRequestAt) }) : t('sleep.noRequest')}
        </span>
        {view.sleptAt && <span>{t('sleep.sleptAt', { when: timeAgo(view.sleptAt) })}</span>}
        {view.wokeAt && <span>{t('sleep.wokeAt', { when: timeAgo(view.wokeAt) })}</span>}
      </div>
      {view.self && (
        <p className="text-sm text-warning" role="note">
          {t('sleep.self')}
        </p>
      )}
      {!view.self && !view.ingressAvailable && (
        <p className="text-sm text-warning" role="note">
          {t('sleep.noIngress')}
        </p>
      )}
      {!view.self && view.ingressAvailable && view.hosts.length === 0 && (
        <p className="text-sm text-warning" role="note">
          {t('sleep.noHosts')}
        </p>
      )}
      {view.hosts.length > 0 && (
        <p className="text-xs text-muted-foreground">
          {t('sleep.hosts')}: <span className="font-mono">{view.hosts.join(', ')}</span>
        </p>
      )}
      {view.lastError !== '' && isNote(view.lastError) && (
        <p className="text-xs text-warning" role="note">
          {t(`sleep.note.${view.lastError}`)}
        </p>
      )}
      {view.lastError !== '' && !isNote(view.lastError) && (
        <div className="flex items-center gap-2 text-xs text-muted-foreground">
          <span>{t('sleep.lastError')}</span>
          <StatusError error={view.lastError} title={t('sleep.lastError')} />
        </div>
      )}
    </section>
  );
}

/** The sleeps and wakes on the stack history, newest first. */
function SleepHistory({ stackName }: SleepTabProps) {
  const { t } = useTranslation('stacks');
  const { data: deploys = [] } = useStackDeploys(stackName);
  const rows = deploys.filter((d) => d.action === 'sleep' || d.action === 'wake');
  if (rows.length === 0) {
    return <p className="py-6 text-center text-sm text-muted-foreground">{t('sleep.history.empty')}</p>;
  }
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-sm">
        <thead>
          <tr className="border-b border-border text-xs text-muted-foreground">
            <th className="px-2 py-2 font-medium">{t('hooks.history.when')}</th>
            <th className="px-2 py-2 font-medium">{t('hooks.history.action')}</th>
            <th className="px-2 py-2 font-medium">{t('hooks.history.actor')}</th>
            <th className="px-2 py-2 font-medium">{t('hooks.history.status')}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.id} className="border-b border-border/50 align-top">
              <td className="px-2 py-2 text-muted-foreground">{timeAgo(r.startedAt)}</td>
              <td className="px-2 py-2">
                {t(`hooks.history.actions.${r.action}`)}
                {r.detail && <span className="block text-xs text-muted-foreground">{r.detail}</span>}
              </td>
              <td className="px-2 py-2 text-muted-foreground">{r.actor}</td>
              <td className="px-2 py-2">
                <div className="flex items-center gap-1">
                  <Badge
                    variant={r.status === 'succeeded' ? 'success' : r.status === 'failed' ? 'destructive' : 'secondary'}
                  >
                    {t(`hooks.history.statusLabel.${r.status}`)}
                  </Badge>
                  {r.status === 'failed' && r.errorDetail !== '' && (
                    <StatusError error={r.errorDetail} title={t('sleep.history.failedTitle')} />
                  )}
                </div>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function SleepTab({ stackName }: SleepTabProps) {
  const { t } = useTranslation('stacks');
  const { data: view, isLoading } = useStackSleep(stackName);
  const save = useSaveSleepPolicy();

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
        <h3 className="text-sm font-medium">{t('sleep.title')}</h3>
        <p className="text-xs text-muted-foreground">{t('sleep.description')}</p>
      </div>
      <SleepStatus view={view} stackName={stackName} />
      <SleepPolicyForm
        // The draft restarts from what the server saved, so a rejected value never lingers after a save.
        key={`${view.enabled}:${view.idleMinutes}:${view.holdSeconds}:${view.wakeUrl}`}
        view={view}
        saving={save.isPending}
        onSave={(policy) => save.mutate(policy)}
      />
      <div className="space-y-2">
        <h3 className="text-sm font-medium">{t('sleep.history.title')}</h3>
        <SleepHistory stackName={stackName} />
      </div>
    </div>
  );
}
