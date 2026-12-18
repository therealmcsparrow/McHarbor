// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useCurrentEnvironmentId } from '../host-env';
import type { WafEvent, WafExclusion, WafExclusionInput, WafMode, WafOverview, WafSettings } from '../types';

const KEY = 'ingress';

function envQuery(envId: string): string {
  return `?env=${encodeURIComponent(envId)}`;
}

const MODE_RANK: Record<WafMode, number> = { off: 0, detect: 1, block: 2 };

/**
 * Which confirmation a mode change needs: the first enable on a stock controller recreates the
 * proxy ('switch'); a weaker mode lowers protection ('down'); anything else applies directly.
 */
export function modeChangeConfirm(from: WafMode, to: WafMode, switchRequired: boolean): 'switch' | 'down' | null {
  if (to !== 'off' && switchRequired) return 'switch';
  if (MODE_RANK[to] < MODE_RANK[from]) return 'down';
  return null;
}

export function useWaf(enabled: boolean) {
  const envId = useCurrentEnvironmentId();
  return useQuery({
    queryKey: [KEY, 'waf', envId],
    queryFn: () => api.get<WafOverview>('/ingress/waf', { env: envId }).then(assertSuccess),
    enabled: enabled && envId !== '',
  });
}

export function useWafEvents(enabled: boolean, routeId: string) {
  const envId = useCurrentEnvironmentId();
  return useQuery({
    queryKey: [KEY, 'waf', 'events', envId, routeId],
    queryFn: () =>
      api
        .get<WafEvent[]>('/ingress/waf/events', routeId ? { env: envId, route: routeId } : { env: envId })
        .then((r) => assertSuccess(r) ?? []),
    enabled: enabled && envId !== '',
    refetchInterval: 60_000,
  });
}

function useInvalidate() {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: [KEY] });
}

export function useSaveWafSettings() {
  const { t } = useTranslation('ingress');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (input: { paranoiaLevel: number; inboundThreshold: number; requestBodyLimitMiB: number }) =>
      api.put<WafSettings>(`/ingress/waf${envQuery(envId)}`, input).then(assertSuccess),
    meta: { success: t('waf.toast.settingsSaved'), error: t('waf.toast.settingsFailed') },
    onSuccess: invalidate,
  });
}

export type WafModeVariables = { routeId: string; mode: WafMode; confirm: boolean };

export function useSetRouteWafMode() {
  const { t } = useTranslation('ingress');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: ({ routeId, mode, confirm: confirmed }: WafModeVariables) =>
      api
        .put(`/ingress/routes/${encodeURIComponent(routeId)}/waf${envQuery(envId)}`, { mode, confirm: confirmed })
        .then(assertSuccess),
    meta: { success: t('waf.toast.modeSaved'), error: t('waf.toast.modeFailed') },
    onSuccess: invalidate,
  });
}

export function useAddWafExclusion() {
  const { t } = useTranslation('ingress');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: ({ routeId, input }: { routeId: string; input: WafExclusionInput }) =>
      api
        .post<WafExclusion>(`/ingress/routes/${encodeURIComponent(routeId)}/waf/exclusions${envQuery(envId)}`, input)
        .then(assertSuccess),
    meta: { success: t('waf.toast.exclusionAdded'), error: t('waf.toast.exclusionFailed') },
    onSuccess: invalidate,
  });
}

export function useRemoveWafExclusion() {
  const { t } = useTranslation('ingress');
  const envId = useCurrentEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: (exclusion: Pick<WafExclusion, 'id' | 'routeId'>) =>
      api
        .del(
          `/ingress/routes/${encodeURIComponent(exclusion.routeId)}/waf/exclusions/${encodeURIComponent(exclusion.id)}`,
          { env: envId },
        )
        .then(assertSuccess),
    meta: { success: t('waf.toast.exclusionRemoved') },
    onSuccess: invalidate,
  });
}
