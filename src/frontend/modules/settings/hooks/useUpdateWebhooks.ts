// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { updatesKeys } from './queryKeys';

export type UpdateWebhookKind = 'generic' | 'dockerhub' | 'github' | 'harbor';

export const UPDATE_WEBHOOK_KINDS: readonly UpdateWebhookKind[] = ['generic', 'dockerhub', 'github', 'harbor'];

export type UpdateWebhook = {
  id: string;
  name: string;
  kind: UpdateWebhookKind;
  path: string;
  lastDeliveryAt: string;
  lastDeliveryStatus: string;
  createdAt: string;
  updatedAt: string;
  /** Empty means no limit on that axis. */
  policyIds: string[];
  environmentIds: string[];
};

/** Returned once by create and rotate; the secret cannot be read again. */
export type UpdateWebhookSecret = UpdateWebhook & { secret: string };

export function useUpdateWebhooks() {
  return useQuery({
    queryKey: updatesKeys.webhooks,
    queryFn: () => api.get<UpdateWebhook[]>('/updates/webhooks').then(assertSuccess),
  });
}

export function useCreateUpdateWebhook() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('settings');
  return useMutation({
    mutationFn: (input: { name: string; kind: UpdateWebhookKind }) =>
      api.post<UpdateWebhookSecret>('/updates/webhooks', input).then(assertSuccess),
    meta: { success: t('updates.webhooks.created'), error: t('updates.webhooks.createFailed') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: updatesKeys.webhooks });
    },
  });
}

export function useRotateUpdateWebhook() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('settings');
  return useMutation({
    mutationFn: (id: string) => api.post<UpdateWebhookSecret>(`/updates/webhooks/${id}/rotate`, {}).then(assertSuccess),
    meta: { success: t('updates.webhooks.rotated'), error: t('updates.webhooks.rotateFailed') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: updatesKeys.webhooks });
    },
  });
}

export function useDeleteUpdateWebhook() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('settings');
  return useMutation({
    mutationFn: (id: string) => api.del(`/updates/webhooks/${id}`).then(assertSuccess),
    meta: { success: t('updates.webhooks.deleted'), error: t('updates.webhooks.deleteFailed') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: updatesKeys.webhooks });
    },
  });
}

export function useSetUpdateWebhookScope() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('settings');
  return useMutation({
    mutationFn: (input: { id: string; policyIds: string[]; environmentIds: string[] }) =>
      api
        .put<UpdateWebhook>(`/updates/webhooks/${input.id}/scope`, {
          policyIds: input.policyIds,
          environmentIds: input.environmentIds,
        })
        .then(assertSuccess),
    meta: { success: t('updates.webhooks.scope.saved'), error: t('updates.webhooks.scope.saveFailed') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: updatesKeys.webhooks });
    },
  });
}
