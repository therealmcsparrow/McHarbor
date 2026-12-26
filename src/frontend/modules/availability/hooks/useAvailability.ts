// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

export type AvailabilityStatus = 'up' | 'degraded' | 'down' | 'unknown';

export type AvailabilityWindow = '24h' | '7d' | '30d' | '90d';

export const AVAILABILITY_WINDOWS: readonly AvailabilityWindow[] = ['24h', '7d', '30d', '90d'];

export type AvailabilityUptime = {
  from: string;
  to: string;
  availabilityPercent: number | null;
  healthPercent: number | null;
  upSeconds: number;
  degradedSeconds: number;
  downSeconds: number;
  unknownSeconds: number;
  /** Up, degraded and down time: what both percentages are a share of. */
  observedSeconds: number;
  /** Elapsed window no span covers, before history began. */
  untrackedSeconds: number;
  /** First moment a span covers in the window, an unknown span included. */
  trackedSince?: string;
  transitions: number;
  firstSeen?: string;
};

export type AvailabilityBucket = {
  from: string;
  to: string;
  /** Empty before the subject's history began. */
  status: AvailabilityStatus | '';
  detail?: string;
};

export type AvailabilityTimeline = {
  subjectType: string;
  subjectId: string;
  from: string;
  to: string;
  buckets: AvailabilityBucket[];
};

export type AvailabilitySubject = {
  subjectType: string;
  subjectId: string;
  subjectName: string;
  groupKey: string;
  status: AvailabilityStatus | 'gone';
  detail: string;
  since: string;
  uptime24h: number | null;
  uptime7d: number | null;
  uptime30d: number | null;
  firstSeen: string;
  environmentId: string;
};

export type AvailabilitySubjectType = { type: string; labelKey: string; labelNs: string };

export type AvailabilitySettings = { retentionDays: number };

type SubjectRef = { envId: string | null | undefined; subjectType: string; subjectId: string };

/** Buckets per window: one per hour for a day, per six hours for a week, per day beyond. */
export const BUCKETS_FOR_WINDOW: Record<AvailabilityWindow, number> = { '24h': 24, '7d': 28, '30d': 30, '90d': 45 };

export const availabilityKeys = {
  all: ['availability'] as const,
  uptime: (ref: SubjectRef, range: AvailabilityWindow) =>
    ['availability', 'uptime', ref.envId, ref.subjectType, ref.subjectId, range] as const,
  timeline: (ref: SubjectRef, range: AvailabilityWindow) =>
    ['availability', 'timeline', ref.envId, ref.subjectType, ref.subjectId, range] as const,
  subjects: (envId: string | null | undefined) => ['availability', 'subjects', envId] as const,
  settings: ['availability', 'settings'] as const,
};

function subjectParams(ref: SubjectRef, range: AvailabilityWindow): Record<string, string> {
  return {
    env: ref.envId ?? '',
    subject_type: ref.subjectType,
    subject_id: ref.subjectId,
    window: range,
  };
}

export function useAvailabilityUptime(ref: SubjectRef, range: AvailabilityWindow, enabled = true) {
  return useQuery({
    queryKey: availabilityKeys.uptime(ref, range),
    queryFn: () => api.get<AvailabilityUptime>('/availability/uptime', subjectParams(ref, range)).then(assertSuccess),
    enabled: enabled && !!ref.envId && !!ref.subjectId,
    refetchInterval: 60_000,
  });
}

export function useAvailabilityTimeline(ref: SubjectRef, range: AvailabilityWindow, enabled = true) {
  return useQuery({
    queryKey: availabilityKeys.timeline(ref, range),
    queryFn: () =>
      api
        .get<AvailabilityTimeline>('/availability/timeline', {
          ...subjectParams(ref, range),
          buckets: String(BUCKETS_FOR_WINDOW[range]),
        })
        .then(assertSuccess),
    enabled: enabled && !!ref.envId && !!ref.subjectId,
    refetchInterval: 60_000,
  });
}

type SubjectsPage = { items: AvailabilitySubject[]; total: number };

export function useAvailabilitySubjects(envId: string | null | undefined, enabled = true) {
  return useQuery({
    queryKey: availabilityKeys.subjects(envId),
    queryFn: () =>
      api.get<SubjectsPage>('/availability/subjects', { env: envId ?? '', per_page: '100' }).then(assertSuccess),
    enabled: enabled && !!envId,
    refetchInterval: 60_000,
  });
}

export function useAvailabilitySettings(enabled = true) {
  return useQuery({
    queryKey: availabilityKeys.settings,
    queryFn: () => api.get<AvailabilitySettings>('/availability/settings').then(assertSuccess),
    enabled,
  });
}

export function useSaveAvailabilitySettings() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('availability');
  return useMutation({
    mutationFn: (data: AvailabilitySettings) => api.put('/availability/settings', data).then(assertSuccess),
    meta: { success: t('retention.saved') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: availabilityKeys.settings });
    },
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
