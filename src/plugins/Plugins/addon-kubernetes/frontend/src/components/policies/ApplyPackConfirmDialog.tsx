// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { useApplyPolicy } from '../../hooks/usePolicies';
import { KUBE_PERM } from '../../permissions';
import type { PolicyPreview, PolicyRequest } from '../../policy-types';
import { DenyPackWarning } from './DenyPackWarning';

type Props = {
  preview: PolicyPreview;
  params?: Record<string, string>;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
  /** Pre-fills the typed namespace, as a test does to reach the confirm. */
  initialTyped?: string;
};

/**
 * Confirms a previewed pack. Enforcing over violating pods and every default-deny are the
 * destructive cases: the namespace has to be typed, and the request acknowledges what it was
 * shown. The preview's token goes along, so the server refuses if anything moved since.
 */
export function ApplyPackConfirmDialog({ preview, params, open: isOpen, onOpenChange, onSuccess, initialTyped = '' }: Props) {
  const { t } = useTranslation('kubernetes');
  const apply = useApplyPolicy();
  const [typed, setTyped] = useState(initialTyped);
  const typedId = useId();
  const reasonId = useId();
  const packName = t(`policies.packs.${preview.pack}.name`);
  const destructive = preview.needsAcknowledge || preview.enforces !== undefined || preview.kind === 'netpol';
  const typedOk = !preview.needsAcknowledge || typed === preview.namespace;

  const variables: PolicyRequest = {
    namespace: preview.namespace,
    pack: preview.pack,
    previewToken: preview.token,
    ...(params ? { params } : {}),
    ...(preview.needsAcknowledge ? { acknowledgeViolations: true, confirmNamespace: typed } : {}),
  };

  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('policies.confirm.title', { pack: packName, namespace: preview.namespace })}
      description={t('policies.confirm.description')}
      confirmLabel={t('policies.confirm.confirm')}
      variant={preview.needsAcknowledge ? 'destructive' : destructive ? 'caution' : 'default'}
      permission={KUBE_PERM.POLICY_MANAGE}
      mutation={apply}
      variables={variables}
      blocked={preview.refused}
      disabled={!typedOk}
      confirmDescribedBy={!typedOk ? reasonId : undefined}
      onSuccess={onSuccess}
    >
      <div className="flex flex-col gap-3 text-sm">
        {preview.refused && (
          <Alert variant="destructive" description={t('policies.confirm.refused', { namespace: preview.namespace })} />
        )}
        {preview.denies && <DenyPackWarning preview={preview} />}
        {preview.labels && (
          <div className="flex flex-col gap-1">
            <p className="font-medium">{t('policies.confirm.labels')}</p>
            <ul className="rounded-md border border-border bg-muted p-2 font-mono text-xs">
              {Object.entries(preview.labels).map(([key, value]) => (
                <li key={key}>
                  {key}={value}
                </li>
              ))}
            </ul>
          </div>
        )}
        {preview.objects && preview.objects.length > 0 && (
          <div className="flex flex-col gap-1">
            <p className="font-medium">{t('policies.confirm.objects')}</p>
            <ul className="rounded-md border border-border bg-muted p-2 font-mono text-xs">
              {preview.objects.map((objectName) => (
                <li key={objectName}>{objectName}</li>
              ))}
            </ul>
          </div>
        )}
        <div className="flex flex-col gap-1">
          <p className="font-medium">{t('policies.confirm.warnings')}</p>
          {preview.warnings.length === 0 ? (
            <p className="text-muted-foreground">{t('policies.confirm.noWarnings')}</p>
          ) : (
            <ul className="list-disc pl-5 text-warning">
              {preview.warnings.map((warning) => (
                <li key={warning} className="break-words">
                  {warning}
                </li>
              ))}
            </ul>
          )}
        </div>
        {preview.enforces && preview.violations.length > 0 && (
          <Alert
            variant="warning"
            description={t('policies.confirm.violations', {
              count: preview.violations.length,
              level: t(`policies.levels.${preview.enforces}`),
            })}
          />
        )}
        {preview.enforces && preview.truncated && <Alert variant="warning" description={t('policies.confirm.truncated')} />}
        {preview.needsAcknowledge && (
          <>
            <div className="flex flex-col gap-1">
              <Label htmlFor={typedId}>{t('policies.confirm.typeName', { namespace: preview.namespace })}</Label>
              <Input id={typedId} value={typed} autoComplete="off" onChange={(evt) => setTyped(evt.target.value)} />
              <p id={reasonId} className="text-xs text-muted-foreground">
                {t('policies.confirm.typeNameHint')}
              </p>
            </div>
          </>
        )}
      </div>
    </MutationConfirmDialog>
  );
}
