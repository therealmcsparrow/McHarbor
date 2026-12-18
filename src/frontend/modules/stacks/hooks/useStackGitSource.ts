// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { api, type ApiResponse } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { usePermission } from '@core/auth/usePermission';
import { PERM } from '@core/auth/permissionKeys';

export type WritebackMode = 'off' | 'branch' | 'pull_request';

export const WRITEBACK_MODES: readonly WritebackMode[] = ['off', 'branch', 'pull_request'];

/** Must stay in sync with `StackSource` in modules/gitops/writeback.go. */
export type StackGitSource = {
  stackId: string;
  stackName: string;
  repoId: string;
  branch: string;
  composePath: string;
  envPath: string;
  writeback: WritebackMode;
  lastCommit: string;
  lastWritebackAt?: string;
  lastWritebackCommit?: string;
  lastWritebackBranch?: string;
  lastPullRequestUrl?: string;
  updatedAt: string;
  redeployOnPush: boolean;
  watchPaths: string[];
  /** Vault secrets a deploy from the repository may reference; any other is refused. */
  allowedSecrets: string[];
  lastPush?: StackLastPush;
};

/** Must stay in sync with `LastPush` in modules/gitops/writeback.go. */
export type StackLastPush = {
  status: string;
  message: string;
  commit: string;
  finishedAt?: string;
};

export type StackGitSourceInput = {
  repoId: string;
  branch: string;
  composePath: string;
  envPath: string;
  writeback: WritebackMode;
  redeployOnPush: boolean;
  watchPaths: string[];
};

export type WritebackResult = {
  mode: WritebackMode;
  commit?: string;
  branch: string;
  unchanged: boolean;
  pullRequestUrl?: string;
  provider?: string;
  providerError?: string;
  withheld: string[];
};

export type WritebackConflict = {
  branch: string;
  path: string;
  recordedCommit: string;
  remoteCommit: string;
  remote: string;
  local: string;
  diff: string;
};

/** A conflict is an answer the dialog renders, not a failure to toast, so it comes back as data. */
export type WritebackOutcome =
  | { kind: 'done'; result: WritebackResult }
  | { kind: 'conflict'; conflict: WritebackConflict };

const NOT_LINKED = 'err.gitops.writeback.not_linked';
const CONFLICT = 'err.gitops.writeback.conflict';

const sourceKey = (stackName: string) => ['stacks', stackName, 'git-source'] as const;
const sourcePath = (stackName: string) => `/gitops/stacks/${encodeURIComponent(stackName)}/source`;

/** A stack with no link answers 404; that is the normal "not linked" state, so it reads as null. */
export function sourceOrNull(res: ApiResponse<StackGitSource>): StackGitSource | null {
  if (!res.success && res.code === NOT_LINKED) return null;
  return assertSuccess(res);
}

export function outcomeOf(res: ApiResponse<WritebackResult | WritebackConflict>): WritebackOutcome {
  if (!res.success && res.code === CONFLICT && res.data) {
    return { kind: 'conflict', conflict: res.data as WritebackConflict };
  }
  return { kind: 'done', result: assertSuccess(res) as WritebackResult };
}

export function shortSha(sha: string | undefined): string {
  return (sha ?? '').slice(0, 8);
}

/** The toast for a finished writeback; a conflict says nothing here because its dialog does. */
export function writebackSummary(outcome: WritebackOutcome, t: TFunction<'gitops'>): string {
  if (outcome.kind !== 'done') return '';
  const { result } = outcome;
  let message: string;
  if (result.unchanged) {
    message = t('writeback.toast.unchanged');
  } else if (result.mode === 'pull_request') {
    message = result.providerError
      ? t('writeback.toast.providerError', { branch: result.branch, error: result.providerError })
      : t('writeback.toast.pullRequest', { branch: result.branch });
  } else {
    message = t('writeback.toast.committed', { commit: shortSha(result.commit), branch: result.branch });
  }
  if (result.withheld?.length) {
    message = `${message} ${t('writeback.toast.withheld', { keys: result.withheld.join(', ') })}`;
  }
  return message;
}

export function useStackGitSource(stackName: string) {
  const canView = usePermission(PERM.GITOPS_VIEW);
  return useQuery({
    queryKey: sourceKey(stackName),
    queryFn: () => api.get<StackGitSource>(sourcePath(stackName)).then(sourceOrNull),
    enabled: !!stackName && canView,
  });
}

export function useSetStackGitSource(stackName: string) {
  const queryClient = useQueryClient();
  const { t } = useTranslation('gitops');
  return useMutation({
    mutationFn: (input: StackGitSourceInput) =>
      api.put<StackGitSource>(sourcePath(stackName), input).then(assertSuccess),
    meta: { success: t('writeback.toast.saved'), error: t('writeback.error.save') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: sourceKey(stackName) });
    },
  });
}

const ALLOWED_SECRET_DENIED = 'err.gitops.allowed_secrets.denied';

function deniedSecret(data: unknown): string {
  return typeof data === 'object' && data !== null && 'secret' in data && typeof data.secret === 'string'
    ? data.secret
    : '';
}

/** A refused secret is named in the envelope's data; the toast names it rather than the generic sentence. */
export function allowedSecretsOutcome<T>(res: ApiResponse<T>, deniedMessage: (secret: string) => string): T {
  if (!res.success && res.code === ALLOWED_SECRET_DENIED) {
    return assertSuccess({ ...res, code: undefined, error: deniedMessage(deniedSecret(res.data)) });
  }
  return assertSuccess(res);
}

export function useSetAllowedSecrets(stackName: string) {
  const queryClient = useQueryClient();
  const { t } = useTranslation('gitops');
  return useMutation({
    mutationFn: (secrets: string[]) =>
      api
        .put<StackGitSource>(`/gitops/stacks/${encodeURIComponent(stackName)}/allowed-secrets`, { secrets })
        .then((res) => allowedSecretsOutcome(res, (secret) => t('allowList.denied', { name: secret }))),
    meta: { success: t('allowList.saved'), error: t('allowList.saveError') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: sourceKey(stackName) });
    },
  });
}

export function useDeleteStackGitSource(stackName: string) {
  const queryClient = useQueryClient();
  const { t } = useTranslation('gitops');
  return useMutation({
    mutationFn: () => api.del(sourcePath(stackName)).then(assertSuccess),
    meta: { success: t('writeback.toast.unlinked'), error: t('writeback.error.save') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: sourceKey(stackName) });
    },
  });
}

export function useStackWriteback(stackName: string) {
  const queryClient = useQueryClient();
  const { t } = useTranslation('gitops');
  return useMutation({
    mutationFn: (input: { message: string; onTopOf?: string }) =>
      api
        .post<WritebackResult | WritebackConflict>(`/gitops/stacks/${encodeURIComponent(stackName)}/writeback`, input)
        .then(outcomeOf),
    meta: {
      success: (data: unknown) => writebackSummary(data as WritebackOutcome, t),
      error: t('writeback.error.writeback'),
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: sourceKey(stackName) });
    },
  });
}

export function useMergeStackPullRequest(stackName: string) {
  const queryClient = useQueryClient();
  const { t } = useTranslation('gitops');
  return useMutation({
    mutationFn: () =>
      api.post<unknown>(`/gitops/stacks/${encodeURIComponent(stackName)}/pull-request/merge`, {}).then(assertSuccess),
    meta: { success: t('writeback.mergeDone'), error: t('writeback.mergeFailed') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: sourceKey(stackName) });
    },
  });
}
