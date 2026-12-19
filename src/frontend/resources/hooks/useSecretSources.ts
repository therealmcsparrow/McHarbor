// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { envUrl } from '@core/api/env-url';
import { useEnvironmentStore } from '@resources/stores/environment';
import { assertSuccess } from '@resources/utils/api-mutation';

export const SECRET_SOURCES_QUERY_KEY = 'secret-sources';

export type SecretSourceMode = 'copy' | 'cache' | 'live';

/** Mirrors modules/secrets.SecretSource. Config holds non-secret settings only. */
export type SecretSource = {
  id: string;
  name: string;
  providerType: string;
  /** Absent for an installation-wide source; otherwise only that environment may reference it. */
  environmentId?: string;
  config: Record<string, string>;
  credentialsSecretId: string;
  mode: SecretSourceMode;
  cacheTtlSeconds: number;
  lastTestAt?: string;
  lastTestOk?: boolean;
  lastTestCode?: string;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
  available: boolean;
};

/** Mirrors modules/secrets.SourceRequest: the login is a vault secret id, never a value. */
export type SecretSourceInput = {
  name: string;
  providerType: string;
  environmentId: string;
  config: Record<string, string>;
  credentialsSecretId: string;
  mode: SecretSourceMode;
  cacheTtlSeconds: number;
};

export type SecretSourceTestResult = { ok: boolean; reason?: string };

/** The `${secret:ext://<source>/<path>[#field]}` text a deploy resolves through a source. */
export function externalReference(source: string, path: string, field: string): string {
  const cleanPath = path.trim().replace(/^\/+/, '');
  const cleanField = field.trim();
  return `\${secret:ext://${source}/${cleanPath}${cleanField ? `#${cleanField}` : ''}}`;
}

// The server lists only the sources the caller may view where each one lives; the current
// environment goes along so the route gate accepts someone whose rights are per environment.
export function useSecretSources(enabled = true) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: [SECRET_SOURCES_QUERY_KEY, envId],
    queryFn: () => api.get<SecretSource[]>(envUrl('/secrets/sources')).then((r) => assertSuccess(r) ?? []),
    enabled,
  });
}

export function useSaveSecretSource() {
  const { t } = useTranslation('secrets');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, input }: { id?: string; input: SecretSourceInput }) =>
      (id
        ? api.put<SecretSource>(`/secrets/sources/${id}`, input)
        : api.post<SecretSource>('/secrets/sources', input)
      ).then(assertSuccess),
    meta: { success: t('sources.toast.saved') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [SECRET_SOURCES_QUERY_KEY] });
    },
  });
}

export function useDeleteSecretSource() {
  const { t } = useTranslation('secrets');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.del(`/secrets/sources/${id}`).then(assertSuccess),
    meta: { success: t('sources.toast.deleted') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [SECRET_SOURCES_QUERY_KEY] });
    },
  });
}

export function useTestSecretSource() {
  const queryClient = useQueryClient();
  return useMutation({
    // secrets.use is checked where the source lives, so the request names the source's own
    // environment rather than the one currently selected.
    mutationFn: (source: Pick<SecretSource, 'id' | 'environmentId'>) =>
      api
        .post<SecretSourceTestResult>(
          `/secrets/sources/${source.id}/test${source.environmentId ? `?env=${encodeURIComponent(source.environmentId)}` : ''}`,
          {},
        )
        .then((r) => assertSuccess(r)),
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: [SECRET_SOURCES_QUERY_KEY] });
    },
  });
}

export function useSyncSecretSource() {
  const { t } = useTranslation('secrets');
  return useMutation({
    mutationFn: (ref: string) => api.post<{ ref: string }>('/secrets/sources/sync', { ref }).then(assertSuccess),
    meta: { success: t('sources.toast.synced') },
  });
}
