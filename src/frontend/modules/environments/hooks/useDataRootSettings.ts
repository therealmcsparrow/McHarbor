// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { dataRootQueryKey, type DataRootState } from '@resources/hooks/useDataRoot';
import { assertSuccess } from '@resources/utils/api-mutation';

export type DataRootCheck = { code: string; detail?: string };

/** Mirrors the POST /api/data-root/{envId}/validate body; the agent's lists arrive as null when empty. */
export type DataRootValidation = {
  resolved: string;
  ok: boolean;
  errors: DataRootCheck[] | null;
  warnings: DataRootCheck[] | null;
  fsType: string;
  freeBytes: number;
  installKind: string;
};

export type DataRootInput = { dataRoot: string; graceHours: number; acknowledgeWarnings?: boolean };

/** The PUT refusal while the validation warned and the request did not acknowledge it. */
export const WARNINGS_NOT_ACKNOWLEDGED = 'err.data_root.warnings_not_acknowledged';

/** The validate (read-only) and save mutations of one environment's data root. */
export function useDataRootSettings(envId: string) {
  const { t } = useTranslation('environments');
  const queryClient = useQueryClient();

  const validate = useMutation({
    mutationFn: (dataRoot: string) =>
      api.post<DataRootValidation>(`/data-root/${envId}/validate`, { dataRoot }).then(assertSuccess),
    meta: { error: t('dataRoot.checkFailed') },
  });

  const save = useMutation({
    mutationFn: (input: DataRootInput) => api.put<DataRootState>(`/data-root/${envId}`, input).then(assertSuccess),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: dataRootQueryKey(envId) });
    },
    meta: { success: t('dataRoot.savedToast'), error: t('dataRoot.saveFailed') },
  });

  return { validate, save };
}
