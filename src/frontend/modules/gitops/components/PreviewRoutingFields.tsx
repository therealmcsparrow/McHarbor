// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { usePermission } from '@core/auth/usePermission';
import { Input } from '@resources/components/ui/Input';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Select } from '@resources/components/ui/Select';
import { useUsers } from '@resources/hooks/useUsers';
import { useHostnameProviders } from '../hooks/useGitOps';

export type PreviewRouteForm = {
  baseDomain: string;
  hostnameTemplate: string;
  ownerUserId: string;
  provider: string;
  environmentId: string;
  target: string;
  port: number | null;
};

type PreviewRoutingFieldsProps = {
  value: PreviewRouteForm;
  onChange: (patch: Partial<PreviewRouteForm>) => void;
  environments: { id: string; name: string }[];
};

const labelClass = 'mb-1.5 block text-xs font-medium text-muted-foreground';

// The provider list comes from what the installed plugins declare, so the choice is never a
// name this form knows; an empty choice keeps every preview URL informational.
export function PreviewRoutingFields({ value, onChange, environments }: PreviewRoutingFieldsProps) {
  const { t } = useTranslation('gitops');
  const canManage = usePermission(PERM.GITOPS_MANAGE);
  const providers = useHostnameProviders();
  const users = useUsers();
  const routed = value.provider !== '';
  const providerOptions = [
    { value: '', label: t('previewRouting.providerNone') },
    ...(providers.data ?? []).map((p) => ({ value: p.plugin, label: p.plugin })),
  ];

  return (
    <fieldset className="space-y-3 rounded-lg border border-border p-3">
      <legend className="px-1 text-xs font-semibold text-foreground">{t('previewRouting.title')}</legend>
      <p className="text-xs text-muted-foreground">{t('previewRouting.description')}</p>
      <div className="grid grid-cols-2 gap-3">
        <div>
          <label className={labelClass}>{t('previewRouting.baseDomain')}</label>
          <Input
            aria-label={t('previewRouting.baseDomain')}
            value={value.baseDomain}
            disabled={!canManage}
            placeholder={t('previewRouting.baseDomainPlaceholder')}
            onChange={(e) => onChange({ baseDomain: e.target.value })}
          />
        </div>
        <div>
          <label className={labelClass}>{t('previewRouting.hostnameTemplate')}</label>
          <Input
            aria-label={t('previewRouting.hostnameTemplate')}
            value={value.hostnameTemplate}
            disabled={!canManage}
            onChange={(e) => onChange({ hostnameTemplate: e.target.value })}
          />
        </div>
      </div>
      <div>
        <label className={labelClass}>{t('previewRouting.provider')}</label>
        <Select
          ariaLabel={t('previewRouting.provider')}
          value={value.provider}
          disabled={!canManage}
          onChange={(provider) => onChange({ provider })}
          options={providerOptions}
          searchable={false}
        />
        {providers.isSuccess && providers.data.length === 0 && (
          <p className="mt-1 text-xs text-muted-foreground">{t('previewRouting.noProviders')}</p>
        )}
      </div>
      {routed && (
        <>
          <div>
            <label className={labelClass}>{t('previewRouting.environment')}</label>
            <Select
              ariaLabel={t('previewRouting.environment')}
              value={value.environmentId}
              disabled={!canManage}
              onChange={(environmentId) => onChange({ environmentId })}
              options={environments.map((e) => ({ value: e.id, label: e.name }))}
              placeholder={t('previewRouting.selectEnvironment')}
            />
          </div>
          <div className="grid grid-cols-[1fr_9rem] gap-3">
            <div>
              <label className={labelClass}>{t('previewRouting.target')}</label>
              <Input
                aria-label={t('previewRouting.target')}
                value={value.target}
                disabled={!canManage}
                placeholder={t('previewRouting.targetPlaceholder')}
                onChange={(e) => onChange({ target: e.target.value })}
              />
              <p className="mt-1 text-xs text-muted-foreground">{t('previewRouting.targetHint')}</p>
            </div>
            <div>
              <label className={labelClass}>{t('previewRouting.port')}</label>
              <NumberInput
                nullable
                aria-label={t('previewRouting.port')}
                value={value.port}
                min={1}
                max={65535}
                disabled={!canManage}
                onChange={(port) => onChange({ port })}
              />
            </div>
          </div>
          <div>
            <label className={labelClass}>{t('previewRouting.owner')}</label>
            <Select
              ariaLabel={t('previewRouting.owner')}
              value={value.ownerUserId}
              disabled={!canManage}
              onChange={(ownerUserId) => onChange({ ownerUserId })}
              options={(users.data ?? []).map((u) => ({ value: u.id, label: u.displayName ?? u.username }))}
              placeholder={t('previewRouting.selectOwner')}
            />
            <p className="mt-1 text-xs text-muted-foreground">{t('previewRouting.ownerHint')}</p>
          </div>
        </>
      )}
    </fieldset>
  );
}
