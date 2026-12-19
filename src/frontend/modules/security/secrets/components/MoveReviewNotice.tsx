// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { PERM } from '@core/auth/permissionKeys';
import { usePermission } from '@core/auth/usePermission';
import { formatDate } from '@resources/utils/format';
import { useMarkMoveReviewed, useSecretMoveReview } from '../hooks/useSecretMoveReview';

/**
 * On the Used by tab: the secret moved to another folder while these resources used it. Their links
 * keep resolving, so nothing broke; someone who manages the secret confirms they should.
 */
export function MoveReviewNotice({ secretId }: { secretId: string | null }) {
  const { t } = useTranslation('secrets');
  const { data: review } = useSecretMoveReview(secretId);
  const canManage = usePermission(PERM.SECRETS_MANAGE);
  const markReviewed = useMarkMoveReviewed();
  if (!review || !secretId) return null;
  const root = t('moveReview.root');
  return (
    <Alert
      variant="warning"
      title={t('moveReview.title')}
      description={t('moveReview.description', {
        from: review.fromFolder || root,
        to: review.toFolder || root,
        date: formatDate(review.movedAt),
        count: review.referenceCount,
      })}
      action={
        canManage ? (
          <Button
            size="sm"
            variant="outline"
            disabled={markReviewed.isPending}
            onClick={() => markReviewed.mutate({ id: secretId, movedAt: review.movedAt })}
          >
            {t('moveReview.markReviewed')}
          </Button>
        ) : undefined
      }
    />
  );
}
