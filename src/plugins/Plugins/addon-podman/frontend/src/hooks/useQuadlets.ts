// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useEnvironmentId } from '../host-env';
import type { QuadletAction, QuadletList } from '../types';

const KEY = ['podman', 'quadlets'] as const;

function envQuery(envId: string): string {
  return `?env=${encodeURIComponent(envId)}`;
}

function quadletPath(unit: string): string {
  return `/podman/quadlets/${encodeURIComponent(unit)}`;
}

export function useQuadlets(enabled: boolean) {
  const envId = useEnvironmentId();
  return useQuery({
    queryKey: [...KEY, envId],
    queryFn: () => api.get<QuadletList>('/podman/quadlets', { env: envId }).then(assertSuccess),
    enabled: enabled && envId !== '',
    refetchInterval: 15_000,
  });
}

/** The unit text is fetched only while the editor is open, because it may carry secrets. */
export function useQuadletContent(unit: string | null) {
  const envId = useEnvironmentId();
  return useQuery({
    queryKey: [...KEY, envId, 'content', unit],
    queryFn: () =>
      api.get<{ name: string; content: string }>(quadletPath(unit ?? ''), { env: envId }).then(assertSuccess),
    enabled: envId !== '' && unit !== null,
    gcTime: 0,
  });
}

function useInvalidate() {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: KEY });
}

export function useSaveQuadlet() {
  const { t } = useTranslation('podman');
  const envId = useEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: ({ name: unit, content }: { name: string; content: string }) =>
      api.put(`${quadletPath(unit)}${envQuery(envId)}`, { content }).then(assertSuccess),
    meta: { success: t('toast.quadletSaved'), error: t('toast.quadletSaveFailed') },
    onSuccess: invalidate,
  });
}

export function useRemoveQuadlet() {
  const { t } = useTranslation('podman');
  const envId = useEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: ({ name: unit }: { name: string }) => api.del(quadletPath(unit), { env: envId }).then(assertSuccess),
    meta: { success: t('toast.quadletRemoved'), error: t('toast.quadletRemoveFailed') },
    onSuccess: invalidate,
  });
}

export function useQuadletAction() {
  const { t } = useTranslation('podman');
  const envId = useEnvironmentId();
  const invalidate = useInvalidate();
  return useMutation({
    mutationFn: ({ name: unit, action }: { name: string; action: QuadletAction }) =>
      api.post(`${quadletPath(unit)}/${action}${envQuery(envId)}`, {}).then(assertSuccess),
    meta: { success: t('toast.quadletActionDone'), error: t('toast.quadletActionFailed') },
    onSuccess: invalidate,
  });
}
