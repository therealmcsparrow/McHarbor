// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { createPasskey, type CreationOptionsJSON } from '@resources/utils/webauthn';

export type Passkey = {
  id: string;
  name: string;
  /** False when it was made for an earlier web address. */
  usable: boolean;
  synced: boolean;
  lastUsedAt: string | null;
  createdAt: string;
};

export type PasskeySettings = { origin: string; host: string; forHost: number; other: number };

export type StepUp = { password?: string; totpCode?: string };

const SCOPE = 'passkeys.manage';

function stepUp({ password, totpCode }: StepUp) {
  return api.post('/auth/sudo', { scope: SCOPE, password, totpCode }).then(assertSuccess);
}

/** The caller's passkeys, or those of userId for an administrator. */
export function usePasskeyList(userId?: string) {
  const path = userId ? `/users/${encodeURIComponent(userId)}/passkeys` : '/passkeys';
  return useQuery({
    queryKey: ['passkeys', 'list', userId ?? 'self'],
    queryFn: () => api.get<Passkey[]>(path).then(assertSuccess),
  });
}

function useRefreshPasskeys() {
  const queryClient = useQueryClient();
  return () => void queryClient.invalidateQueries({ queryKey: ['passkeys'] });
}

/** Confirms who is asking, makes the passkey on this device and stores it. */
export function useAddPasskey() {
  const { t } = useTranslation('passkeys');
  const refresh = useRefreshPasskeys();
  return useMutation({
    gcTime: 0,
    meta: { inlineError: true, success: () => t('toast.added') },
    mutationFn: async ({ label, ...proof }: StepUp & { label: string }) => {
      await stepUp(proof);
      const options = await api.post<CreationOptionsJSON>('/passkeys/register/begin').then(assertSuccess);
      const credential = await createPasskey(options);
      return api.post<Passkey>('/passkeys/register/finish', { name: label, credential }).then(assertSuccess);
    },
    onSuccess: refresh,
  });
}

/** Removes one of the caller's own passkeys, after a step-up. */
export function useRemovePasskey() {
  const { t } = useTranslation('passkeys');
  const refresh = useRefreshPasskeys();
  return useMutation({
    gcTime: 0,
    meta: { inlineError: true, success: () => t('toast.removed') },
    mutationFn: async ({ id, ...proof }: StepUp & { id: string }) => {
      await stepUp(proof);
      return api.del(`/passkeys/${id}`).then(assertSuccess);
    },
    onSuccess: refresh,
  });
}

/** Removes a passkey of another user, for one who lost a device. */
export function useRemoveUserPasskey(userId: string) {
  const { t } = useTranslation('passkeys');
  const refresh = useRefreshPasskeys();
  return useMutation({
    meta: { success: () => t('toast.removed') },
    mutationFn: (id: string) => api.del(`/users/${encodeURIComponent(userId)}/passkeys/${id}`).then(assertSuccess),
    onSuccess: refresh,
  });
}

export function usePasskeySettings() {
  return useQuery({
    queryKey: ['passkeys', 'settings'],
    queryFn: () => api.get<PasskeySettings>('/passkeys/settings').then(assertSuccess),
  });
}

export function useSavePasskeySettings() {
  const { t } = useTranslation('passkeys');
  const refresh = useRefreshPasskeys();
  return useMutation({
    meta: { inlineError: true, success: () => t('toast.saved') },
    mutationFn: (address: string) =>
      api.put<PasskeySettings>('/passkeys/settings', { origin: address }).then(assertSuccess),
    onSuccess: refresh,
  });
}
