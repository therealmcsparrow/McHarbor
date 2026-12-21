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
  /** A native agent can run the TPM setup on this environment's host. */
  agentSetup?: boolean;
  defaultRoot?: string;
  /** The last setup check; stale when its root differs from `root`. */
  verification?: SealedVerification;
};

/** What a setup check found: verified by the agent, set up by hand (marker only), or failed. */
export type SealedVerification = {
  state: 'verified' | 'manual' | 'failed';
  by: 'agent' | 'marker';
  root: string;
  at?: string;
  checks?: Partial<Record<'tpm2Present' | 'luksOpen' | 'tpmKeyslot' | 'mounted' | 'beforeDocker' | 'marker', boolean>>;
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
    // The plaintext must not outlive the dialog in the MutationCache.
    gcTime: 0,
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
    // The passphrase is the mutation's variables; it must not linger in the MutationCache.
    gcTime: 0,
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

/** useSetupSealedStorage runs the TPM setup through the environment's native agent; the caller opens a step-up window first. */
export function useSetupSealedStorage(envId: string | undefined) {
  const { t } = useTranslation('secrets');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: { root: string; sizeBytes: number }) =>
      api
        .post<SealedStorageState>(`/secrets/sealed-storage/${encodeURIComponent(envId ?? '')}/setup`, input)
        .then(assertSuccess),
    meta: { success: t('sealedSetup.done'), inlineError: true },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [SEALED_KEY, 'storage', envId ?? ''] });
    },
  });
}

/** useVerifySealedStorage re-checks an environment's sealed root; it needs the permission only. */
export function useVerifySealedStorage(envId: string | undefined) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: { root?: string }) =>
      api
        .post<SealedStorageState>(`/secrets/sealed-storage/${encodeURIComponent(envId ?? '')}/verify`, input)
        .then(assertSuccess),
    meta: { inlineError: true },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [SEALED_KEY, 'storage', envId ?? ''] });
    },
  });
}
