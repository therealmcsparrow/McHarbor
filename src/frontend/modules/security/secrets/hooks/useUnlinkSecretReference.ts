// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { SECRETS_QUERY_KEY } from '@resources/hooks/useSecretsList';
import { assertSuccess } from '@resources/utils/api-mutation';

/** Clears the credential link one reference records; the field holds no credential until one is set again. */
export function useUnlinkSecretReference() {
  const { t } = useTranslation('secrets');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, referenceId }: { id: string; referenceId: string }) =>
      api.del<{ unlinked: boolean }>(`/secrets/${id}/references/${referenceId}`).then(assertSuccess),
    meta: { success: t('policy.grandfathered.unlinked'), inlineError: true },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [SECRETS_QUERY_KEY] });
    },
  });
}
