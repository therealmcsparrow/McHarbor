// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { Badge } from '@resources/components/ui/Badge';
import { Box, Flex } from '@resources/components/ui/Layout';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Select } from '@resources/components/ui/Select';
import { Skeleton } from '@resources/components/ui/Skeleton';
import { Subheading, Text as BodyText } from '@resources/components/ui/Typography';
import { formatDate } from '@resources/utils/format';
import {
  AVAILABILITY_WINDOWS,
  useAvailabilityTimeline,
  useAvailabilityUptime,
  type AvailabilityUptime,
  type AvailabilityWindow,
} from '../hooks/useAvailability';
import { AvailabilityStrip } from './AvailabilityStrip';
import { SubjectSlaPanel } from '@resources/components/sla/SubjectSlaPanel';

type SubjectAvailabilityCardProps = {
  envId: string | null | undefined;
  subjectType: string;
  subjectId: string;
  /** An i18n key in the availability namespace. */
  titleKey: string;
  defaultWindow?: AvailabilityWindow;
};

function percentLabel(value: number | null | undefined): string | null {
  if (value === null || value === undefined) return null;
  return String(Math.round(value * 100) / 100);
}

/** The share of the elapsed window any span covers, or null when all of it was tracked. */
function coveragePercent(u: AvailabilityUptime): number | null {
  if (!u.untrackedSeconds || u.untrackedSeconds <= 0) return null;
  const tracked = u.observedSeconds + u.unknownSeconds;
  return Math.round((tracked / (tracked + u.untrackedSeconds)) * 100);
}

function badgeVariant(u: AvailabilityUptime | undefined): 'success' | 'warning' | 'destructive' | 'secondary' {
  const p = u?.availabilityPercent;
  if (p === null || p === undefined) return 'secondary';
  if (p >= 99.5) return 'success';
  if (p >= 98) return 'warning';
  return 'destructive';
}

/**
 * The availability strip and its two figures for one subject. A viewer without
 * availability.view sees the card and the key that would unlock it rather
 * than nothing, so the history is discoverable.
 */
export function SubjectAvailabilityCard({
  envId,
  subjectType,
  subjectId,
  titleKey,
  defaultWindow = '30d',
}: SubjectAvailabilityCardProps) {
  const { t } = useTranslation('availability');
  const gate = usePermissionGate(PERM.AVAILABILITY_VIEW, envId ?? undefined);
  const [range, setRange] = useState<AvailabilityWindow>(defaultWindow);
  const ref = { envId, subjectType, subjectId };
  const uptime = useAvailabilityUptime(ref, range, gate.allowed);
  const timeline = useAvailabilityTimeline(ref, range, gate.allowed);

  const options = AVAILABILITY_WINDOWS.map((w) => ({ value: w, label: t(`window.${w}`) }));
  const availability = percentLabel(uptime.data?.availabilityPercent);
  const health = percentLabel(uptime.data?.healthPercent);
  const coverage = uptime.data ? coveragePercent(uptime.data) : null;
  const loading = (uptime.isLoading || timeline.isLoading) && gate.allowed;
  const failed = uptime.isError || timeline.isError;

  return (
    <Box className="mc-glass rounded-lg p-6" data-testid="availability-card">
      <Flex align="center" justify="between" gap={3} className="mb-4 flex-wrap">
        <Subheading className="text-sm font-semibold tracking-wider text-muted-foreground uppercase">
          {t(titleKey)}
        </Subheading>
        <Flex align="center" gap={2}>
          {availability !== null && (
            <Badge variant={badgeVariant(uptime.data)}>{t('percent', { percent: availability })}</Badge>
          )}
          <Select
            value={range}
            onChange={(v) => setRange(v as AvailabilityWindow)}
            options={options}
            ariaLabel={t('card.windowLabel')}
            disabled={gate.denied}
          />
        </Flex>
      </Flex>

      {gate.denied ? (
        <BodyText tone="muted" size="sm">
          {gate.reason}
        </BodyText>
      ) : loading ? (
        <Box className="space-y-3">
          <Skeleton className="h-7 w-full" />
          <Skeleton className="h-3 w-1/3" />
        </Box>
      ) : failed ? (
        <ErrorState title={t('card.loadFailed')} error={uptime.error ?? timeline.error} variant="banner" />
      ) : !uptime.data?.firstSeen ? (
        <BodyText tone="muted" size="sm">
          {t('card.noData')}
        </BodyText>
      ) : (
        <Box className="space-y-3">
          <AvailabilityStrip buckets={timeline.data?.buckets ?? []} range={range} />
          <Flex align="center" justify="between" gap={3} className="flex-wrap">
            <BodyText tone="muted" size="xs">
              {t('card.availability')}:{' '}
              {availability !== null ? t('percent', { percent: availability }) : t('status.none')}
              {' · '}
              {t('card.health')}: {health !== null ? t('percent', { percent: health }) : t('status.none')}
              {availability !== null && ` ${t('card.ofObserved')}`}
            </BodyText>
            <BodyText tone="muted" size="xs">
              {coverage !== null && uptime.data.trackedSince
                ? t('card.trackingSince', { date: formatDate(uptime.data.trackedSince) })
                : t('card.firstSeen', { date: formatDate(uptime.data.firstSeen) })}
            </BodyText>
          </Flex>
          {coverage !== null && (
            <BodyText tone="muted" size="xs">
              {t('card.coverage', { percent: coverage, window: t(`window.${range}`) })}
            </BodyText>
          )}
          {uptime.data.unknownSeconds > 0 && (
            <BodyText tone="muted" size="xs">
              {t('card.notObserved')}
            </BodyText>
          )}
          {envId && <SubjectSlaPanel envId={envId} subjectType={subjectType} subjectId={subjectId} />}
        </Box>
      )}
    </Box>
  );
}
