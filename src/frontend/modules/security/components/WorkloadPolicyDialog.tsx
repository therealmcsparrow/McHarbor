// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Select } from '@resources/components/ui/Select';
import { Switch } from '@resources/components/ui/Switch';
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@resources/components/ui/Dialog';
import { PERM } from '@core/auth/permissionKeys';
import {
  useSaveWorkloadPolicy,
  useWorkloadPolicyOptions,
  type IssuerPreset,
  type WorkloadPolicy,
} from '../hooks/useWorkloadPolicies';
import { useWorkloadPolicyForm } from '../hooks/useWorkloadPolicyForm';
import { scopesFromSelection } from '../hooks/useAPIKeyForm';
import { APIKeyGrantFields } from './APIKeyGrantFields';
import { WorkloadClaimRulesField } from './WorkloadClaimRulesField';

type WorkloadPolicyDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** null creates a policy; a policy edits it, which revokes the keys it minted. */
  existing: WorkloadPolicy | null;
};

export function WorkloadPolicyDialog({ open: isOpen, onOpenChange, existing }: WorkloadPolicyDialogProps) {
  const { t } = useTranslation('security');
  const save = useSaveWorkloadPolicy();
  const { data: options, isLoading } = useWorkloadPolicyOptions(isOpen);
  const form = useWorkloadPolicyForm(existing, isOpen);
  const { state, set } = form;

  const presetOptions = [
    { value: 'github', label: t('workloadIdentity.form.presetGitHub') },
    { value: 'gitlab', label: t('workloadIdentity.form.presetGitLab') },
    { value: 'custom', label: t('workloadIdentity.form.presetCustom') },
  ];
  const rulesIncomplete = !form.rulesComplete && state.claimRules.some((r) => r.claim !== '' || r.pattern !== '');

  const handleSubmit = () => {
    save.mutate({ id: existing?.id, body: form.body }, { onSuccess: () => onOpenChange(false) });
  };

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>{existing ? t('workloadIdentity.editPolicy') : t('workloadIdentity.addPolicy')}</DialogTitle>
        </DialogHeader>

        <div className="max-h-[75vh] space-y-4 overflow-y-auto py-2">
          <div className="space-y-2">
            <Label htmlFor="workload-policy-name">{t('workloadIdentity.form.name')}</Label>
            <Input
              id="workload-policy-name"
              value={state.name}
              onChange={(e) => set('name', e.target.value)}
              placeholder={t('workloadIdentity.form.namePlaceholder')}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="workload-policy-description">{t('workloadIdentity.form.description')}</Label>
            <Input
              id="workload-policy-description"
              value={state.description}
              onChange={(e) => set('description', e.target.value)}
            />
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label>{t('workloadIdentity.form.preset')}</Label>
              <Select
                value={state.issuerPreset}
                onChange={(value) => form.setPreset(value as IssuerPreset)}
                options={presetOptions}
                ariaLabel={t('workloadIdentity.form.preset')}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="workload-policy-audience">{t('workloadIdentity.form.audience')}</Label>
              <Input
                id="workload-policy-audience"
                value={state.audience}
                onChange={(e) => set('audience', e.target.value)}
                placeholder={options?.defaultAudience}
                className="font-mono"
              />
              {options?.defaultAudience && (
                <p className="text-xs text-muted-foreground">
                  {t('workloadIdentity.form.audienceHint', { value: options.defaultAudience })}
                </p>
              )}
            </div>
          </div>
          <div className="space-y-2">
            <Label htmlFor="workload-policy-issuer">{t('workloadIdentity.form.issuer')}</Label>
            <Input
              id="workload-policy-issuer"
              value={state.issuer}
              onChange={(e) => set('issuer', e.target.value)}
              className="font-mono"
            />
            <p className="text-xs text-muted-foreground">{t('workloadIdentity.form.issuerHint')}</p>
          </div>

          <WorkloadClaimRulesField
            rules={state.claimRules}
            onChange={(rules) => set('claimRules', rules)}
            incomplete={rulesIncomplete}
          />

          <div className="space-y-2">
            <p className="text-xs text-muted-foreground">{t('workloadIdentity.form.grantHint')}</p>
            <APIKeyGrantFields
              options={options}
              loading={isLoading}
              roleIds={state.roleIds}
              environmentIds={state.environmentIds}
              selection={state.selection}
              scopeCount={scopesFromSelection(state.selection).length}
              onRolesChange={(next) => set('roleIds', next)}
              onEnvironmentsChange={(next) => set('environmentIds', next)}
              onSelectionChange={(next) => set('selection', next)}
            />
            {state.roleIds.length === 0 && (
              <p className="text-sm text-warning">{t('workloadIdentity.form.roleRequired')}</p>
            )}
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="workload-policy-ttl">{t('workloadIdentity.form.ttl')}</Label>
              <NumberInput
                id="workload-policy-ttl"
                value={state.ttlMinutes}
                onChange={(value) => set('ttlMinutes', value)}
                min={1}
                max={60}
              />
              <p className="text-xs text-muted-foreground">{t('workloadIdentity.form.ttlHint')}</p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="workload-policy-max-age">{t('workloadIdentity.form.maxTokenAge')}</Label>
              <NumberInput
                id="workload-policy-max-age"
                value={state.maxTokenAgeMinutes}
                onChange={(value) => set('maxTokenAgeMinutes', value)}
                min={1}
                max={360}
              />
              <p className="text-xs text-muted-foreground">{t('workloadIdentity.form.maxTokenAgeHint')}</p>
            </div>
            <div className="flex items-center gap-2 pt-7">
              <Switch
                id="workload-policy-enabled"
                checked={state.enabled}
                onCheckedChange={(checked) => set('enabled', checked)}
              />
              <Label htmlFor="workload-policy-enabled">{t('workloadIdentity.form.enabled')}</Label>
            </div>
          </div>

          {existing && <p className="text-sm text-warning">{t('workloadIdentity.form.updateRevokes')}</p>}
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t('actions.cancel', { ns: 'common' })}
          </Button>
          <Button
            permission={PERM.API_KEYS_WORKLOAD_MANAGE}
            onClick={handleSubmit}
            disabled={!form.valid || save.isPending}
          >
            {save.isPending
              ? t('actions.processing', { ns: 'common' })
              : existing
                ? t('actions.save', { ns: 'common' })
                : t('actions.create', { ns: 'common' })}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
