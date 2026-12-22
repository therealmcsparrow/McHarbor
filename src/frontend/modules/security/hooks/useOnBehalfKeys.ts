// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import type { CreateAPIKeyResult } from './useAPIKeys';

/** Must equal SudoScopeOnBehalfKeys in core/auth/sudo.go, which the on-behalf routes check. */
export const ON_BEHALF_SUDO_SCOPE = 'api_keys.on_behalf';

/** The only permissions an on-behalf approval key may carry; the server refuses anything else. */
export const ON_BEHALF_SCOPES = ['approvals.view', 'approvals.decide'] as const;

export type OnBehalfStatus = {
  enabled: boolean;
  /** False for a workload identity principal, which can never be allowed on-behalf keys. */
  eligible: boolean;
  enabledBy: string;
  enabledAt: string | null;
  scopes: string[];
};

const key = (userId: string) => ['users', userId, 'on-behalf-keys'] as const;
const path = (userId: string) => `/users/${encodeURIComponent(userId)}/api-keys/on-behalf`;

export function useOnBehalfStatus(userId: string, enabled: boolean) {
  return useQuery({
    queryKey: key(userId),
    queryFn: () => api.get<OnBehalfStatus>(path(userId)).then(assertSuccess),
    enabled,
  });
}

/** Allows a service principal on-behalf approval keys. Needs a step-up window first. */
export function useAllowOnBehalf(userId: string) {
  const queryClient = useQueryClient();
  const { t } = useTranslation('security');
  return useMutation({
    mutationFn: () => api.put<OnBehalfStatus>(path(userId)).then(assertSuccess),
    meta: { success: () => t('onBehalf.toast.allowed') },
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: key(userId) }),
  });
}

/** Stops on-behalf keys; the server revokes every key the principal holds that a policy did not mint. */
export function useStopOnBehalf(userId: string) {
  const queryClient = useQueryClient();
  const { t } = useTranslation('security');
  return useMutation({
    mutationFn: (_: void) => api.del<OnBehalfStatus>(path(userId)).then(assertSuccess),
    meta: { success: () => t('onBehalf.toast.stopped') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: key(userId) });
      void queryClient.invalidateQueries({ queryKey: ['api-keys'] });
    },
  });
}

/** Mints an on-behalf approval key for a flagged principal; the secret comes back once. */
export function useCreateOnBehalfKey(userId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    // The result holds the secret, so it must not linger in the mutation cache.
    gcTime: 0,
    mutationFn: (body: { name: string; scopes: string[] }) =>
      api.post<CreateAPIKeyResult>(`/users/${encodeURIComponent(userId)}/api-keys`, body).then(assertSuccess),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['api-keys'] }),
  });
}
