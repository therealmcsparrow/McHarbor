// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { StatusError } from '@resources/components/ui/StatusError';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@resources/components/ui/Table';
import { cn } from '@resources/utils/cn';
import { kindLabel, type ConfigPlan, type ConfigStep, type ConfigStepAction } from '../hooks/useConfigSync';

const ACTION_VARIANT: Record<ConfigStepAction, 'success' | 'info' | 'destructive' | 'secondary' | 'warning'> = {
  create: 'success',
  change: 'info',
  delete: 'destructive',
  unmanaged: 'secondary',
  invalid: 'warning',
  readonly: 'secondary',
};

function StepDetail({ step }: { step: ConfigStep }) {
  const { t } = useTranslation('configsync');
  const applicable = step.action === 'create' || step.action === 'change' || step.action === 'delete';
  return (
    <div className="space-y-1">
      {step.reason && (
        <div className="flex items-center gap-2">
          <span>
            {t(`plan.reason.${step.reason}`)}
            {step.field && <span className="ml-1 font-mono text-xs text-muted-foreground">{step.field}</span>}
          </span>
          <StatusError error={step.detail} />
        </div>
      )}
      {step.diff && step.diff.length > 0 && (
        <p className="font-mono text-xs break-words text-muted-foreground">
          {t('plan.fields', { fields: step.diff.map((d) => d.path).join(', ') })}
        </p>
      )}
      {step.widens && <Badge variant="warning">{t('plan.widens')}</Badge>}
      {applicable && (step.alsoRequires ?? []).length > 0 && (
        <p className="text-xs text-muted-foreground">
          {t('plan.alsoRequires', { permissions: (step.alsoRequires ?? []).join(', ') })}
        </p>
      )}
      {applicable && !step.allowed && step.permission && (
        <Badge variant="outline">{t('plan.denied', { permission: step.permission })}</Badge>
      )}
    </div>
  );
}

/**
 * ConfigPlanTable lists every step of an import plan. A step the caller lacks
 * the kind's key for stays visible, dimmed and marked with the key, because
 * apply skips it rather than failing on it.
 */
export function ConfigPlanTable({ plan }: { plan: ConfigPlan }) {
  const { t } = useTranslation('configsync');
  const s = plan.summary;
  return (
    <div className="space-y-3">
      <p className="text-sm text-foreground">
        {t('plan.summary', {
          create: s.create,
          change: s.change,
          delete: s.delete,
          unmanaged: s.unmanaged,
          invalid: s.invalid,
        })}
      </p>
      {(s.widening ?? 0) > 0 && (
        <output className="block text-sm font-medium text-warning">
          {t('plan.wideningSummary', { widening: s.widening })}
        </output>
      )}
      {plan.skippedKinds.map((k) => (
        <p key={k.kind} className="text-sm text-muted-foreground">
          {t('plan.skippedKind', { kind: kindLabel(t, k.kind), permission: k.permission })}
        </p>
      ))}
      {(plan.warnings ?? []).map((w) => (
        <output key={`${w.kind}:${w.name}:${w.secret ?? ''}`} className="block text-sm text-warning">
          {t('plan.secretMissing', {
            kind: kindLabel(t, w.kind),
            name: w.name,
            field: w.field ?? '',
            secret: w.secret ?? '',
          })}
        </output>
      ))}
      {plan.steps.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('plan.empty')}</p>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('plan.columns.action')}</TableHead>
              <TableHead>{t('plan.columns.kind')}</TableHead>
              <TableHead>{t('plan.columns.name')}</TableHead>
              <TableHead>{t('plan.columns.detail')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {plan.steps.map((step) => {
              const denied =
                !step.allowed && (step.action === 'create' || step.action === 'change' || step.action === 'delete');
              return (
                <TableRow
                  key={`${step.action}:${step.kind}:${step.name}:${step.id ?? ''}`}
                  aria-disabled={denied || undefined}
                  className={cn(denied && 'opacity-60')}
                >
                  <TableCell>
                    <Badge variant={ACTION_VARIANT[step.action]}>{t(`plan.action.${step.action}`)}</Badge>
                  </TableCell>
                  <TableCell>{kindLabel(t, step.kind)}</TableCell>
                  <TableCell className="font-mono text-xs">{step.name}</TableCell>
                  <TableCell>
                    <StepDetail step={step} />
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      )}
    </div>
  );
}
