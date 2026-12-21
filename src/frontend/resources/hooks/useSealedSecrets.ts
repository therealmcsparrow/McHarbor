// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

/** One file of a sealed mount: name and size only. */
export type SealedFile = { name: string; size: number };

/** One sealed file's content, returned only after the view was audited. */
export type SealedFileContent = { path: string; content: string };

/** The active backup key's metadata; never the passphrase. */
export type BackupKeyStatus = {
  configured: boolean;
  keyId?: string;
  setBy?: string;
  setAt?: string;
  previousKeys: number;
};

/** Where an environment keeps its sealed volumes. */
export type SealedStorageState = {
  envId: string;
  mode: 'plain' | 'tpm';
  root: string;
  verifiedState: string;
  verifiedAt: string;
  tpmSupported: boolean;
  unsupportedReason?: string;
};

const SEALED_KEY = 'sealed-secrets';

/** useSealedFiles lists a sealed mount's files; it never caches them, and a step-up refusal is not retried. */
export function useSealedFiles(owner: string, envId: string | undefined, enabled: boolean) {
  return useQuery({
    queryKey: [SEALED_KEY, 'files', owner, envId ?? ''],
    queryFn: () =>
      api
        .get<SealedFile[]>(`/secrets/sealed/${encodeURIComponent(owner)}/files`, envId ? { env: envId } : {})
        .then((r) => assertSuccess(r) ?? []),
    enabled: enabled && owner !== '',
    gcTime: 0,
    retry: false,
  });
}

/** useSealedFileContent reads one sealed file; a mutation so the content never reaches the query cache. */
export function useSealedFileContent(owner: string, envId: string | undefined) {
  return useMutation({
    mutationFn: (path: string) =>
      api
        .get<SealedFileContent>(`/secrets/sealed/${encodeURIComponent(owner)}/content`, {
          path,
          ...(envId ? { env: envId } : {}),
        })
        .then(assertSuccess),
    meta: { inlineError: true },
  });
}

/** useBackupKeyStatus reads the active backup key's metadata. */
export function useBackupKeyStatus(enabled = true) {
  return useQuery({
    queryKey: [SEALED_KEY, 'backup-key'],
    queryFn: () => api.get<BackupKeyStatus>('/secrets/backup-key').then(assertSuccess),
    enabled,
  });
}

/** useSetBackupKey sets a new backup passphrase; the caller opens a step-up window first. */
export function useSetBackupKey() {
  const { t } = useTranslation('secrets');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: { passphrase: string; keyId?: string }) =>
      api.put<BackupKeyStatus>('/secrets/backup-key', input).then(assertSuccess),
    meta: { success: t('sealed.backupKey.saved'), inlineError: true },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [SEALED_KEY, 'backup-key'] });
    },
  });
}

/** useSealedStorage reads an environment's sealed storage mode. */
export function useSealedStorage(envId: string | undefined) {
  return useQuery({
    queryKey: [SEALED_KEY, 'storage', envId ?? ''],
    queryFn: () =>
      api.get<SealedStorageState>(`/secrets/sealed-storage/${encodeURIComponent(envId ?? '')}`).then(assertSuccess),
    enabled: Boolean(envId),
  });
}

/** useSetSealedStorage switches an environment's storage mode; the caller opens a step-up window first. */
export function useSetSealedStorage(envId: string | undefined) {
  const { t } = useTranslation('secrets');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: { mode: 'plain' | 'tpm' }) =>
      api
        .put<SealedStorageState>(`/secrets/sealed-storage/${encodeURIComponent(envId ?? '')}`, input)
        .then(assertSuccess),
    meta: { success: t('sealed.storage.saved'), inlineError: true },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [SEALED_KEY, 'storage', envId ?? ''] });
    },
  });
}
