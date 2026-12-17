// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { FormField } from '@resources/components/ui/FormField';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Select, type SelectOption } from '@resources/components/ui/Select';
import {
  HOOK_AFTER_WHEN,
  HOOK_MAX_TIMEOUT_SECONDS,
  HOOK_ON_FAILURE_MODES,
  type DeployHooks,
  type DeployHooksView,
  type HookAfterWhen,
  type HookOnFailure,
  type HookWorkflowChoice,
} from '@resources/types/stack-hooks';

type DeployHooksFormProps = {
  view: DeployHooksView;
  workflows: HookWorkflowChoice[];
  /** Whether the caller may set hooks and pick the workflow: stacks.hooks.manage, workflows.view and workflows.run. */
  canEdit: boolean;
  saving: boolean;
  onSave: (hooks: DeployHooks) => void;
};

function workflowOptions(
  workflows: HookWorkflowChoice[],
  currentId: string,
  currentName: string,
  none: string,
): SelectOption[] {
  const options: SelectOption[] = [{ value: '', label: none }];
  for (const w of workflows) options.push({ value: w.id, label: w.name });
  // Without the right to list workflows the list is empty, but the saved choice must still read as itself.
  if (currentId && !workflows.some((w) => w.id === currentId)) {
    options.push({ value: currentId, label: currentName || currentId });
  }
  return options;
}

/** The timeout is typed in minutes and stored in seconds; null is a value the server would refuse. */
function secondsOf(minutes: number | null): number | null {
  if (minutes === null) return null;
  const seconds = Math.round(minutes * 60);
  return Number.isFinite(seconds) && seconds >= 1 && seconds <= HOOK_MAX_TIMEOUT_SECONDS ? seconds : null;
}

export function DeployHooksForm({ view, workflows, canEdit, saving, onSave }: DeployHooksFormProps) {
  const { t } = useTranslation('stacks');
  const [draft, setDraft] = useState<DeployHooks>({
    beforeWorkflowId: view.beforeWorkflowId,
    beforeTimeoutSeconds: view.beforeTimeoutSeconds,
    beforeOnFailure: view.beforeOnFailure,
    afterWorkflowId: view.afterWorkflowId,
    afterWhen: view.afterWhen,
  });
  const [minutes, setMinutes] = useState<number | null>(view.beforeTimeoutSeconds / 60);
  const seconds = secondsOf(minutes);
  const editable = canEdit && view.available;

  const failureOptions: SelectOption[] = HOOK_ON_FAILURE_MODES.map((mode) => ({
    value: mode,
    label: t(`hooks.before.${mode}`),
  }));
  const whenOptions: SelectOption[] = HOOK_AFTER_WHEN.map((option) => ({
    value: option,
    label: t(`hooks.after.${option}`),
  }));

  return (
    <div className="space-y-6">
      <section className="mc-glass space-y-3 rounded-lg p-4">
        <div>
          <h4 className="text-sm font-medium">{t('hooks.before.title')}</h4>
          <p className="text-xs text-muted-foreground">{t('hooks.before.description')}</p>
        </div>
        <FormField label={t('hooks.before.workflow')}>
          <Select
            ariaLabel={t('hooks.before.workflow')}
            value={draft.beforeWorkflowId}
            disabled={!editable}
            options={workflowOptions(workflows, draft.beforeWorkflowId, view.beforeWorkflowName, t('hooks.none'))}
            onChange={(beforeWorkflowId) => setDraft({ ...draft, beforeWorkflowId })}
          />
        </FormField>
        <FormField label={t('hooks.before.timeout')} htmlFor="hook-timeout" description={t('hooks.before.timeoutHelp')}>
          <NumberInput
            id="hook-timeout"
            nullable
            // A value past the limit stays visible and disables Save, instead of being clamped away.
            allowOutOfRange
            min={0.1}
            max={HOOK_MAX_TIMEOUT_SECONDS / 60}
            step={0.5}
            className="w-40"
            value={minutes}
            disabled={!editable}
            aria-invalid={seconds === null}
            onChange={setMinutes}
          />
        </FormField>
        <FormField label={t('hooks.before.onFailure')}>
          <Select
            ariaLabel={t('hooks.before.onFailure')}
            value={draft.beforeOnFailure}
            disabled={!editable}
            searchable={false}
            options={failureOptions}
            onChange={(beforeOnFailure) => setDraft({ ...draft, beforeOnFailure: beforeOnFailure as HookOnFailure })}
          />
        </FormField>
      </section>

      <section className="mc-glass space-y-3 rounded-lg p-4">
        <div>
          <h4 className="text-sm font-medium">{t('hooks.after.title')}</h4>
          <p className="text-xs text-muted-foreground">{t('hooks.after.description')}</p>
        </div>
        <FormField label={t('hooks.after.workflow')}>
          <Select
            ariaLabel={t('hooks.after.workflow')}
            value={draft.afterWorkflowId}
            disabled={!editable}
            options={workflowOptions(workflows, draft.afterWorkflowId, view.afterWorkflowName, t('hooks.none'))}
            onChange={(afterWorkflowId) => setDraft({ ...draft, afterWorkflowId })}
          />
        </FormField>
        <FormField label={t('hooks.after.when')}>
          <Select
            ariaLabel={t('hooks.after.when')}
            value={draft.afterWhen}
            disabled={!editable}
            searchable={false}
            options={whenOptions}
            onChange={(afterWhen) => setDraft({ ...draft, afterWhen: afterWhen as HookAfterWhen })}
          />
        </FormField>
      </section>

      <Button
        permission={PERM.STACKS_HOOKS_MANAGE}
        disabled={!editable || seconds === null || saving}
        onClick={() => seconds !== null && onSave({ ...draft, beforeTimeoutSeconds: seconds })}
      >
        {t('hooks.save')}
      </Button>
    </div>
  );
}
