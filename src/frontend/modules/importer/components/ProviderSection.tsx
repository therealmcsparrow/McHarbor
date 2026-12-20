// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Input } from '@resources/components/ui/Input';
import { Select } from '@resources/components/ui/Select';
import { useProviderTargets, type ImportItem, type ImportProvider } from '../hooks/useImports';

export type ProviderChoice = { provider: string; cluster: string; namespace: string };

type Props = {
  item: ImportItem;
  value: ProviderChoice;
  onChange: (next: ProviderChoice) => void;
  disabled: boolean;
};

/** A provider is titled by the label it declares, in its own namespace. */
function useProviderLabel() {
  const { t } = useTranslation('importer');
  return (p: ImportProvider) => t(p.labelKey, { ns: p.labelNs });
}

/**
 * Where a Swarm or Kubernetes stack is recorded, stopped: a plugin that declares the stack type,
 * and for Kubernetes the cluster from that plugin's own list and the namespace. Each provider is
 * offered only with its own import key; with none installed the section says so and offers nothing.
 */
export function ProviderSection({ item, value, onChange, disabled }: Props) {
  const { t } = useTranslation('importer');
  const ids = useId();
  const label = useProviderLabel();
  const chosen = item.providers.find((p) => p.plugin === value.provider);
  const targets = useProviderTargets(
    chosen?.targetsPath,
    item.targetEnvironmentId,
    Boolean(chosen?.needsTarget && chosen.allowed),
  );
  const stackType = t(`review.stackType.${item.meta.stackType}`);

  if (item.providers.length === 0) {
    return (
      <section className="space-y-2">
        <h3 className="text-sm font-semibold text-foreground">{t('provider.title')}</h3>
        <Alert variant="warning" description={t('provider.none', { type: stackType })} />
      </section>
    );
  }

  return (
    <section className="space-y-3">
      <h3 className="text-sm font-semibold text-foreground">{t('provider.title')}</h3>
      <p className="text-xs text-muted-foreground">{t('provider.hint', { type: stackType })}</p>
      <div className="grid gap-4 sm:grid-cols-2">
        <div className="space-y-1">
          <span className="text-sm font-medium">{t('provider.plugin')}</span>
          <Select
            value={value.provider}
            onChange={(provider) => onChange({ ...value, provider, cluster: '' })}
            disabled={disabled}
            ariaLabel={t('provider.plugin')}
            placeholder={t('provider.choose')}
            options={item.providers.map((p) => ({
              value: p.plugin,
              label: label(p),
              disabled: !p.allowed,
              disabledReason: p.allowed ? undefined : t('provider.denied', { key: p.permission }),
            }))}
          />
          {chosen && !chosen.allowed && (
            <p className="text-xs text-muted-foreground">{t('provider.denied', { key: chosen.permission })}</p>
          )}
        </div>
        {chosen?.needsTarget && (
          <div className="space-y-1">
            <span className="text-sm font-medium">{t('provider.cluster')}</span>
            <Select
              value={value.cluster}
              onChange={(cluster) => onChange({ ...value, cluster })}
              disabled={disabled || !chosen.allowed || targets.isLoading}
              ariaLabel={t('provider.cluster')}
              placeholder={t('provider.chooseCluster')}
              options={(targets.data ?? []).map((c) => ({ value: c.id, label: c.name }))}
            />
            {targets.isError && (
              <p className="text-xs text-muted-foreground">
                {t('provider.targetsFailed', { key: chosen.targetsPermission ?? chosen.permission })}
              </p>
            )}
          </div>
        )}
        {chosen?.needsTarget && (
          <div className="space-y-1">
            <label htmlFor={`${ids}-ns`} className="text-sm font-medium">
              {t('provider.namespace')}
            </label>
            <Input
              id={`${ids}-ns`}
              value={value.namespace}
              disabled={disabled}
              onChange={(e) => onChange({ ...value, namespace: e.target.value })}
            />
            {item.meta.namespace && (
              <p className="text-xs text-muted-foreground">
                {t('provider.namespaceFrom', { namespace: item.meta.namespace })}
              </p>
            )}
          </div>
        )}
      </div>
      <p className="text-xs text-muted-foreground">{t('provider.stopped')}</p>
    </section>
  );
}
