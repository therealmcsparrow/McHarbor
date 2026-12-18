// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useSelectedEnvironment } from '../environment';
import type {
  ConnectInput,
  DeployInput,
  RetentionInput,
  ShipperInput,
  ShipperRow,
  ShipperTarget,
  StoreView,
  VaultSecret,
} from '../types';

const KEY = 'loki';

const scoped = (path: string, env: string) => `${path}?env=${encodeURIComponent(env)}`;

function useRefresh() {
  const client = useQueryClient();
  return () => client.invalidateQueries({ queryKey: [KEY] });
}

export function useStore() {
  const env = useSelectedEnvironment();
  return useQuery({
    queryKey: [KEY, 'store', env],
    queryFn: async () => assertSuccess(await api.get<StoreView>('/loki/store', { env })) ?? { configured: false },
    enabled: env !== '',
    refetchInterval: 30_000,
  });
}

export function useShippers() {
  const env = useSelectedEnvironment();
  return useQuery({
    queryKey: [KEY, 'shippers', env],
    queryFn: async () => assertSuccess(await api.get<ShipperRow[]>('/loki/shippers', { env })) ?? [],
    enabled: env !== '',
    refetchInterval: 30_000,
  });
}

export function useDeployStore() {
  const { t } = useTranslation('loki');
  const env = useSelectedEnvironment();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: async (input: DeployInput) => assertSuccess(await api.post<StoreView>(scoped('/loki/store', env), input)),
    meta: { success: t('toast.storeDeployed') },
    onSuccess: refresh,
  });
}

export function useConnectStore() {
  const { t } = useTranslation('loki');
  const env = useSelectedEnvironment();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: async (input: ConnectInput) =>
      assertSuccess(await api.post<StoreView>(scoped('/loki/store/connect', env), input)),
    meta: { success: t('toast.storeConnected') },
    onSuccess: refresh,
  });
}

/** Removes the store from the environment it runs on, which the caller passes. */
export function useRemoveStore() {
  const { t } = useTranslation('loki');
  const refresh = useRefresh();
  return useMutation({
    mutationFn: async (env: string) => assertSuccess(await api.del('/loki/store', { env })),
    meta: { success: t('toast.storeRemoved') },
    onSuccess: refresh,
  });
}

export function useTestStore() {
  const { t } = useTranslation('loki');
  const env = useSelectedEnvironment();
  return useMutation({
    mutationFn: async () => assertSuccess(await api.post(scoped('/loki/store/test', env), {})),
    meta: { success: t('toast.storeReachable') },
  });
}

export function useDeployShipper() {
  const { t } = useTranslation('loki');
  const refresh = useRefresh();
  return useMutation({
    mutationFn: async ({ env, input }: { env: string; input: ShipperInput }) =>
      assertSuccess(await api.post(scoped(`/loki/shippers/${encodeURIComponent(env)}`, env), input)),
    meta: { success: t('toast.shipperDeployed') },
    onSuccess: refresh,
  });
}

export function useRemoveShipper() {
  const { t } = useTranslation('loki');
  const refresh = useRefresh();
  return useMutation({
    mutationFn: async (env: string) => assertSuccess(await api.del(`/loki/shippers/${encodeURIComponent(env)}`, { env })),
    meta: { success: t('toast.shipperRemoved') },
    onSuccess: refresh,
  });
}

export function useSetRetention() {
  const { t } = useTranslation('loki');
  const refresh = useRefresh();
  return useMutation({
    mutationFn: async ({ env, input }: { env: string; input: RetentionInput }) =>
      assertSuccess(await api.put(scoped(`/loki/tenants/${encodeURIComponent(env)}`, env), input)),
    meta: { success: t('toast.retentionSaved') },
    onSuccess: refresh,
  });
}

/** The download carries the environment's push token; the server audits every one. */
export function useDownloadManifest() {
  return useMutation({
    mutationFn: async (env: string) => {
      const data = assertSuccess(
        await api.get<{ manifest: string }>(`/loki/shippers/${encodeURIComponent(env)}/manifest`, { env }),
      );
      const url = URL.createObjectURL(new Blob([data?.manifest ?? ''], { type: 'application/yaml' }));
      const a = document.createElement('a');
      a.href = url;
      a.download = `mcharbor-alloy-${env}.yaml`;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      URL.revokeObjectURL(url);
    },
  });
}

/** Whether a loaded plugin can apply a manifest to a cluster; asked of the host, never of a plugin. */
export function useApplierLoaded() {
  return useQuery({
    queryKey: [KEY, 'applier'],
    queryFn: async () =>
      (assertSuccess(await api.get<{ kind: string }[]>('/plugins/loader/capabilities')) ?? []).some(
        (c) => c.kind === 'kubernetes-apply',
      ),
    staleTime: 60_000,
  });
}

export function useShipperTargets(env: string, enabled: boolean) {
  return useQuery({
    queryKey: [KEY, 'targets', env],
    queryFn: async () => assertSuccess(await api.get<ShipperTarget[]>('/logs/stored/shipper/targets', { env })) ?? [],
    enabled: enabled && env !== '',
  });
}

/** The host fetches the manifest and hands it to the applier; it never reaches the browser. */
export function useApplyShipper() {
  const { t } = useTranslation('loki');
  const refresh = useRefresh();
  return useMutation({
    mutationFn: async (env: string) => assertSuccess(await api.post(scoped('/logs/stored/shipper/apply', env), {})),
    meta: { success: t('toast.shipperApplied') },
    onSuccess: refresh,
  });
}

export function useVaultSecrets(enabled: boolean) {
  const env = useSelectedEnvironment();
  return useQuery({
    queryKey: [KEY, 'vault', env],
    queryFn: async () =>
      assertSuccess(await api.get<{ items: VaultSecret[] }>('/secrets', { env, per_page: '1000' }))?.items ?? [],
    enabled: enabled && env !== '',
  });
}
