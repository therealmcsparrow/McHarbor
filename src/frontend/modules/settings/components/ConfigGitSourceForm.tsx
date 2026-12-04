// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconDeviceFloppy, IconTrash } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Select } from '@resources/components/ui/Select';
import { Switch } from '@resources/components/ui/Switch';
import { useGitRepos } from '@resources/hooks/useGitRepos';
import {
  useSaveConfigGitSource,
  type ConfigGitMode,
  type ConfigGitSource,
  type ConfigGitSourceInput,
} from '../hooks/useConfigGitSource';
import { ConfigGitRemoveDialog } from './ConfigGitRemoveDialog';

const EMPTY: ConfigGitSourceInput = {
  repoId: '',
  branch: '',
  path: '',
  mode: 'propose',
  prune: false,
  enabled: false,
  intervalMinutes: 15,
};

function draftOf(source: ConfigGitSource | null | undefined): ConfigGitSourceInput {
  if (!source) return EMPTY;
  const { repoId, branch, path, mode, prune, enabled, intervalMinutes } = source;
  return { repoId, branch, path, mode, prune, enabled, intervalMinutes };
}

/** ConfigGitSourceForm edits the one Git source; the parent remounts it when the saved source changes. */
export function ConfigGitSourceForm({ source }: { source: ConfigGitSource | null | undefined }) {
  const { t } = useTranslation('configsync');
  const repos = useGitRepos();
  const save = useSaveConfigGitSource();
  const [draft, setDraft] = useState<ConfigGitSourceInput>(draftOf(source));
  const [removing, setRemoving] = useState(false);
  const patch = (p: Partial<ConfigGitSourceInput>) => setDraft((d) => ({ ...d, ...p }));
  // Same bounds as minGitInterval/maxGitInterval in configsync/gitsource.go, which refuses the save otherwise.
  const intervalOk = draft.intervalMinutes >= 5 && draft.intervalMinutes <= 1440;

  return (
    <div className="space-y-4">
      <FormField label={t('git.repo')}>
        <Select
          value={draft.repoId}
          onChange={(repoId) => patch({ repoId })}
          placeholder={t('git.repoPlaceholder')}
          ariaLabel={t('git.repo')}
          options={(repos.data ?? []).map((r) => ({ value: r.id, label: r.name }))}
        />
      </FormField>
      <div className="grid gap-4 sm:grid-cols-2">
        <FormField label={t('git.branch')} description={t('git.branchHint')}>
          <Input value={draft.branch} onChange={(e) => patch({ branch: e.target.value })} />
        </FormField>
        <FormField label={t('git.path')} description={t('git.pathHint')}>
          <Input value={draft.path} onChange={(e) => patch({ path: e.target.value })} />
        </FormField>
        <FormField label={t('git.mode')} description={t(`git.modeHint.${draft.mode}`)}>
          <Select
            value={draft.mode}
            onChange={(mode) => patch({ mode: mode as ConfigGitMode })}
            ariaLabel={t('git.mode')}
            options={[
              { value: 'propose', label: t('git.modes.propose') },
              { value: 'apply', label: t('git.modes.apply') },
            ]}
          />
        </FormField>
        <FormField label={t('git.interval')} description={t('git.intervalHint')}>
          <NumberInput
            min={5}
            max={1440}
            value={draft.intervalMinutes}
            onChange={(intervalMinutes) => patch({ intervalMinutes })}
          />
        </FormField>
      </div>
      <div className="flex flex-wrap gap-6">
        <div className="flex items-center gap-3">
          <Switch id="config-git-enabled" checked={draft.enabled} onCheckedChange={(enabled) => patch({ enabled })} />
          <Label htmlFor="config-git-enabled">{t('git.enabled')}</Label>
        </div>
        <div className="flex items-center gap-3">
          <Switch id="config-git-prune" checked={draft.prune} onCheckedChange={(prune) => patch({ prune })} />
          <Label htmlFor="config-git-prune">{t('import.prune')}</Label>
        </div>
      </div>
      <p className="text-xs text-muted-foreground">{t('git.ownerNote')}</p>
      <div className="flex flex-wrap gap-2">
        <Button
          permission={PERM.CONFIG_SYNC_MANAGE}
          disabled={draft.repoId === '' || !intervalOk || save.isPending}
          onClick={() => save.mutate(draft)}
        >
          <IconDeviceFloppy className="size-4" aria-hidden />
          {t('git.save')}
        </Button>
        {source && (
          <Button variant="outline" permission={PERM.CONFIG_SYNC_MANAGE} onClick={() => setRemoving(true)}>
            <IconTrash className="size-4" aria-hidden />
            {t('git.remove')}
          </Button>
        )}
      </div>
      <ConfigGitRemoveDialog open={removing} onOpenChange={setRemoving} />
    </div>
  );
}
