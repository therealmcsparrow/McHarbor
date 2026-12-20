// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { SECRETS_QUERY_KEY } from '@resources/hooks/useSecretsList';
import { assertSuccess } from '@resources/utils/api-mutation';
import type { SecretMoveReview } from '@core/types/secrets';

const MOVE_REVIEW_KEY = [SECRETS_QUERY_KEY, 'move-review'] as const;

/** The secret's open move flag, or null when nothing waits for review. */
export function useSecretMoveReview(id: string | null) {
  return useQuery({
    queryKey: [...MOVE_REVIEW_KEY, id],
    queryFn: () => api.get<SecretMoveReview | null>(`/secrets/${id}/move-review`).then(assertSuccess),
    enabled: Boolean(id),
  });
}

export function useMarkMoveReviewed() {
  const { t } = useTranslation('secrets');
  const queryClient = useQueryClient();
  return useMutation({
    // movedAt names the move the reviewer was shown, so a newer move is never cleared unseen.
    mutationFn: ({ id, movedAt }: { id: string; movedAt: string }) =>
      api.del<null>(`/secrets/${id}/move-review?movedAt=${encodeURIComponent(movedAt)}`).then(assertSuccess),
    meta: { success: t('moveReview.toast') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [SECRETS_QUERY_KEY] });
    },
  });
}
