// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Switch } from '@resources/components/ui/Switch';
import {
  SLEEP_MAX_HOLD_SECONDS,
  SLEEP_MAX_IDLE_MINUTES,
  SLEEP_MIN_HOLD_SECONDS,
  SLEEP_MIN_IDLE_MINUTES,
  sleepProblem,
  type SleepPolicy,
  type SleepView,
} from '@resources/types/stack-sleep';

type SleepPolicyFormProps = {
  view: SleepView;
  saving: boolean;
  onSave: (policy: SleepPolicy) => void;
};

export function SleepPolicyForm({ view, saving, onSave }: SleepPolicyFormProps) {
  const { t } = useTranslation('stacks');
  const [draft, setDraft] = useState<SleepPolicy>({
    stackName: view.stackName,
    enabled: view.enabled,
    idleMinutes: view.idleMinutes,
    holdSeconds: view.holdSeconds,
    wakeUrl: view.wakeUrl,
  });
  // Turning sleep on needs a route and the plugin; turning it off is always allowed.
  const blocked = view.self || !view.ingressAvailable || view.hosts.length === 0;
  const problem = sleepProblem(draft, view.defaultWakeUrl);
  const canSave = problem === null && !(blocked && draft.enabled) && !saving;
  const patch = (changes: Partial<SleepPolicy>) => setDraft({ ...draft, ...changes });

  return (
    <section className="mc-glass space-y-4 rounded-lg p-4" aria-label={t('sleep.policy')}>
      <div className="flex items-center justify-between gap-3">
        <h4 className="text-sm font-medium">{t('sleep.policy')}</h4>
        <div className="flex items-center gap-2">
          <span className="text-xs text-muted-foreground">{t('sleep.enabled')}</span>
          <Switch
            aria-label={t('sleep.enabledFor', { stack: view.stackName })}
            checked={draft.enabled}
            disabled={blocked && !draft.enabled}
            onCheckedChange={(enabled) => patch({ enabled })}
          />
        </div>
      </div>

      <div className="grid gap-3 sm:grid-cols-2">
        <FormField label={t('sleep.idle')} htmlFor="sleep-idle" description={t('sleep.idleHelp')}>
          <NumberInput
            id="sleep-idle"
            allowOutOfRange
            min={SLEEP_MIN_IDLE_MINUTES}
            max={SLEEP_MAX_IDLE_MINUTES}
            className="w-32"
            value={draft.idleMinutes}
            aria-invalid={problem === 'idle'}
            onChange={(idleMinutes) => patch({ idleMinutes })}
          />
        </FormField>
        <FormField label={t('sleep.hold')} htmlFor="sleep-hold" description={t('sleep.holdHelp')}>
          <NumberInput
            id="sleep-hold"
            allowOutOfRange
            min={SLEEP_MIN_HOLD_SECONDS}
            max={SLEEP_MAX_HOLD_SECONDS}
            className="w-32"
            value={draft.holdSeconds}
            aria-invalid={problem === 'hold'}
            onChange={(holdSeconds) => patch({ holdSeconds })}
          />
        </FormField>
      </div>

      <FormField
        label={t('sleep.wakeUrl')}
        htmlFor="sleep-wake-url"
        description={
          view.defaultWakeUrl !== ''
            ? t('sleep.wakeUrlHelpDefault', { fallback: view.defaultWakeUrl })
            : t('sleep.wakeUrlHelp')
        }
      >
        <Input
          id="sleep-wake-url"
          className="max-w-md font-mono"
          value={draft.wakeUrl}
          aria-invalid={problem === 'wakeUrl'}
          onChange={(e) => patch({ wakeUrl: e.target.value })}
        />
      </FormField>

      {problem !== null && <p className="text-xs text-destructive">{t(`sleep.problem.${problem}`)}</p>}

      <Button permission={PERM.STACKS_SLEEP_MANAGE} disabled={!canSave} onClick={() => onSave(draft)}>
        {t('sleep.save')}
      </Button>
    </section>
  );
}
