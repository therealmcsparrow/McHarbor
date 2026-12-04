// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

export type DrainMoved = { id: string; name: string; target: string };
export type DrainFailed = { id: string; name: string; reason: string };
export type DrainSubjectResult = {
  subjectType: string;
  plugin: string;
  labelKey: string;
  labelNs: string;
  moved: DrainMoved[];
  failed: DrainFailed[];
  error?: string;
};
export type DrainReport = { ranAt: string; subjects: DrainSubjectResult[] };

export type ExitMaintenanceResult = { message: string; restoreReport?: DrainReport | null };

export type MaintenanceState = {
  environmentId: string;
  environmentName: string;
  reason: string;
  until?: string;
  drain: boolean;
  drainReport?: DrainReport;
  source: 'manual' | 'schedule';
  windowId?: string;
  startedBy: string;
  startedAt: string;
};

export type DrainPlanItem = { id: string; name: string; movable: boolean; target?: string; reason?: string };
export type DrainPlanSubject = {
  subjectType: string;
  plugin: string;
  labelKey: string;
  labelNs: string;
  items: DrainPlanItem[];
  error?: string;
};
export type DrainPlan = { subjects: DrainPlanSubject[] };

export type MaintenanceWindow = {
  id: string;
  name: string;
  cron: string;
  durationMinutes: number;
  reason: string;
  enabled: boolean;
  drain: boolean;
  nextRunAt?: string;
};

export type EnterMaintenanceInput = { reason: string; until?: string; drain: boolean };
export type WindowInput = {
  name: string;
  cron: string;
  durationMinutes: number;
  reason: string;
  enabled: boolean;
  drain: boolean;
};

export const maintenanceKey = ['maintenance'] as const;
const base = (envId: string) => `/maintenance/${encodeURIComponent(envId)}`;

/** Polled so a timed exit or another operator's change reaches every open page without a reload. */
export function useMaintenanceList() {
  return useQuery({
    queryKey: [...maintenanceKey, 'list'],
    refetchInterval: 30_000,
    retry: false,
    queryFn: () => api.get<MaintenanceState[]>('/maintenance').then(assertSuccess),
  });
}

export function useMaintenanceState(envId: string) {
  return useQuery({
    queryKey: [...maintenanceKey, 'state', envId],
    enabled: Boolean(envId),
    retry: false,
    queryFn: () => api.get<MaintenanceState | null>(base(envId)).then(assertSuccess),
  });
}

export function useDrainPlan(envId: string, enabled: boolean) {
  return useQuery({
    queryKey: [...maintenanceKey, 'plan', envId],
    enabled: Boolean(envId) && enabled,
    retry: false,
    // Workloads may have moved since the last look, so reopening MaintenanceEnterDialog never shows the old plan.
    gcTime: 0,
    queryFn: () => api.get<DrainPlan>(`${base(envId)}/drain-plan`).then(assertSuccess),
  });
}

export function useMaintenanceWindows(envId: string) {
  return useQuery({
    queryKey: [...maintenanceKey, 'windows', envId],
    enabled: Boolean(envId),
    retry: false,
    queryFn: () => api.get<MaintenanceWindow[]>(`${base(envId)}/windows`).then(assertSuccess),
  });
}

function useMaintenanceMutation<TVariables, TData>(
  request: (variables: TVariables) => Promise<TData>,
  success: string,
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: request,
    meta: { success },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: maintenanceKey });
    },
  });
}

export function useEnterMaintenance(envId: string) {
  const { t } = useTranslation('environments');
  return useMaintenanceMutation(
    (input: EnterMaintenanceInput) => api.put<MaintenanceState>(base(envId), input).then(assertSuccess),
    t('maintenance.toast.entered'),
  );
}

export function useExitMaintenance(envId: string) {
  const { t } = useTranslation('environments');
  return useMaintenanceMutation(
    (_: void) => api.del<ExitMaintenanceResult>(base(envId)).then(assertSuccess),
    t('maintenance.toast.exited'),
  );
}

export function useRunDrain(envId: string) {
  const { t } = useTranslation('environments');
  return useMaintenanceMutation(
    (_: void) => api.post<DrainReport>(`${base(envId)}/drain`, {}).then(assertSuccess),
    t('maintenance.toast.drained'),
  );
}

export function useCreateMaintenanceWindow(envId: string) {
  const { t } = useTranslation('environments');
  return useMaintenanceMutation(
    (input: WindowInput) => api.post<MaintenanceWindow>(`${base(envId)}/windows`, input).then(assertSuccess),
    t('maintenance.toast.windowCreated'),
  );
}

export function useDeleteMaintenanceWindow(envId: string) {
  const { t } = useTranslation('environments');
  return useMaintenanceMutation(
    (id: string) => api.del<unknown>(`${base(envId)}/windows/${encodeURIComponent(id)}`).then(assertSuccess),
    t('maintenance.toast.windowDeleted'),
  );
}
