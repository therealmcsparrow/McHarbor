// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useEnvironmentStore } from '@resources/stores/environment';
import type { SearchMode } from '@resources/utils/search-filter';

export const STORED_RANGES = ['1h', '6h', '24h', '7d', '30d'] as const;
export type StoredRange = (typeof STORED_RANGES)[number];

const RANGE_MS: Record<StoredRange, number> = {
  '1h': 3_600_000,
  '6h': 6 * 3_600_000,
  '24h': 24 * 3_600_000,
  '7d': 7 * 86_400_000,
  '30d': 30 * 86_400_000,
};

/** The window is fixed when the search changes, so "load older" pages stay inside the same range. */
export function storedWindow(range: StoredRange, now: number): { start: string; end: string } {
  return { start: new Date(now - RANGE_MS[range]).toISOString(), end: new Date(now).toISOString() };
}

export type StoredSearch = {
  start: string;
  end: string;
  labels: Record<string, string>;
  text: string;
  mode: SearchMode;
};

export type StoredLine = { ts: string; line: string; labels?: Record<string, string> };
export type StoredPage = { lines: StoredLine[]; nextCursor?: string; shared?: boolean };

function searchParams(envId: string, search: StoredSearch): Record<string, string> {
  const params: Record<string, string> = { env: envId, start: search.start, end: search.end, limit: '500' };
  if (search.text) {
    params.text = search.text;
    params.mode = search.mode;
  }
  for (const [key, value] of Object.entries(search.labels)) {
    if (value) params[`label.${key}`] = value;
  }
  return params;
}

export function useStoredLogs(search: StoredSearch, enabled: boolean) {
  const envId = useEnvironmentStore((state) => state.currentId);
  return useInfiniteQuery({
    queryKey: ['stored-logs', envId, search],
    initialPageParam: '',
    queryFn: async ({ pageParam }) => {
      const params = searchParams(envId ?? '', search);
      if (pageParam) params.cursor = pageParam;
      return assertSuccess(await api.get<StoredPage>('/logs/stored', params));
    },
    getNextPageParam: (last) => last?.nextCursor || undefined,
    enabled: enabled && !!envId,
    retry: false,
  });
}

export function useStoredLabels(search: Pick<StoredSearch, 'start' | 'end'>, enabled: boolean) {
  const envId = useEnvironmentStore((state) => state.currentId);
  return useQuery({
    queryKey: ['stored-log-labels', envId, search.start, search.end],
    queryFn: async () =>
      assertSuccess(
        await api.get<{ labels: Record<string, string[]> }>('/logs/stored/labels', {
          env: envId ?? '',
          start: search.start,
          end: search.end,
        }),
      )?.labels ?? {},
    enabled: enabled && !!envId,
    retry: false,
  });
}
