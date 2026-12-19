// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useEnvironmentStore } from '@resources/stores/environment';
import type { AutoscalePolicy, AutoscaleStackView } from '@resources/types/stack-autoscale';

/** A stack's services with their autoscaling policies. It refreshes slowly so the last decision stays current. */
export function useStackAutoscaling(stackName: string | null) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: ['stack-autoscaling', stackName],
    queryFn: () =>
      api
        .get<AutoscaleStackView>(
          `/autoscaler/stacks/${encodeURIComponent(stackName ?? '')}`,
          envId ? { env: envId } : {},
        )
        .then(assertSuccess),
    enabled: !!stackName,
    refetchInterval: 30_000,
  });
}

export function useSaveAutoscalePolicy() {
  const queryClient = useQueryClient();
  const envId = useEnvironmentStore((s) => s.currentId);
  const { t } = useTranslation('stacks');
  return useMutation({
    mutationFn: ({ stackName, policy }: { stackName: string; policy: AutoscalePolicy }) =>
      api
        .put<unknown>(
          `/autoscaler/stacks/${encodeURIComponent(stackName)}/services/${encodeURIComponent(policy.service)}${envId ? `?env=${envId}` : ''}`,
          policy,
        )
        .then(assertSuccess),
    meta: { success: t('autoscaling.saved') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['stack-autoscaling'] });
      void queryClient.invalidateQueries({ queryKey: ['stack-deploys'] });
    },
  });
}
