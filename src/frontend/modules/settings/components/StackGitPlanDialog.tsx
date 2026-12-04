// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { Select } from '@resources/components/ui/Select';
import { Switch } from '@resources/components/ui/Switch';
import { ReadableScheduleField } from '@resources/components/ReadableScheduleField';
import { useEnvironmentList } from '@resources/hooks/useEnvironmentList';
import { useGitRepos } from '@resources/hooks/useGitRepos';
import {
  useSaveStackGitBackupPlan,
  type StackGitBackupInput,
  type StackGitBackupPlan,
} from '../hooks/useStackGitBackup';

const EMPTY: StackGitBackupInput = {
  name: '',
  repoId: '',
  environmentId: '',
  branch: 'main',
  pathPrefix: '',
  cron: '0 3 * * *',
  enabled: true,
};

// Stands in for an empty environmentId: a plan over every environment, gated on global grants.
// The backend refuses to move a saved plan's scope (ErrBackupScopeImmutable), hence the locked picker on edit.
const ALL_ENVIRONMENTS = '__all__';

type StackGitPlanDialogProps = {
  isOpen: boolean;
  plan: StackGitBackupPlan | null;
  onOpenChange: (open: boolean) => void;
};

/** StackGitPlanDialog creates or edits a stack-config backup plan; the parent remounts it per plan so the draft starts fresh. */
export function StackGitPlanDialog({ isOpen, plan, onOpenChange }: StackGitPlanDialogProps) {
  const { t } = useTranslation('configsync');
  const repos = useGitRepos();
  const environments = useEnvironmentList();
  const save = useSaveStackGitBackupPlan();
  const [draft, setDraft] = useState<StackGitBackupInput>(plan ? { ...plan } : EMPTY);
  const patch = (p: Partial<StackGitBackupInput>) => setDraft((d) => ({ ...d, ...p }));
  const valid = draft.name.trim() !== '' && draft.repoId !== '';

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-xl">
        <DialogHeader>
          <DialogTitle>{plan ? t('stackGit.form.editTitle') : t('stackGit.form.createTitle')}</DialogTitle>
          <DialogDescription>{t('stackGit.form.description')}</DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-4">
          <FormField label={t('stackGit.form.name')}>
            <Input value={draft.name} onChange={(e) => patch({ name: e.target.value })} />
          </FormField>
          <FormField label={t('stackGit.form.repo')}>
            <Select
              value={draft.repoId}
              onChange={(repoId) => patch({ repoId })}
              placeholder={t('stackGit.form.repoPlaceholder')}
              options={(repos.data ?? []).map((r) => ({ value: r.id, label: r.name }))}
            />
          </FormField>
          <FormField label={t('stackGit.form.environment')} description={t('stackGit.form.environmentHint')}>
            <Select
              value={draft.environmentId || ALL_ENVIRONMENTS}
              disabled={plan !== null}
              ariaLabel={t('stackGit.form.environment')}
              onChange={(value) => patch({ environmentId: value === ALL_ENVIRONMENTS ? '' : value })}
              options={[
                { value: ALL_ENVIRONMENTS, label: t('stackGit.form.environmentAll') },
                ...(environments.data ?? []).map((e) => ({ value: e.id, label: e.name })),
              ]}
            />
          </FormField>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label={t('stackGit.form.branch')}>
              <Input value={draft.branch} onChange={(e) => patch({ branch: e.target.value })} />
            </FormField>
            <FormField label={t('stackGit.form.folder')} description={t('stackGit.form.folderHint')}>
              <Input value={draft.pathPrefix} onChange={(e) => patch({ pathPrefix: e.target.value })} />
            </FormField>
          </div>
          <ReadableScheduleField
            value={draft.cron}
            onChange={(cron) => patch({ cron })}
            label={t('stackGit.form.schedule')}
            hint={t('stackGit.form.scheduleHint')}
          />
          <div className="flex items-center gap-3">
            <Switch id="stack-git-enabled" checked={draft.enabled} onCheckedChange={(enabled) => patch({ enabled })} />
            <label htmlFor="stack-git-enabled" className="text-sm">
              {t('stackGit.form.enabled')}
            </label>
          </div>
        </DialogBody>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t('actions.cancel', { ns: 'common' })}
          </Button>
          <Button
            permission={PERM.BACKUPS_MANAGE}
            permissionEnvironmentId={draft.environmentId}
            disabled={!valid || save.isPending}
            onClick={() => save.mutate({ id: plan?.id, input: draft }, { onSuccess: () => onOpenChange(false) })}
          >
            {t('stackGit.form.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
