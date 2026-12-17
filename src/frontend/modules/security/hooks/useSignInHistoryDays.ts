// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

type SettingRow = {
  id: string;
  key: string;
  value: string;
  category: string;
  updatedAt: string;
};

export const SIGN_IN_HISTORY_KEY = 'security.signin_history_days';

/** Mirrors the bounds in modules/users/signins.go and the check in modules/settings. */
export const DEFAULT_SIGN_IN_HISTORY_DAYS = 90;
export const MIN_SIGN_IN_HISTORY_DAYS = 7;
export const MAX_SIGN_IN_HISTORY_DAYS = 365;

/** Reads the stored retention in days; null when no row is stored yet (the server then keeps 90). */
export function useSignInHistoryDays() {
  return useQuery({
    queryKey: ['settings', SIGN_IN_HISTORY_KEY],
    queryFn: async () => {
      const res = await api.get<SettingRow>(`/settings/${SIGN_IN_HISTORY_KEY}`);
      if (!res.success || !res.data) return null;
      const days = parseInt(res.data.value, 10);
      return Number.isFinite(days) ? days : null;
    },
  });
}

export function useSaveSignInHistoryDays() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (days: number) =>
      api
        .put(`/settings/${SIGN_IN_HISTORY_KEY}`, {
          key: SIGN_IN_HISTORY_KEY,
          value: String(days),
          category: 'security',
        })
        .then(assertSuccess),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['settings', SIGN_IN_HISTORY_KEY] });
    },
  });
}
