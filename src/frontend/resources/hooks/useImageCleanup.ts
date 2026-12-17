// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { useEnvironmentStore } from '@resources/stores/environment';
import { assertSuccess } from '@resources/utils/api-mutation';

export type PruneOptions = {
  olderThanDays: number;
  keepLabels: string[];
  danglingOnly: boolean;
  dryRun?: boolean;
};

export type PruneReason = 'unused' | 'older_than' | 'dangling';

export type PruneCandidate = {
  id: string;
  name: string;
  size: number;
  ageDays: number;
  reason: PruneReason;
};

export type PruneOutcome = {
  dryRun: boolean;
  candidates: PruneCandidate[];
  SpaceReclaimed: number;
  errors?: string[];
};

export type CleanupResult = {
  removed: number;
  bytesFreed: number;
  errors?: string[];
  error?: string;
  skipped?: string;
};

export type CleanupSchedule = {
  id: string;
  environmentId: string;
  enabled: boolean;
  cron: string;
  olderThanDays: number;
  keepLabels: string[];
  danglingOnly: boolean;
  lastRunAt: string;
  lastResult: CleanupResult | null;
  nextRunAt: string;
  updatedAt: string;
};

export type CleanupScheduleInput = Pick<
  CleanupSchedule,
  'enabled' | 'cron' | 'olderThanDays' | 'keepLabels' | 'danglingOnly'
>;

export const DEFAULT_OLDER_THAN_DAYS = 14;

/** Splits the comma-separated label field into the trimmed, non-empty rules the server takes. */
export function parseKeepLabels(text: string): string[] {
  return text
    .split(',')
    .map((label) => label.trim())
    .filter((label) => label !== '');
}

/** Lists what a prune with these options would remove, removing nothing. */
export function usePrunePreview() {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useMutation({
    mutationFn: (options: PruneOptions) =>
      api
        .post<PruneOutcome>(`/images/prune${envId ? `?env=${envId}` : ''}`, { ...options, dryRun: true })
        .then(assertSuccess),
  });
}

function useScheduleKey() {
  const envId = useEnvironmentStore((s) => s.currentId);
  return { envId, queryKey: ['images', 'cleanup-schedule', envId] as const };
}

export function useImageCleanupSchedule(enabled = true) {
  const { envId, queryKey } = useScheduleKey();
  return useQuery({
    queryKey,
    queryFn: () =>
      api.get<CleanupSchedule | null>('/images/cleanup-schedule', envId ? { env: envId } : {}).then(assertSuccess),
    enabled: enabled && !!envId,
  });
}

export function useSaveImageCleanupSchedule() {
  const { t } = useTranslation('images');
  const queryClient = useQueryClient();
  const { envId, queryKey } = useScheduleKey();
  return useMutation({
    mutationFn: (input: CleanupScheduleInput) =>
      api.put<CleanupSchedule>(`/images/cleanup-schedule?env=${envId ?? ''}`, input).then(assertSuccess),
    meta: { success: t('cleanup.toast.saved') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey });
    },
  });
}

export function useDeleteImageCleanupSchedule() {
  const { t } = useTranslation('images');
  const queryClient = useQueryClient();
  const { envId, queryKey } = useScheduleKey();
  return useMutation({
    mutationFn: () => api.del(`/images/cleanup-schedule`, { env: envId ?? '' }).then(assertSuccess),
    meta: { success: t('cleanup.toast.deleted') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey });
    },
  });
}
