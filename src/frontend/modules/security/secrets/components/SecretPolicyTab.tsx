// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconUsers } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { FormField } from '@resources/components/ui/FormField';
import { MultiSelect } from '@resources/components/ui/MultiSelect';
import { Select } from '@resources/components/ui/Select';
import { Spinner } from '@resources/components/ui/Spinner';
import { useUsers } from '@resources/hooks/useUsers';
import { useRoles } from '../../hooks/useRoles';
import { GrandfatheredReferences } from './GrandfatheredReferences';
import { useApplySecretPolicy, useSecretPolicy, useUpdateSecretPolicy } from '../hooks/useSecretPolicy';
import { DEFAULT_POLICY, REVEAL_MODES, needsSecondPerson, principalValues, valuesToPrincipals } from '../policyForm';
import type { Secret, SecretPolicy, SecretPolicySpec } from '../types';

type SecretPolicyTabProps = { secret: Secret };

function specOf(p: SecretPolicy | undefined): SecretPolicySpec {
  if (!p) return DEFAULT_POLICY;
  return {
    revealMode: p.revealMode,
    revealApprovers: p.revealApprovers,
    revealPrincipals: p.revealPrincipals ?? null,
    usePrincipals: p.usePrincipals ?? null,
    onExpiry: p.onExpiry,
  };
}

/**
 * A secret's own policy: how it may be revealed, who may reveal or link it, and what its expiry
 * does. A policy only narrows what roles allow. Loosening a two-person or never secret is held for
 * a second person, which the form says before the save.
 */
export function SecretPolicyTab({ secret }: SecretPolicyTabProps) {
  const { t } = useTranslation('secrets');
  const { data: policy, isLoading } = useSecretPolicy(secret.id);
  const { data: roles = [] } = useRoles();
  const { data: users = [] } = useUsers();
  const save = useUpdateSecretPolicy();
  const apply = useApplySecretPolicy();

  const [draft, setDraft] = useState<SecretPolicySpec>(DEFAULT_POLICY);
  const [seededFrom, setSeededFrom] = useState<SecretPolicy | undefined>(undefined);
  if (policy && policy !== seededFrom) {
    setSeededFrom(policy);
    setDraft(specOf(policy));
  }

  if (isLoading) {
    return (
      <div className="flex justify-center py-4">
        <Spinner />
      </div>
    );
  }

  const current = specOf(policy);
  const held = needsSecondPerson(current, draft);
  const env = secret.environmentId;
  const principalOptions = [
    ...roles.map((role) => ({ value: `role:${role.id}`, label: role.name, description: t('policy.form.role') })),
    ...users.map((user) => ({
      value: `user:${user.id}`,
      label: user.displayName || user.username,
      description: t('policy.form.user'),
    })),
  ];
  const set = (patch: Partial<SecretPolicySpec>) => setDraft((prev) => ({ ...prev, ...patch }));

  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">{t('policy.form.intro')}</p>
      {policy?.pending && policy.pendingApprovalId && (
        <Alert variant="info" title={t('policy.pending.title')}>
          <div className="space-y-2">
            <p>{t('policy.pending.body', { mode: t(`policy.mode.${policy.pending.revealMode}`) })}</p>
            <Button
              size="sm"
              permission={PERM.SECRETS_MANAGE_POLICY}
              permissionEnvironmentId={env}
              disabled={apply.isPending}
              onClick={() => apply.mutate({ id: secret.id, approvalId: policy.pendingApprovalId ?? '' })}
            >
              {t('policy.pending.apply')}
            </Button>
            {apply.isError && <p className="text-destructive">{apply.error.message}</p>}
          </div>
        </Alert>
      )}
      <FormField label={t('policy.form.revealMode')} description={t(`policy.modeHint.${draft.revealMode}`)}>
        <Select
          value={draft.revealMode}
          onChange={(value) => set({ revealMode: value as SecretPolicySpec['revealMode'] })}
          options={REVEAL_MODES.map((mode) => ({ value: mode, label: t(`policy.mode.${mode}`) }))}
          ariaLabel={t('policy.form.revealMode')}
          searchable={false}
        />
      </FormField>
      {draft.revealMode === 'two_person' && (
        <FormField label={t('policy.form.approvers')} description={t('policy.form.approversHint')}>
          <Select
            value={String(draft.revealApprovers)}
            onChange={(value) => set({ revealApprovers: Number(value) })}
            options={['1', '2', '3'].map((n) => ({ value: n, label: n }))}
            ariaLabel={t('policy.form.approvers')}
            searchable={false}
          />
        </FormField>
      )}
      <FormField label={t('policy.form.revealers')} description={t('policy.form.revealersHint')}>
        <MultiSelect
          value={principalValues(draft.revealPrincipals)}
          onChange={(values) => set({ revealPrincipals: valuesToPrincipals(values) })}
          options={principalOptions}
          emptyLabel={t('policy.form.anyone')}
          ariaLabel={t('policy.form.revealers')}
          searchable
        />
      </FormField>
      <FormField label={t('policy.form.linkers')} description={t('policy.form.linkersHint')}>
        <MultiSelect
          value={principalValues(draft.usePrincipals)}
          onChange={(values) => set({ usePrincipals: valuesToPrincipals(values) })}
          options={principalOptions}
          emptyLabel={t('policy.form.anyone')}
          ariaLabel={t('policy.form.linkers')}
          searchable
        />
      </FormField>
      <FormField label={t('policy.form.onExpiry')} description={t(`policy.expiryHint.${draft.onExpiry}`)}>
        <Select
          value={draft.onExpiry}
          onChange={(value) => set({ onExpiry: value as SecretPolicySpec['onExpiry'] })}
          options={[
            { value: 'warn', label: t('policy.expiry.warn') },
            { value: 'block', label: t('policy.expiry.block') },
          ]}
          ariaLabel={t('policy.form.onExpiry')}
          searchable={false}
        />
      </FormField>
      {current.usePrincipals && secret.referenceCount > 0 && (
        <Alert variant="info" title={t('policy.grandfathered.title')}>
          {t('policy.grandfathered.body', { count: secret.referenceCount })}
          <GrandfatheredReferences secretId={secret.id} environmentId={env} />
        </Alert>
      )}
      {held && (
        <Alert variant="warning" icon={<IconUsers className="size-4" />} title={t('policy.form.heldTitle')}>
          {t('policy.form.heldBody')}
        </Alert>
      )}
      {save.isError && (
        <Alert variant="destructive" title={t('policy.form.failed')}>
          {save.error.message}
        </Alert>
      )}
      <div className="flex justify-end">
        <Button
          permission={PERM.SECRETS_MANAGE_POLICY}
          permissionEnvironmentId={env}
          disabled={save.isPending || secret.system}
          onClick={() => save.mutate({ id: secret.id, spec: draft })}
        >
          {held ? t('policy.form.requestChange') : t('policy.form.save')}
        </Button>
      </div>
    </div>
  );
}
