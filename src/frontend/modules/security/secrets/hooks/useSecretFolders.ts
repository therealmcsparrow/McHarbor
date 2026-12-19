// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { useEnvironmentStore } from '@resources/stores/environment';
import { SECRETS_QUERY_KEY } from '@resources/hooks/useSecretsList';
import { assertSuccess } from '@resources/utils/api-mutation';
import type { SecretBulkInput, SecretBulkResult, SecretFolder, SecretFolderGrant } from '../types';

const FOLDERS_KEY = [SECRETS_QUERY_KEY, 'folders'] as const;

function envParams(envId: string | null | undefined): Record<string, string> {
  return envId ? { env: envId } : {};
}

function envSuffix(envId: string | null | undefined): string {
  return envId ? `?env=${envId}` : '';
}

/** The folder tree the caller may see; the server leaves out every folder whose grants hide it. */
export function useSecretFolders() {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: [...FOLDERS_KEY, envId],
    queryFn: () => api.get<SecretFolder[]>('/secrets/folders', envParams(envId)).then((r) => assertSuccess(r) ?? []),
  });
}

/** A folder's grants; only an administrator (secrets.manage_global) may read them. */
export function useFolderGrants(path: string | null) {
  return useQuery({
    queryKey: [...FOLDERS_KEY, 'grants', path],
    queryFn: () =>
      api.get<SecretFolderGrant[]>('/secrets/folders/grants', { path: path ?? '' }).then((r) => assertSuccess(r) ?? []),
    enabled: Boolean(path),
  });
}

/** Every vault list and the tree change together when a folder or a grant does. */
function useInvalidateVault() {
  const queryClient = useQueryClient();
  return () => {
    void queryClient.invalidateQueries({ queryKey: [SECRETS_QUERY_KEY] });
  };
}

export function useSetFolderGrants() {
  const { t } = useTranslation('secrets');
  const invalidate = useInvalidateVault();
  return useMutation({
    mutationFn: ({ path, grants }: { path: string; grants: SecretFolderGrant[] }) =>
      api.put<SecretFolderGrant[]>('/secrets/folders/grants', { path, grants }).then((r) => assertSuccess(r) ?? []),
    meta: { success: t('folders.toast.grantsSaved') },
    onSuccess: invalidate,
  });
}

export function useCreateFolder() {
  const { t } = useTranslation('secrets');
  const envId = useEnvironmentStore((s) => s.currentId);
  const invalidate = useInvalidateVault();
  return useMutation({
    mutationFn: (path: string) =>
      api.post(`/secrets/folders${envSuffix(envId)}`, { path }).then((r) => {
        assertSuccess(r);
      }),
    meta: { success: t('folders.toast.created') },
    onSuccess: invalidate,
  });
}

export function useRenameFolder() {
  const { t } = useTranslation('secrets');
  const envId = useEnvironmentStore((s) => s.currentId);
  const invalidate = useInvalidateVault();
  return useMutation({
    mutationFn: ({ from, to }: { from: string; to: string }) =>
      api.post(`/secrets/folders/rename${envSuffix(envId)}`, { from, to }).then((r) => {
        assertSuccess(r);
      }),
    meta: { success: t('folders.toast.renamed') },
    onSuccess: invalidate,
  });
}

export function useDeleteFolder() {
  const { t } = useTranslation('secrets');
  const envId = useEnvironmentStore((s) => s.currentId);
  const invalidate = useInvalidateVault();
  return useMutation({
    mutationFn: (path: string) =>
      api.del('/secrets/folders', { path, ...envParams(envId) }).then((r) => {
        assertSuccess(r);
      }),
    meta: { success: t('folders.toast.deleted') },
    onSuccess: invalidate,
  });
}

/** Moves and tags many secrets; the server checks each row and reports the ones it skipped. */
export function useBulkSecrets() {
  const envId = useEnvironmentStore((s) => s.currentId);
  const invalidate = useInvalidateVault();
  return useMutation({
    mutationFn: (input: SecretBulkInput) =>
      api
        .post<SecretBulkResult>(`/secrets/bulk${envSuffix(envId)}`, input)
        .then((r) => assertSuccess(r) ?? { updated: [], skipped: [] }),
    onSuccess: invalidate,
  });
}
