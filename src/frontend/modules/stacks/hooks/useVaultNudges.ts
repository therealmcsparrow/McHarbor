// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useEnvironmentStore } from '@resources/stores/environment';
import { SECRETS_QUERY_KEY } from '@resources/hooks/useSecretsList';

const NUDGES_KEY = 'stack-vault-nudges';

/** The stored keys the server flags as secret-looking and not dismissed. Keys only, no values. */
export function useVaultNudges(stackName: string, enabled: boolean) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: [NUDGES_KEY, envId, stackName],
    queryFn: () =>
      api
        .get<{ keys: string[] }>(
          `/stacks/${encodeURIComponent(stackName)}/env-vars/vault-nudges`,
          envId ? { env: envId } : {},
        )
        .then((r) => assertSuccess(r)?.keys ?? []),
    enabled,
  });
}

export type VaultMoveResult = { keys: string[]; vaulted: string[]; linked: string[]; vaultScope: string };

/** Moves stored rows into the vault server-side; the browser never sees the values. */
export function useMoveEnvToVault(stackName: string) {
  const { t } = useTranslation('stacks');
  const queryClient = useQueryClient();
  const envId = useEnvironmentStore((s) => s.currentId);
  return useMutation({
    mutationFn: (keys: string[]) =>
      api
        .post<VaultMoveResult>(
          `/stacks/${encodeURIComponent(stackName)}/env-vars/vault${envId ? `?env=${envId}` : ''}`,
          { rows: keys.map((key) => ({ key })), scope: 'stack' },
        )
        .then((r) => assertSuccess(r)),
    meta: { success: t('vaultNudge.moved'), error: t('vaultNudge.moveFailed') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [NUDGES_KEY] });
      void queryClient.invalidateQueries({ queryKey: ['stack-env-vars'] });
      void queryClient.invalidateQueries({ queryKey: [SECRETS_QUERY_KEY] });
    },
  });
}

/** Records "not a secret" for a key at its current value. */
export function useDismissVaultNudge(stackName: string) {
  const queryClient = useQueryClient();
  const envId = useEnvironmentStore((s) => s.currentId);
  return useMutation({
    mutationFn: (key: string) =>
      api
        .post<{ keys: string[] }>(
          `/stacks/${encodeURIComponent(stackName)}/env-vars/vault-nudges/dismiss${envId ? `?env=${envId}` : ''}`,
          { key },
        )
        .then((r) => assertSuccess(r)),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [NUDGES_KEY] });
    },
  });
}
