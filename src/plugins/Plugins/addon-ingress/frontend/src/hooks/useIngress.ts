// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useCurrentEnvironmentId } from '../host-env';
import type { ControllerStatus, IngressRoute, RouteInput } from '../types';

const KEY = 'ingress';

function envQuery(envId: string): string {
  return `?env=${encodeURIComponent(envId)}`;
}

export function useControllerStatus() {
  const envId = useCurrentEnvironmentId();
  return useQuery({
    queryKey: [KEY, 'controller', envId],
    queryFn: () => api.get<ControllerStatus>('/ingress/controller', { env: envId }).then(assertSuccess),
    enabled: envId !== '',
    refetchInterval: 30_000,
  });
}

export function useRoutes(enabled: boolean) {
  const envId = useCurrentEnvironmentId();
  return useQuery({
    queryKey: [KEY, 'routes', envId],
    queryFn: () => api.get<IngressRoute[]>('/ingress/routes', { env: envId }).then((r) => assertSuccess(r) ?? []),
    enabled: enabled && envId !== '',
    refetchInterval: 60_000,
  });
}

function useInvalidate() {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: [KEY] });
}

export function useInstallController() {
  const { t } = useTranslation('ingress');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (acmeEmail: string) =>
      api.post(`/ingress/controller${envQuery(envId)}`, { acmeEmail }).then(assertSuccess),
    meta: { success: t('toast.installed'), error: t('toast.installFailed') },
    onSuccess: invalidate,
  });
}

export function useUninstallController() {
  const { t } = useTranslation('ingress');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (purge: boolean) =>
      api.del('/ingress/controller', { env: envId, purge: String(purge) }).then(assertSuccess),
    meta: { success: t('toast.uninstalled') },
    onSuccess: invalidate,
  });
}

export function useUpgradeController() {
  const { t } = useTranslation('ingress');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: () => api.post(`/ingress/controller/upgrade${envQuery(envId)}`, { confirm: true }).then(assertSuccess),
    meta: { success: t('controller.upgraded'), error: t('controller.upgradeFailed') },
    onSuccess: invalidate,
  });
}

export function useReloadController() {
  const { t } = useTranslation('ingress');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: () => api.post(`/ingress/controller/reload${envQuery(envId)}`, {}).then(assertSuccess),
    meta: { success: t('toast.reloaded'), error: t('toast.reloadFailed') },
    onSuccess: invalidate,
  });
}

export function useSaveRoute() {
  const { t } = useTranslation('ingress');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: ({ id, input }: { id?: string; input: RouteInput }) =>
      (id
        ? api.put<IngressRoute>(`/ingress/routes/${id}${envQuery(envId)}`, input)
        : api.post<IngressRoute>(`/ingress/routes${envQuery(envId)}`, input)
      ).then(assertSuccess),
    meta: { success: t('toast.routeSaved'), error: t('toast.routeSaveFailed') },
    onSuccess: invalidate,
  });
}

export function useDeleteRoute() {
  const { t } = useTranslation('ingress');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (id: string) => api.del(`/ingress/routes/${id}`, { env: envId }).then(assertSuccess),
    meta: { success: t('toast.routeDeleted') },
    onSuccess: invalidate,
  });
}
