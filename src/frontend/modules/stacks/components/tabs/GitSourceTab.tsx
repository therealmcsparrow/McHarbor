// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconDeviceFloppy, IconGitCommit, IconGitMerge, IconLinkOff } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { Select } from '@resources/components/ui/Select';
import { Spinner } from '@resources/components/ui/Spinner';
import { useGitRepos } from '@resources/hooks/useGitRepos';
import { formatDate } from '@resources/utils/format';
import { PERM } from '@core/auth/permissionKeys';
import {
  WRITEBACK_MODES,
  shortSha,
  useSetStackGitSource,
  useStackGitSource,
  type StackGitSource,
  type StackGitSourceInput,
  type WritebackMode,
} from '../../hooks/useStackGitSource';
import { useWritebackAfterSave } from '../../hooks/useWritebackAfterSave';
import { AllowedSecretsField } from './AllowedSecretsField';
import { GitCommitField, GitWritebackConflict } from './GitCommitField';
import { LastPushRow } from './LastPushRow';
import { MergePullRequestDialog } from './MergePullRequestDialog';
import { PushRedeployFields } from './PushRedeployFields';
import { UnlinkGitSourceDialog } from './UnlinkGitSourceDialog';

type GitSourceTabProps = {
  stackName: string;
};

const EMPTY: StackGitSourceInput = {
  repoId: '',
  branch: 'main',
  composePath: 'docker-compose.yml',
  envPath: '',
  writeback: 'off',
  redeployOnPush: false,
  watchPaths: [],
};

function draftFrom(source: StackGitSource | null | undefined): StackGitSourceInput {
  if (!source) return EMPTY;
  return {
    repoId: source.repoId,
    branch: source.branch,
    composePath: source.composePath,
    envPath: source.envPath,
    writeback: source.writeback,
    redeployOnPush: source.redeployOnPush,
    watchPaths: source.watchPaths,
  };
}

export function GitSourceTab({ stackName }: GitSourceTabProps) {
  const { t } = useTranslation('gitops');
  const sourceQuery = useStackGitSource(stackName);
  const repos = useGitRepos();
  const save = useSetStackGitSource(stackName);
  const writeback = useWritebackAfterSave(stackName);
  const [unlinkOpen, setUnlinkOpen] = useState(false);
  const [mergeOpen, setMergeOpen] = useState(false);
  // isPending only flips on the next render, so a double click would otherwise send two saves.
  const saving = useRef(false);
  const [draft, setDraft] = useState<StackGitSourceInput>(EMPTY);
  const [seededFrom, setSeededFrom] = useState<StackGitSource | null | undefined>(undefined);
  if (seededFrom !== sourceQuery.data) {
    setSeededFrom(sourceQuery.data);
    setDraft(draftFrom(sourceQuery.data));
  }

  if (sourceQuery.isLoading) {
    return (
      <div className="flex h-64 items-center justify-center">
        <Spinner size="lg" />
      </div>
    );
  }
  if (sourceQuery.isError) {
    return (
      <ErrorState
        title={t('writeback.error.load')}
        error={sourceQuery.error}
        onRetry={() => void sourceQuery.refetch()}
      />
    );
  }

  const source = sourceQuery.data ?? null;
  const set = (patch: Partial<StackGitSourceInput>) => setDraft((current) => ({ ...current, ...patch }));
  const repoOptions = (repos.data ?? []).map((repo) => ({ value: repo.id, label: repo.name }));
  const modeOptions = WRITEBACK_MODES.map((mode) => ({ value: mode, label: t(`writeback.modes.${mode}`) }));

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <div>
        <h3 className="text-sm font-medium">{t('writeback.title')}</h3>
        <p className="text-sm text-muted-foreground">{t('writeback.description')}</p>
        {!source && <p className="mt-2 text-sm text-muted-foreground">{t('writeback.notLinked')}</p>}
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        <FormField label={t('writeback.repo')} htmlFor="git-source-repo">
          <Select
            value={draft.repoId}
            onChange={(repoId) => set({ repoId })}
            options={repoOptions}
            placeholder={t('writeback.repoPlaceholder')}
            ariaLabel={t('writeback.repo')}
          />
        </FormField>
        <FormField label={t('writeback.branch')} htmlFor="git-source-branch">
          <Input id="git-source-branch" value={draft.branch} onChange={(e) => set({ branch: e.target.value })} />
        </FormField>
        <FormField label={t('writeback.composePath')} htmlFor="git-source-compose">
          <Input
            id="git-source-compose"
            value={draft.composePath}
            onChange={(e) => set({ composePath: e.target.value })}
          />
        </FormField>
        <FormField label={t('writeback.envPath')} htmlFor="git-source-env" description={t('writeback.envPathHint')}>
          <Input id="git-source-env" value={draft.envPath} onChange={(e) => set({ envPath: e.target.value })} />
        </FormField>
        <FormField label={t('writeback.mode')} htmlFor="git-source-mode" description={t('writeback.modeHint')}>
          <Select
            value={draft.writeback}
            onChange={(mode) => set({ writeback: mode as WritebackMode })}
            options={modeOptions}
            ariaLabel={t('writeback.mode')}
          />
        </FormField>
      </div>

      <PushRedeployFields
        enabled={draft.redeployOnPush}
        watchPaths={draft.watchPaths}
        onChange={(patch) => set(patch)}
      />

      {source && <AllowedSecretsField stackName={stackName} allowed={source.allowedSecrets ?? []} />}

      <div className="flex flex-wrap items-center gap-2">
        <Button
          permission={PERM.GITOPS_MANAGE}
          disabled={save.isPending || !draft.repoId}
          onClick={() => {
            if (saving.current) return;
            saving.current = true;
            save.mutate(draft, {
              onSettled: () => {
                saving.current = false;
              },
            });
          }}
        >
          <IconDeviceFloppy className="h-4 w-4" />
          {t('writeback.save')}
        </Button>
        {source && (
          <Button variant="outline" permission={PERM.GITOPS_MANAGE} onClick={() => setUnlinkOpen(true)}>
            <IconLinkOff className="h-4 w-4" />
            {t('writeback.unlink')}
          </Button>
        )}
      </div>

      {source && (
        <dl className="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1 text-sm">
          <dt className="text-muted-foreground">{t('writeback.recordedCommit')}</dt>
          <dd className="font-mono">{shortSha(source.lastCommit) || '—'}</dd>
          {source.lastPush && <LastPushRow lastPush={source.lastPush} />}
          {source.lastWritebackAt && (
            <>
              <dt className="text-muted-foreground">{t('writeback.lastWriteback')}</dt>
              <dd>
                <span className="font-mono">{shortSha(source.lastWritebackCommit)}</span> · {source.lastWritebackBranch}{' '}
                · {formatDate(source.lastWritebackAt)}
              </dd>
            </>
          )}
          {source.lastPullRequestUrl && (
            <>
              <dt className="text-muted-foreground">{t('writeback.pullRequest')}</dt>
              <dd>
                <a
                  href={source.lastPullRequestUrl}
                  target="_blank"
                  rel="noreferrer noopener"
                  className="text-primary underline"
                >
                  {source.lastPullRequestUrl}
                </a>
              </dd>
            </>
          )}
        </dl>
      )}

      {writeback.enabled && (
        <div className="flex flex-wrap items-start gap-2">
          <GitCommitField stackName={stackName} writeback={writeback} />
          <Button
            variant="outline"
            size="sm"
            permission={PERM.GITOPS_MANAGE}
            disabled={writeback.pending}
            onClick={() => writeback.run()}
          >
            <IconGitCommit className="h-3.5 w-3.5" />
            {t('writeback.pushNow')}
          </Button>
        </div>
      )}
      <GitWritebackConflict writeback={writeback} />

      {source?.lastPullRequestUrl && (
        <div>
          <Button variant="outline" permission={PERM.GITOPS_APPROVE} onClick={() => setMergeOpen(true)}>
            <IconGitMerge className="h-4 w-4" />
            {t('writeback.mergePullRequest')}
          </Button>
        </div>
      )}
      <MergePullRequestDialog stackName={stackName} open={mergeOpen} onOpenChange={setMergeOpen} />
      <UnlinkGitSourceDialog stackName={stackName} open={unlinkOpen} onOpenChange={setUnlinkOpen} />
    </div>
  );
}
