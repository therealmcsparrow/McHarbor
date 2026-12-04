// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { envUrl } from '@core/api/env-url';
import { assertSuccess } from '@resources/utils/api-mutation';
import type { ConfigApplyResult, ConfigPlan } from './useConfigSync';

const BASE = '/gitops/stack-backups';
const PLANS_KEY = ['stack-git-backups'] as const;

export type StackGitBackupPlan = {
  id: string;
  name: string;
  repoId: string;
  /** Empty for a plan that covers every environment; fixed when the plan is created. */
  environmentId?: string;
  branch: string;
  pathPrefix: string;
  cron: string;
  enabled: boolean;
  nextRunAt?: string;
  lastRunAt?: string;
  lastStatus?: 'success' | 'unchanged' | 'failed';
  lastCommit?: string;
  lastError?: string;
};

export type StackGitBackupInput = {
  name: string;
  repoId: string;
  environmentId?: string;
  branch: string;
  pathPrefix: string;
  cron: string;
  enabled: boolean;
};

export type StackGitBackupRun = {
  id: string;
  status: 'success' | 'unchanged' | 'failed';
  commit?: string;
  changed: boolean;
  stacks: number;
};

/** One recorded run as `GET /gitops/stack-backups/{planId}/runs` lists it, newest first, at most 50. */
export type StackGitBackupRunRecord = StackGitBackupRun & {
  planId: string;
  trigger: 'manual' | 'scheduled';
  error?: string;
  startedAt: string;
  completedAt?: string;
};

export function useStackGitBackupRuns(planId: string | null) {
  return useQuery({
    queryKey: [...PLANS_KEY, planId, 'runs'],
    queryFn: () => api.get<StackGitBackupRunRecord[]>(`${BASE}/${planId}/runs`).then(assertSuccess),
    enabled: planId !== null,
  });
}

export type StackGitBackupCommit = { sha: string; message: string; author: string; when: string };

export type StackGitRestorePreview = { commit: string; plan: ConfigPlan };

export type StackGitRestoreRequest = { planId: string; commit: string; prune: boolean; fingerprint: string };

export function useStackGitBackupPlans() {
  return useQuery({
    queryKey: PLANS_KEY,
    queryFn: () => api.get<StackGitBackupPlan[]>(envUrl(BASE)).then(assertSuccess),
  });
}

export function useSaveStackGitBackupPlan() {
  const { t } = useTranslation('configsync');
  const queryClient = useQueryClient();
  return useMutation({
    // A create puts the environment on ?env= because the POST route gate reads scope from there;
    // HandleCreateBackupPlan then re-checks the body's environmentId.
    mutationFn: ({ id, input }: { id?: string; input: StackGitBackupInput }) =>
      (id
        ? api.put<StackGitBackupPlan>(`${BASE}/${id}`, input)
        : api.post<StackGitBackupPlan>(
            input.environmentId ? `${BASE}?env=${encodeURIComponent(input.environmentId)}` : BASE,
            input,
          )
      ).then(assertSuccess),
    meta: { error: t('stackGit.toast.saveFailed') },
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: PLANS_KEY }),
  });
}

export function useDeleteStackGitBackupPlan() {
  const { t } = useTranslation('configsync');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.del(`${BASE}/${id}`).then(assertSuccess),
    meta: { error: t('stackGit.toast.deleteFailed') },
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: PLANS_KEY }),
  });
}

export function useRunStackGitBackup() {
  const { t } = useTranslation('configsync');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.post<StackGitBackupRun>(`${BASE}/${id}/run`).then(assertSuccess),
    meta: { error: t('stackGit.toast.runFailed') },
    onSettled: () => void queryClient.invalidateQueries({ queryKey: PLANS_KEY }),
  });
}

export function useStackGitBackupCommits(planId: string | null) {
  return useQuery({
    queryKey: [...PLANS_KEY, planId, 'commits'],
    queryFn: () => api.get<StackGitBackupCommit[]>(`${BASE}/${planId}/commits`).then(assertSuccess),
    enabled: planId !== null,
    staleTime: 0,
  });
}

export function usePlanStackGitRestore() {
  const { t } = useTranslation('configsync');
  return useMutation({
    mutationFn: ({ planId, commit, prune }: { planId: string; commit: string; prune: boolean }) =>
      api.post<StackGitRestorePreview>(`${BASE}/${planId}/restore/plan`, { commit, prune }).then(assertSuccess),
    meta: { error: t('stackGit.restore.planFailed') },
  });
}

export function useApplyStackGitRestore() {
  const { t } = useTranslation('configsync');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ planId, ...body }: StackGitRestoreRequest) =>
      api.post<ConfigApplyResult>(`${BASE}/${planId}/restore/apply`, body).then(assertSuccess),
    meta: { error: t('stackGit.restore.applyFailed') },
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['stacks'] }),
  });
}
