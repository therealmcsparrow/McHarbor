// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { EnvImportReview } from '@resources/components/env-import/EnvImportReview';
import { blocker, type VaultChoices } from '@resources/components/env-import/envImportDraft';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Input } from '@resources/components/ui/Input';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Select } from '@resources/components/ui/Select';
import type { EnvImportPreview } from '@resources/hooks/useStacks';
import { useEnvironmentList } from '@resources/hooks/useEnvironmentList';
import {
  useUpdateItem,
  type ImportDetail,
  type ImportItem,
  type ItemUpdate,
  type MountChoice,
} from '../hooks/useImports';
import { FindingsList, GitSection, MountChoices } from './ItemSections';
import { ProviderSection, type ProviderChoice } from './ProviderSection';

type Props = { session: ImportDetail; item: ImportItem; editable: boolean; onClose: () => void };

function previewOf(item: ImportItem): EnvImportPreview {
  return {
    rows: item.env,
    warnings: [],
    errors: [],
    errorsTotal: 0,
    warningsTotal: 0,
    removed: [],
    vaultAllowed: item.vaultAllowed,
  };
}

function choicesOf(item: ImportItem): VaultChoices {
  const out: VaultChoices = {};
  const picked = new Map((item.choices.vault ?? []).map((v) => [v.key, v]));
  for (const row of item.env) {
    const v = picked.get(row.key);
    out[row.key] = v ? { on: true, name: v.name, link: v.link } : { on: false, name: row.suggestedName, link: false };
  }
  return out;
}

/** The per-item review: name, target, findings, mounts, Git source, registry password and env rows. */
export function ItemDialog({ session, item, editable, onClose }: Props) {
  const { t } = useTranslation('importer');
  const ids = useId();
  const envs = useEnvironmentList();
  const update = useUpdateItem(session.id, session.sourceEnvironmentId ?? '');
  const [itemName, setItemName] = useState(item.name);
  const [target, setTarget] = useState(item.targetEnvironmentId);
  const [mounts, setMounts] = useState<Record<string, MountChoice>>(item.choices.mounts ?? {});
  const [gitMode, setGitMode] = useState(item.choices.gitMode);
  const [password, setPassword] = useState('');
  const [gitPassword, setGitPassword] = useState('');
  const [vault, setVault] = useState<VaultChoices>(() => choicesOf(item));
  const pluginStack = item.kind === 'stack' && item.meta.stackType !== 'compose';
  const [placement, setPlacement] = useState<ProviderChoice>({
    provider: item.choices.provider ?? '',
    cluster: item.choices.cluster ?? '',
    namespace: item.choices.namespace ?? '',
  });
  const preview = previewOf(item);
  const vaultBlocked = item.kind === 'stack' && !pluginStack && item.env.length > 0 && blocker(preview, vault) !== null;
  const endpointName = session.endpoints.find((e) => e.id === item.portainerEndpoint)?.name;

  const save = () => {
    const changes: ItemUpdate = { name: itemName, gitMode, mounts };
    if (item.kind === 'stack') {
      changes.targetEnvironmentId = target;
      changes.vault = item.env.flatMap((row) => {
        const c = vault[row.key];
        return c?.on ? [{ key: row.key, name: c.name, link: c.link }] : [];
      });
    }
    if (pluginStack) {
      changes.vault = [];
      changes.provider = placement.provider;
      if (item.meta.stackType === 'kubernetes') {
        changes.cluster = placement.cluster;
        changes.namespace = placement.namespace;
      }
    }
    if (item.kind === 'registry' && password) changes.registryPassword = password;
    if (item.kind === 'stack' && gitMode === 'gitops' && gitPassword) changes.gitPassword = gitPassword;
    update.mutate({ itemId: item.id, update: changes }, { onSuccess: onClose });
  };

  return (
    <Dialog open onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-4xl">
        <DialogHeader>
          <DialogTitle>{t('item.title', { name: item.name })}</DialogTitle>
        </DialogHeader>
        <DialogBody className="max-h-[70vh] space-y-5 overflow-y-auto">
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1">
              <label htmlFor={`${ids}-name`} className="text-sm font-medium">
                {t('item.name')}
              </label>
              <Input
                id={`${ids}-name`}
                value={itemName}
                disabled={!editable}
                onChange={(e) => setItemName(e.target.value)}
              />
              {item.kind === 'stack' && <p className="text-xs text-muted-foreground">{t('item.nameHint')}</p>}
            </div>
            {item.kind === 'stack' && (
              <div className="space-y-1">
                <span className="text-sm font-medium">{t('item.target')}</span>
                <Select
                  value={target}
                  onChange={setTarget}
                  disabled={!editable}
                  ariaLabel={t('item.target')}
                  options={(envs.data ?? []).map((e) => ({ value: e.id, label: e.name }))}
                />
                {endpointName && (
                  <p className="text-xs text-muted-foreground">{t('item.endpoint', { name: endpointName })}</p>
                )}
              </div>
            )}
          </div>

          <section className="space-y-2">
            <h3 className="text-sm font-semibold">{t('item.findings')}</h3>
            <FindingsList findings={item.findings} />
          </section>

          {pluginStack && (
            <ProviderSection item={item} value={placement} onChange={setPlacement} disabled={!editable} />
          )}
          <MountChoices
            mounts={item.meta.mounts}
            choices={mounts}
            disabled={!editable}
            onChange={(id, c) => setMounts({ ...mounts, [id]: c })}
          />
          <GitSection
            item={item}
            mode={gitMode}
            disabled={!editable}
            onChange={setGitMode}
            password={gitPassword}
            onPassword={setGitPassword}
          />

          {item.kind === 'registry' && item.meta.registry && (
            <section className="space-y-2">
              <p className="text-sm">
                {t('registry.url')}: <span className="font-mono">{item.meta.registry.url}</span> ·{' '}
                {t('registry.username')}: <span className="font-mono">{item.meta.registry.username}</span>
              </p>
              {item.meta.registry.needsPassword && !item.hasPassword && (
                <Alert variant="warning" description={t('registry.needsPassword')} />
              )}
              {item.hasPassword && <p className="text-xs text-muted-foreground">{t('registry.passwordSet')}</p>}
              <label htmlFor={`${ids}-pw`} className="text-sm font-medium">
                {t('registry.password')}
              </label>
              <PasswordInput
                id={`${ids}-pw`}
                value={password}
                disabled={!editable}
                autoComplete="off"
                onChange={(e) => setPassword(e.target.value)}
              />
              <p className="text-xs text-muted-foreground">{t('registry.passwordHint')}</p>
            </section>
          )}

          {item.kind === 'stack' && (
            <section className="space-y-2">
              <h3 className="text-sm font-semibold">{t('item.env')}</h3>
              {item.env.some((r) => r.shared) && (
                <p className="text-xs text-muted-foreground">
                  {t('item.sharedEnv', {
                    keys: item.env
                      .filter((r) => r.shared)
                      .map((r) => r.key)
                      .join(', '),
                  })}
                </p>
              )}
              {item.env.length === 0 ? (
                <p className="text-sm text-muted-foreground">{t('item.noEnv')}</p>
              ) : (
                <EnvImportReview
                  preview={preview}
                  choices={vault}
                  onChoices={editable ? setVault : () => undefined}
                  mode="merge"
                />
              )}
            </section>
          )}

          {item.compose && (
            <section className="space-y-2">
              <h3 className="text-sm font-semibold">{t('item.compose')}</h3>
              {item.meta.overrideNames && item.meta.overrideNames.length > 0 && (
                <p className="text-xs text-muted-foreground">
                  {t('item.overrides', { names: item.meta.overrideNames.join(', ') })}
                </p>
              )}
              <pre className="max-h-[40vh] overflow-auto rounded-lg border border-border bg-muted/40 p-3 font-mono text-xs text-foreground">
                {item.compose}
              </pre>
            </section>
          )}
          {update.isError && <Alert variant="destructive" description={update.error.message} />}
        </DialogBody>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('item.close')}
          </Button>
          {editable && (
            <Button
              permission={PERM.IMPORTS_MANAGE}
              permissionEnvironmentId={session.sourceEnvironmentId || undefined}
              disabled={update.isPending || vaultBlocked}
              onClick={save}
            >
              {t('item.save')}
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
