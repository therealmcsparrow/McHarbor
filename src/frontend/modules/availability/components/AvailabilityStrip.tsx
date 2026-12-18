// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { StatusStrip, type StripBlock, type StripTone } from '@resources/components/ui/StatusStrip';
import { formatDate } from '@resources/utils/format';
import type { AvailabilityBucket, AvailabilityWindow } from '../hooks/useAvailability';

const TONE: Record<AvailabilityBucket['status'], StripTone> = {
  up: 'pass',
  degraded: 'warn',
  down: 'fail',
  unknown: 'idle',
  '': 'none',
};

type AvailabilityStripProps = {
  buckets: AvailabilityBucket[];
  range: AvailabilityWindow;
  className?: string;
};

/**
 * One block per bucket, each the worst status seen inside it. Unknown (watched
 * but unreadable) is the faint idle block; before tracking began is a dashed
 * outline, so neither ever reads as a clean stretch or as each other.
 */
export function AvailabilityStrip({ buckets, range, className }: AvailabilityStripProps) {
  const { t, i18n } = useTranslation('availability');
  const has = (key: string) => i18n.exists(key, { ns: 'availability' });
  const blocks: StripBlock[] = buckets.map((b) => ({
    key: b.from,
    tone: TONE[b.status],
    label: bucketLabel(t, has, b),
  }));
  return (
    <StatusStrip
      blocks={blocks}
      slots={Math.max(blocks.length, 1)}
      ariaLabel={t('card.stripLabel', { window: t(`window.${range}`) })}
      className={className}
    />
  );
}

type Translate = (key: string, options?: Record<string, unknown>) => string;

/** Builds one block's hover text; a detail the UI knows is translated, a plugin's own word is shown as given. */
export function bucketLabel(t: Translate, has: (key: string) => boolean, b: AvailabilityBucket): string {
  const label = t(`status.${b.status || 'untracked'}`);
  const from = formatDate(b.from);
  const to = formatDate(b.to);
  if (!b.detail) return t('bucket', { from, to, status: label });
  return t('bucketDetail', { from, to, status: label, detail: detailLabel(t, has, b.detail) });
}

/** Translates a host detail token; a plugin's detail (a pod phase) passes through unchanged. */
export function detailLabel(t: Translate, has: (key: string) => boolean, detail: string): string {
  const key = `detail.${detail}`;
  return has(key) ? t(key) : detail;
}
