// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { api, type PaginatedData } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useEnvironmentStore } from '@resources/stores/environment';
import type { SecretLink } from '@resources/components/secrets/SecretField';

export type GitRepo = {
  id: string;
  name: string;
  url: string;
  branch: string;
  autoSync: boolean;
  lastSyncAt: string | null;
  lastSyncError: string | null;
  createdAt: string;
  authType?: string;
  hostKeys?: string;
  /** The API token and key passphrase are write-only; the server only says whether each is stored. */
  apiTokenSet?: boolean;
  sshPassphraseSet?: boolean;
  /** The vault secret each credential links, or null for an own value; never a value. */
  credentialRefLink?: SecretLink | null;
  apiTokenLink?: SecretLink | null;
  sshPassphraseLink?: SecretLink | null;
  syncInterval?: number;
  updatedAt?: string;
  environmentName?: string;
  lastDeployStatus?: string;
  lastDeployCommit?: string;
};

export function useGitRepos() {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: ['git-repos', envId],
    queryFn: () =>
      api
        .get<PaginatedData<GitRepo>>('/git', { per_page: '100', ...(envId ? { env: envId } : {}) })
        .then((r) => r.data?.items ?? []),
    refetchInterval: 30_000,
  });
}

export function useSyncRepo(t: (key: string) => string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.post(`/git/${id}/sync`).then(assertSuccess),
    meta: { success: t('git.mutationSynced') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['git-repos'] });
    },
  });
}

export type CreateRepoInput = {
  name: string;
  url: string;
  branch: string;
  authType?: string;
  credentialRef?: string;
  hostKeys?: string;
  apiToken?: string;
  sshPassphrase?: string;
  credentialRefSecretId?: string;
  apiTokenSecretId?: string;
  sshPassphraseSecretId?: string;
};

export function useCreateRepo(t: (key: string) => string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (data: CreateRepoInput) => api.post('/git', data).then(assertSuccess),
    meta: { success: t('git.mutationAdded') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['git-repos'] });
    },
  });
}

export function useRemoveRepo(t: (key: string) => string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.del(`/git/${id}`).then(assertSuccess),
    meta: { success: t('git.mutationRemoved') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['git-repos'] });
    },
  });
}

export const STATUS_VARIANT = (repo: GitRepo): 'success' | 'destructive' | 'secondary' => {
  if (repo.lastSyncError) return 'destructive';
  if (repo.lastSyncAt) return 'success';
  return 'secondary';
};
