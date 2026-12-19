// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import type { DueFilter } from '../lifecycle';

type DueBannerProps = {
  counts: { rotation: number; expiring: number; expired: number };
  onReview: (filter: DueFilter) => void;
};

/** "3 secrets are due for rotation · Review": the page's reminder, which opens the matching filter. */
export function DueBanner({ counts, onReview }: DueBannerProps) {
  const { t } = useTranslation('secrets');
  const parts: string[] = [];
  if (counts.rotation > 0) parts.push(t('lifecycle.banner.rotation', { count: counts.rotation }));
  if (counts.expiring > 0) parts.push(t('lifecycle.banner.expiring', { count: counts.expiring }));
  if (counts.expired > 0) parts.push(t('lifecycle.banner.expired', { count: counts.expired }));
  if (parts.length === 0) return null;
  const first: DueFilter = counts.expired > 0 ? 'expired' : counts.rotation > 0 ? 'rotation' : 'expiring';
  return (
    <Alert
      variant="warning"
      description={parts.join(' · ')}
      action={
        <Button size="sm" variant="outline" onClick={() => onReview(first)}>
          {t('lifecycle.banner.review')}
        </Button>
      }
    />
  );
}
