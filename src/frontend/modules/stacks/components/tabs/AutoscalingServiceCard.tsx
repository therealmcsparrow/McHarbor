// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { FormField } from '@resources/components/ui/FormField';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Switch } from '@resources/components/ui/Switch';
import { StatusError } from '@resources/components/ui/StatusError';
import { timeAgo } from '@resources/utils/format';
import {
  AUTOSCALE_MAX_CPU,
  AUTOSCALE_MAX_MEMORY,
  AUTOSCALE_MAX_REPLICAS,
  AUTOSCALE_MAX_RPS,
  cooldownSeconds,
  policyProblem,
  type AutoscalePolicy,
  type AutoscaleServiceView,
} from '@resources/types/stack-autoscale';

type AutoscalingServiceCardProps = {
  service: AutoscaleServiceView;
  saving: boolean;
  onSave: (policy: AutoscalePolicy) => void;
};

/** A decision the server stores as a bare code reads in the viewer's language; a scale note is data and shows as sent. */
function decisionText(raw: string, t: (key: string) => string): string {
  return /^[a-z_]+$/.test(raw) ? t(`autoscaling.decision.${raw}`) : raw;
}

/** A refusal or a failed scale needs the operator; everything else is a routine note. */
function isFailure(raw: string): boolean {
  return raw.startsWith('refused_') || raw === 'scale_failed' || raw === 'service_missing';
}

export function AutoscalingServiceCard({ service, saving, onSave }: AutoscalingServiceCardProps) {
  const { t } = useTranslation('stacks');
  const [draft, setDraft] = useState<AutoscalePolicy>(service.policy);
  const [upMinutes, setUpMinutes] = useState<number | null>(service.policy.scaleUpCooldownSeconds / 60);
  const [downMinutes, setDownMinutes] = useState<number | null>(service.policy.scaleDownCooldownSeconds / 60);
  const up = cooldownSeconds(upMinutes);
  const down = cooldownSeconds(downMinutes);
  const refused = service.refusal !== '';
  const problem = policyProblem(draft);
  const canSave = up !== null && down !== null && problem === null && !(refused && draft.enabled) && !saving;
  const patch = (changes: Partial<AutoscalePolicy>) => setDraft({ ...draft, ...changes });
  const id = (field: string) => `autoscale-${service.name}-${field}`;

  return (
    <section className="mc-glass space-y-4 rounded-lg p-4" aria-label={service.name}>
      <div className="flex items-center justify-between gap-3">
        <h4 className="font-mono text-sm font-medium">{service.name}</h4>
        <div className="flex items-center gap-2">
          <span className="text-xs text-muted-foreground">{t('autoscaling.enabled')}</span>
          <Switch
            aria-label={t('autoscaling.enabledFor', { service: service.name })}
            checked={draft.enabled}
            disabled={refused && !draft.enabled}
            onCheckedChange={(enabled) => patch({ enabled })}
          />
        </div>
      </div>

      {refused && (
        <p className="text-sm text-warning" role="note">
          {t(`autoscaling.refusal.${service.refusal}`)}
        </p>
      )}

      <div className="grid gap-3 sm:grid-cols-2">
        <FormField label={t('autoscaling.min')} htmlFor={id('min')}>
          <NumberInput
            id={id('min')}
            min={1}
            max={AUTOSCALE_MAX_REPLICAS}
            className="w-32"
            value={draft.minReplicas}
            disabled={refused && !draft.enabled}
            onChange={(minReplicas) => patch({ minReplicas })}
          />
        </FormField>
        <FormField label={t('autoscaling.max')} htmlFor={id('max')}>
          <NumberInput
            id={id('max')}
            min={1}
            max={AUTOSCALE_MAX_REPLICAS}
            className="w-32"
            value={draft.maxReplicas}
            disabled={refused && !draft.enabled}
            onChange={(maxReplicas) => patch({ maxReplicas })}
          />
        </FormField>
        <FormField label={t('autoscaling.cpu')} htmlFor={id('cpu')} description={t('autoscaling.cpuHelp')}>
          <NumberInput
            id={id('cpu')}
            min={0}
            max={AUTOSCALE_MAX_CPU}
            className="w-32"
            value={draft.cpuTarget}
            disabled={refused && !draft.enabled}
            onChange={(cpuTarget) => patch({ cpuTarget })}
          />
        </FormField>
        <FormField label={t('autoscaling.memory')} htmlFor={id('memory')} description={t('autoscaling.memoryHelp')}>
          <NumberInput
            id={id('memory')}
            min={0}
            max={AUTOSCALE_MAX_MEMORY}
            className="w-32"
            value={draft.memoryTarget}
            disabled={refused && !draft.enabled}
            onChange={(memoryTarget) => patch({ memoryTarget })}
          />
        </FormField>
        <FormField label={t('autoscaling.rps')} htmlFor={id('rps')} description={t('autoscaling.rpsHelp')}>
          <NumberInput
            id={id('rps')}
            min={0}
            max={AUTOSCALE_MAX_RPS}
            className="w-32"
            value={draft.rpsTarget}
            disabled={refused && !draft.enabled}
            onChange={(rpsTarget) => patch({ rpsTarget })}
          />
        </FormField>
      </div>

      <div className="grid gap-3 sm:grid-cols-2">
        <FormField label={t('autoscaling.upCooldown')} htmlFor={id('up')} description={t('autoscaling.cooldownHelp')}>
          <NumberInput
            id={id('up')}
            nullable
            allowOutOfRange
            min={0.2}
            max={1440}
            step={0.5}
            className="w-32"
            value={upMinutes}
            aria-invalid={up === null}
            disabled={refused && !draft.enabled}
            onChange={setUpMinutes}
          />
        </FormField>
        <FormField label={t('autoscaling.downCooldown')} htmlFor={id('down')}>
          <NumberInput
            id={id('down')}
            nullable
            allowOutOfRange
            min={0.2}
            max={1440}
            step={0.5}
            className="w-32"
            value={downMinutes}
            aria-invalid={down === null}
            disabled={refused && !draft.enabled}
            onChange={setDownMinutes}
          />
        </FormField>
      </div>

      {service.ingressNotice !== '' && draft.rpsTarget > 0 && (
        <p className="text-xs text-warning" role="note">
          {t(`autoscaling.notice.${service.ingressNotice}`)}
        </p>
      )}
      {problem === 'bounds' && <p className="text-xs text-destructive">{t('autoscaling.problem.bounds')}</p>}
      {problem === 'targets' && <p className="text-xs text-destructive">{t('autoscaling.problem.targets')}</p>}

      <div className="flex flex-wrap items-center justify-between gap-3">
        <Button
          permission={PERM.STACKS_AUTOSCALE_MANAGE}
          disabled={!canSave}
          onClick={() =>
            up !== null &&
            down !== null &&
            onSave({ ...draft, scaleUpCooldownSeconds: up, scaleDownCooldownSeconds: down })
          }
        >
          {t('autoscaling.save')}
        </Button>
        <div className="flex items-center gap-2 text-xs text-muted-foreground">
          {service.ingressError && <StatusError error={service.ingressError} title={t('autoscaling.ingressError')} />}
          {service.lastScaledAt && <span>{t('autoscaling.lastScaled', { when: timeAgo(service.lastScaledAt) })}</span>}
          {service.lastDecision && isFailure(service.lastDecision) && (
            <StatusError error={decisionText(service.lastDecision, t)} title={t('autoscaling.lastDecision')} />
          )}
          {service.lastDecision && !isFailure(service.lastDecision) && (
            <span>{t('autoscaling.lastDecisionIs', { decision: decisionText(service.lastDecision, t) })}</span>
          )}
        </div>
      </div>
    </section>
  );
}
