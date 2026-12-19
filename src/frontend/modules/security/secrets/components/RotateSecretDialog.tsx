// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { Spinner } from '@resources/components/ui/Spinner';
import { PERM } from '@core/auth/permissionKeys';
import { usePermission } from '@core/auth/usePermission';
import {
  useApplySecret,
  useGenerateSecretValue,
  useRollbackSecret,
  useRotateSecret,
  useSecretImpact,
} from '@resources/hooks/useSecrets';
import type { Secret, SecretApplyResult, SecretApplyStatus } from '../types';
import { RotateImpactList, resourceKey, rotateEffect } from './RotateImpactList';

type Step = 'value' | 'impact' | 'confirm' | 'done';

type RotateSecretDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  secret: Secret | null;
  /** Called after a rotation that left something running the old value, so the banner can say so. */
  onRotatedWithStale?: (secret: Secret) => void;
};

/**
 * One decision instead of three screens: the new value, what it affects (restarts are
 * pre-selected), then confirm. It runs the existing routes in order — PUT the value
 * (secrets.manage), then apply to the chosen rows (secrets.apply) — and reports each row.
 */
export function RotateSecretDialog({
  open: isOpen,
  onOpenChange,
  secret,
  onRotatedWithStale,
}: RotateSecretDialogProps) {
  const { t } = useTranslation('secrets');
  const canApply = usePermission(PERM.SECRETS_APPLY);
  const rotate = useRotateSecret();
  const apply = useApplySecret();
  const rollback = useRollbackSecret();
  const generate = useGenerateSecretValue();
  const { data: impact, isLoading } = useSecretImpact(isOpen ? (secret?.id ?? null) : null);

  const valueId = useId();
  const [step, setStep] = useState<Step>('value');
  const [value, setValue] = useState('');
  const [selected, setSelected] = useState<string[]>([]);
  const [results, setResults] = useState<SecretApplyResult[]>([]);
  const [seed, setSeed] = useState<{ open: boolean; impact: typeof impact }>({ open: false, impact: undefined });
  const resources = useMemo(() => impact?.resources ?? [], [impact]);
  if (seed.open !== isOpen || seed.impact !== impact) {
    setSeed({ open: isOpen, impact });
    if (!isOpen) {
      setStep('value');
      setValue('');
      setResults([]);
    } else if (step === 'value') {
      setSelected(canApply ? resources.filter((r) => rotateEffect(r) === 'restarts').map(resourceKey) : []);
    }
  }

  const statuses = useMemo(() => {
    const map: Record<string, SecretApplyStatus> = {};
    for (const result of results) map[resourceKey(result)] = result.status;
    return map;
  }, [results]);
  const failed = results.filter((r) => r.status === 'failed');
  const busy = rotate.isPending || apply.isPending || rollback.isPending;
  const targets = resources
    .filter((r) => selected.includes(resourceKey(r)))
    .map((r) => ({ resourceType: r.resourceType, resourceId: r.resourceId }));

  const applyTo = (id: string, onDone: (res: SecretApplyResult[]) => void) =>
    apply.mutate({ id, resources: targets }, { onSuccess: onDone });

  const handleConfirm = () => {
    if (!secret || busy) return;
    rotate.mutate(
      { id: secret.id, value },
      {
        onSuccess: () => {
          if (targets.length === 0) {
            setStep('done');
            if (resources.some((r) => rotateEffect(r) === 'restarts')) onRotatedWithStale?.(secret);
            return;
          }
          applyTo(secret.id, (res) => {
            setResults(res);
            setStep('done');
            if (res.some((r) => r.status === 'failed')) onRotatedWithStale?.(secret);
          });
        },
      },
    );
  };

  const handleRollback = () => {
    if (!secret || busy) return;
    rollback.mutate({ id: secret.id, version: secret.version }, { onSuccess: () => applyTo(secret.id, setResults) });
  };

  const restartCount = selected.length;

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t('vaultUx.rotate.title', { name: secret?.name ?? '' })}</DialogTitle>
          <DialogDescription>{t(`vaultUx.rotate.step.${step}`)}</DialogDescription>
        </DialogHeader>

        {step === 'value' && (
          <FormField label={t('vaultUx.rotate.newValue')} htmlFor={valueId}>
            <div className="flex gap-2">
              <Input
                id={valueId}
                type="password"
                variant="outline"
                autoComplete="new-password"
                value={value}
                onChange={(e) => setValue(e.target.value)}
              />
              <Button
                variant="outline"
                disabled={generate.isPending}
                onClick={() => generate.mutate(undefined, { onSuccess: setValue })}
              >
                {t('vaultUx.rotate.generate')}
              </Button>
            </div>
          </FormField>
        )}

        {step === 'impact' &&
          (isLoading ? (
            <div className="flex justify-center py-6">
              <Spinner />
            </div>
          ) : resources.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t('impact.empty')}</p>
          ) : (
            <div className="space-y-2">
              {!canApply && (
                <Alert variant="info" title={t('vaultUx.rotate.applyDeniedTitle')}>
                  {t('vaultUx.rotate.applyDenied', { permission: PERM.SECRETS_APPLY })}
                </Alert>
              )}
              <RotateImpactList
                resources={resources}
                selected={selected}
                selectable={canApply}
                statuses={statuses}
                onToggle={(key, next) => setSelected((cur) => (next ? [...cur, key] : cur.filter((k) => k !== key)))}
              />
            </div>
          ))}

        {step === 'confirm' && (
          <p className="text-sm">
            {t('vaultUx.rotate.summary', {
              name: secret?.name ?? '',
              version: (secret?.version ?? 0) + 1,
              count: restartCount,
            })}
          </p>
        )}

        {step === 'done' && (
          <div className="space-y-2">
            {failed.length > 0 ? (
              <Alert variant="destructive" title={t('apply.failedTitle')}>
                {t('vaultUx.rotate.failedBody', { count: failed.length })}
              </Alert>
            ) : (
              <p className="text-sm text-muted-foreground">{t('vaultUx.rotate.doneBody')}</p>
            )}
            {results.length > 0 && (
              <RotateImpactList
                resources={resources}
                selected={selected}
                selectable={false}
                statuses={statuses}
                onToggle={() => {}}
              />
            )}
          </div>
        )}

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {step === 'done' ? t('actions.close', { ns: 'common' }) : t('actions.cancel', { ns: 'common' })}
          </Button>
          {step === 'value' && (
            <Button permission={PERM.SECRETS_MANAGE} disabled={value.trim() === ''} onClick={() => setStep('impact')}>
              {t('vaultUx.rotate.next')}
            </Button>
          )}
          {step === 'impact' && (
            <Button disabled={isLoading} onClick={() => setStep('confirm')}>
              {t('vaultUx.rotate.next')}
            </Button>
          )}
          {step === 'confirm' && (
            <Button permission={PERM.SECRETS_MANAGE} disabled={busy} onClick={handleConfirm}>
              {restartCount > 0 ? t('vaultUx.rotate.submitApply', { count: restartCount }) : t('rotate.submit')}
            </Button>
          )}
          {step === 'done' && failed.length > 0 && (
            <Button permission={PERM.SECRETS_MANAGE} variant="destructive" disabled={busy} onClick={handleRollback}>
              {t('vaultUx.rotate.rollback')}
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
