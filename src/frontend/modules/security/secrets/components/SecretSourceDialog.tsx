// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconHelpCircle } from '@tabler/icons-react';
import { SetupGuidePanel } from '@resources/components/SetupGuidePanel';
import { Button } from '@resources/components/ui/Button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@resources/components/ui/Dialog';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Select } from '@resources/components/ui/Select';
import { ProviderFormOutlet } from '@core/plugins/ProviderFormOutlet';
import { usePluginCapabilities } from '@core/plugins/capabilities';
import { usePluginForms } from '@core/plugins/loader';
import { PERM } from '@core/auth/permissionKeys';
import { useSecretsList } from '@resources/hooks/useSecretsList';
import { useEnvironmentList } from '@resources/hooks/useEnvironmentList';
import {
  useSaveSecretSource,
  type SecretSource,
  type SecretSourceInput,
  type SecretSourceMode,
} from '@resources/hooks/useSecretSources';

const MODES: SecretSourceMode[] = ['copy', 'cache', 'live'];
// The Select needs a non-empty value for "installation-wide"; it is sent as no environment.
const ALL_ENVIRONMENTS = '*';

type SecretSourceDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The source being edited; absent when adding one. */
  source?: SecretSource | null;
};

function initialInput(source?: SecretSource | null): SecretSourceInput {
  return {
    name: source?.name ?? '',
    providerType: source?.providerType ?? '',
    environmentId: source?.environmentId ?? '',
    config: source?.config ?? {},
    credentialsSecretId: source?.credentialsSecretId ?? '',
    mode: source?.mode ?? 'copy',
    cacheTtlSeconds: source?.cacheTtlSeconds ?? 300,
  };
}

/**
 * Adds or edits an external source. The login is picked from the vault, never typed here:
 * the request has no field for it, and the plugin's own form only carries non-secret settings.
 */
export function SecretSourceDialog({ open: isOpen, onOpenChange, source }: SecretSourceDialogProps) {
  const { t } = useTranslation('secrets');
  const providers = usePluginCapabilities('secret-source');
  const { data: secrets = [] } = useSecretsList();
  const { data: environments = [] } = useEnvironmentList();
  const save = useSaveSecretSource();
  const [input, setInput] = useState<SecretSourceInput>(() => initialInput(source));
  const [seeded, setSeeded] = useState<SecretSource | null | undefined>(source);

  const [guideOpen, setGuideOpen] = useState(false);
  const hasGuide = usePluginForms().some(
    (form) => form.resource === 'secret_source' && form.kind === 'setup_guide' && form.key === input.providerType,
  );

  if (seeded !== source) {
    setSeeded(source);
    setGuideOpen(false);
    setInput(initialInput(source));
  }

  const providerOptions = useMemo(
    () =>
      providers.map((cap) => ({
        value: cap.providerType ?? '',
        label: cap.labelKey && cap.labelNs ? t(cap.labelKey, { ns: cap.labelNs }) : (cap.providerType ?? ''),
      })),
    [providers, t],
  );
  const credentialOptions = useMemo(
    () =>
      secrets
        .filter((s) => s.scope === 'global' || s.scope === 'application')
        .map((s) => ({ value: s.id, label: s.name, description: s.description ?? undefined })),
    [secrets],
  );

  const set = <K extends keyof SecretSourceInput>(key: K, value: SecretSourceInput[K]) =>
    setInput((current) => ({ ...current, [key]: value }));

  const valid = input.name.trim() !== '' && input.providerType !== '' && input.credentialsSecretId !== '';

  const submit = () => {
    save.mutate({ id: source?.id, input }, { onSuccess: () => onOpenChange(false) });
  };

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{source ? t('sources.form.editTitle') : t('sources.form.createTitle')}</DialogTitle>
          <DialogDescription>{t('sources.form.description')}</DialogDescription>
        </DialogHeader>
        <div className="space-y-4">
          <FormField
            label={t('sources.form.name')}
            htmlFor="secret-source-name"
            description={t('sources.form.nameHelp')}
          >
            <Input id="secret-source-name" value={input.name} onChange={(e) => set('name', e.target.value)} />
          </FormField>
          <FormField
            label={t('sources.form.provider')}
            description={providers.length === 0 ? t('sources.noProviders') : undefined}
          >
            <Select
              value={input.providerType}
              onChange={(v) => set('providerType', v)}
              options={providerOptions}
              placeholder={t('sources.form.providerPlaceholder')}
              ariaLabel={t('sources.form.provider')}
              disabled={Boolean(source) || providers.length === 0}
            />
          </FormField>
          {hasGuide && (
            <div>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => setGuideOpen((shown) => !shown)}
                aria-expanded={guideOpen}
              >
                <IconHelpCircle className="size-4" aria-hidden="true" />
                {guideOpen ? t('sources.form.hideSetupGuide') : t('sources.form.showSetupGuide')}
              </Button>
              {guideOpen && (
                <SetupGuidePanel>
                  <ProviderFormOutlet
                    resource="secret_source"
                    kind="setup_guide"
                    keyName={input.providerType}
                    value={input.config}
                    onChange={(next) => set('config', next)}
                  />
                </SetupGuidePanel>
              )}
            </div>
          )}
          <FormField label={t('sources.form.environment')} description={t('sources.form.environmentHelp')}>
            <Select
              value={input.environmentId || ALL_ENVIRONMENTS}
              onChange={(v) => set('environmentId', v === ALL_ENVIRONMENTS ? '' : v)}
              options={[
                { value: ALL_ENVIRONMENTS, label: t('sources.form.allEnvironments') },
                ...environments.map((env) => ({ value: env.id, label: env.name })),
              ]}
              ariaLabel={t('sources.form.environment')}
            />
          </FormField>
          <FormField label={t('sources.form.credentials')} description={t('sources.form.credentialsHelp')}>
            <Select
              value={input.credentialsSecretId}
              onChange={(v) => set('credentialsSecretId', v)}
              options={credentialOptions}
              placeholder={t('sources.form.credentialsPlaceholder')}
              ariaLabel={t('sources.form.credentials')}
              searchable
            />
          </FormField>
          {input.providerType !== '' && (
            <ProviderFormOutlet
              resource="secret_source"
              kind="config_form"
              keyName={input.providerType}
              value={input.config}
              onChange={(next) => set('config', next)}
            >
              <p className="text-sm text-muted-foreground">{t('sources.form.noForm')}</p>
            </ProviderFormOutlet>
          )}
          <FormField label={t('sources.form.mode')} description={t(`sources.modeHelp.${input.mode}`)}>
            <Select
              value={input.mode}
              onChange={(v) => set('mode', v as SecretSourceMode)}
              options={MODES.map((m) => ({ value: m, label: t(`sources.mode.${m}`) }))}
              ariaLabel={t('sources.form.mode')}
            />
          </FormField>
          {input.mode === 'cache' && (
            <FormField label={t('sources.form.ttl')} description={t('sources.form.ttlHelp')}>
              <NumberInput
                value={input.cacheTtlSeconds}
                onChange={(v) => set('cacheTtlSeconds', v)}
                min={10}
                max={86400}
              />
            </FormField>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
              {t('sources.form.cancel')}
            </Button>
            <Button
              type="button"
              onClick={submit}
              disabled={!valid || save.isPending}
              permission={PERM.SECRETS_MANAGE_GLOBAL}
            >
              {source ? t('sources.form.submitEdit') : t('sources.form.submitCreate')}
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
