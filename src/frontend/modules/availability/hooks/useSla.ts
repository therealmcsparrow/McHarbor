// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import type { Allowance, AllowanceFigure } from '@resources/utils/allowance';
import { assertSuccess } from '@resources/utils/api-mutation';
import type { AvailabilityStatus, AvailabilitySubjectType } from './useAvailability';

/** Must stay in sync with `SLAFigure` in modules/availability/sla.go. */
type SlaFigure = {
  target: number | null;
  percent: number | null;
  allowedSeconds: number;
  usedSeconds: number;
  met: boolean | null;
};

/** Must stay in sync with `SLAStatus` in modules/availability/sla.go. */
export type SlaStatus = {
  environmentId: string;
  subjectType: string;
  subjectId: string;
  subjectName: string;
  status: AvailabilityStatus | 'gone';
  source: 'subject' | 'type' | '';
  windowSeconds: number;
  observedSeconds: number;
  trackedSince?: string;
  uptime: SlaFigure;
  availability: SlaFigure;
};

/** An empty subjectId is the default for the whole type. */
export type SlaTarget = {
  environmentId: string;
  subjectType: string;
  subjectId: string;
  uptimeTarget: number | null;
  availabilityTarget: number | null;
};

const SLA_KEY = ['availability', 'sla'] as const;

/** What a list page asks for; the backend caps a page here too. */
export const SLA_PAGE_SIZE = 500;

/** Null when there is no target, or nothing was observed to hold against it. */
export function allowanceFrom(f: SlaFigure): Allowance | null {
  if (f.target === null || f.percent === null || f.met === null) return null;
  return {
    targetPercent: f.target,
    percent: f.percent,
    allowedMinutes: Math.floor(f.allowedSeconds / 60),
    usedMinutes: Math.ceil(f.usedSeconds / 60),
    met: f.met,
  };
}

export const allowancesOf = (s: SlaStatus): Record<AllowanceFigure, Allowance | null> => ({
  uptime: allowanceFrom(s.uptime),
  availability: allowanceFrom(s.availability),
});

export function useSlaStatuses(envId: string, filter: { type?: string; subjectId?: string } = {}, enabled = true) {
  return useQuery({
    queryKey: [...SLA_KEY, 'status', envId, filter.type ?? '', filter.subjectId ?? ''],
    queryFn: () =>
      api
        .get<{ items: SlaStatus[]; total: number }>('/availability/sla', {
          env: envId,
          per_page: String(SLA_PAGE_SIZE),
          ...(filter.type ? { subject_type: filter.type } : {}),
          ...(filter.subjectId ? { subject_id: filter.subjectId } : {}),
        })
        .then(assertSuccess),
    enabled: enabled && envId !== '',
    refetchInterval: 60_000,
  });
}

export function useSlaTargets(envId: string) {
  return useQuery({
    queryKey: [...SLA_KEY, 'targets', envId],
    queryFn: () => api.get<SlaTarget[]>('/availability/sla/targets', { env: envId }).then(assertSuccess),
    enabled: envId !== '',
  });
}

export function useAvailabilitySubjectTypes(envId: string) {
  return useQuery({
    queryKey: ['availability', 'subject-types', envId],
    queryFn: () =>
      api.get<AvailabilitySubjectType[]>('/availability/subject-types', { env: envId }).then(assertSuccess),
    enabled: envId !== '',
  });
}

/** Writes a target; with both figures empty it removes the row, and the subject follows its type's default again. */
export function useSaveSlaTarget() {
  const { t } = useTranslation('availability');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (target: SlaTarget) => {
      const query = new URLSearchParams({
        env: target.environmentId,
        subject_type: target.subjectType,
        subject_id: target.subjectId,
      });
      const path = `/availability/sla/targets?${query.toString()}`;
      const { uptimeTarget, availabilityTarget } = target;
      return uptimeTarget === null && availabilityTarget === null
        ? api.del(path).then(assertSuccess)
        : api.put(path, { uptimeTarget, availabilityTarget }).then(assertSuccess);
    },
    meta: {
      success: (_data: unknown, variables: unknown) => {
        const { uptimeTarget, availabilityTarget } = variables as SlaTarget;
        return uptimeTarget === null && availabilityTarget === null ? t('sla.removed') : t('sla.saved');
      },
      inlineError: true,
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: SLA_KEY });
    },
  });
}
