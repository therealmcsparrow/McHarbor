// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useCurrentEnvironmentId } from '../host-env';
import type { Exposure, ExposureInput, Target, Tunnel, TunnelInput, VaultSecret } from '../types';

const KEY = 'tunnel';

function useInvalidate() {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: [KEY] });
}

export function useTunnels() {
  const envId = useCurrentEnvironmentId();
  return useQuery({
    queryKey: [KEY, 'tunnels', envId],
    queryFn: () => api.get<Tunnel[]>('/tunnel/tunnels', { env: envId }).then((r) => assertSuccess(r) ?? []),
    enabled: envId !== '',
    refetchInterval: 30_000,
  });
}

export function useExposures(tunnelId: string, enabled: boolean) {
  const envId = useCurrentEnvironmentId();
  return useQuery({
    queryKey: [KEY, 'exposures', envId, tunnelId],
    queryFn: () =>
      api.get<Exposure[]>(`/tunnel/tunnels/${tunnelId}/exposures`, { env: envId }).then((r) => assertSuccess(r) ?? []),
    enabled: enabled && envId !== '',
  });
}

/** The containers this tunnel may publish: the stack's services, or the environment's containers. */
export function useTargets(tunnelId: string, enabled: boolean) {
  const envId = useCurrentEnvironmentId();
  return useQuery({
    queryKey: [KEY, 'targets', envId, tunnelId],
    queryFn: () =>
      api.get<Target[]>(`/tunnel/tunnels/${tunnelId}/targets`, { env: envId }).then((r) => assertSuccess(r) ?? []),
    enabled: enabled && envId !== '',
  });
}

/** The vault names the create dialog offers. Never a value; the server reads it when the connector starts. */
export function useVaultSecrets(enabled: boolean) {
  const envId = useCurrentEnvironmentId();
  return useQuery({
    queryKey: [KEY, 'vault-secrets', envId],
    enabled: enabled && envId !== '',
    queryFn: async () =>
      assertSuccess(await api.get<{ items: VaultSecret[] }>('/secrets', { env: envId, per_page: '1000' }))?.items ?? [],
  });
}

export function useCreateTunnel() {
  const { t } = useTranslation('tunnel');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (input: TunnelInput) =>
      api.post<Tunnel>(`/tunnel/tunnels?env=${encodeURIComponent(envId)}`, input).then(assertSuccess),
    meta: { success: t('toast.created'), error: t('toast.createFailed') },
    onSuccess: invalidate,
  });
}

export function useExpose(tunnelId: string) {
  const { t } = useTranslation('tunnel');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (input: ExposureInput) =>
      api
        .post<Exposure>(`/tunnel/tunnels/${tunnelId}/exposures?env=${encodeURIComponent(envId)}`, input)
        .then(assertSuccess),
    meta: { success: t('toast.exposed'), error: t('toast.exposeFailed') },
    onSuccess: invalidate,
  });
}

export function useUnexpose(tunnelId: string) {
  const { t } = useTranslation('tunnel');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (exposureId: string) =>
      api.del(`/tunnel/tunnels/${tunnelId}/exposures/${exposureId}`, { env: envId }).then(assertSuccess),
    meta: { success: t('toast.unexposed') },
    onSuccess: invalidate,
  });
}

export function useRemoveTunnel() {
  const { t } = useTranslation('tunnel');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: ({ id, force }: { id: string; force: boolean }) =>
      api.del(`/tunnel/tunnels/${id}`, { env: envId, force: String(force) }).then(assertSuccess),
    meta: { success: t('toast.removed') },
    onSuccess: invalidate,
  });
}

export function useSweep() {
  const { t } = useTranslation('tunnel');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: () => api.post(`/tunnel/sweep?env=${encodeURIComponent(envId)}`, {}).then(assertSuccess),
    meta: { success: t('toast.swept') },
    onSuccess: invalidate,
  });
}
