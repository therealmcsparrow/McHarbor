// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconLock, IconShieldLock } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Tooltip, TooltipContent, TooltipTrigger } from '@resources/components/ui/Tooltip';
import { formatDate } from '@resources/utils/format';
import { dueState } from '../lifecycle';
import type { Secret } from '../types';

/** Due, expiring and expired badges plus the tag chips, beside a secret's name. */
export function SecretLifecycleBadges({ secret, restricted }: { secret: Secret; restricted?: boolean }) {
  const { t } = useTranslation('secrets');
  const state = dueState(secret);
  const mode = secret.policy?.revealMode;
  const protectedMode = mode === 'two_person' || mode === 'never' ? mode : null;
  return (
    <>
      {restricted && (
        <Tooltip>
          <TooltipTrigger asChild>
            <Badge variant="outline" aria-label={t('folders.restrictedBadge')}>
              <IconLock className="size-3" aria-hidden />
            </Badge>
          </TooltipTrigger>
          <TooltipContent>{t('folders.restrictedHint')}</TooltipContent>
        </Tooltip>
      )}
      {protectedMode && (
        <Tooltip>
          <TooltipTrigger asChild>
            <Badge variant="info" aria-label={t(`policy.badge.${protectedMode}`)}>
              <IconShieldLock className="size-3" aria-hidden />
            </Badge>
          </TooltipTrigger>
          <TooltipContent>
            {t(`policy.badgeHint.${protectedMode}`, { count: secret.policy?.revealApprovers ?? 1 })}
          </TooltipContent>
        </Tooltip>
      )}
      {secret.moveReview && (
        <Tooltip>
          <TooltipTrigger asChild>
            <Badge variant="warning">{t('moveReview.badge')}</Badge>
          </TooltipTrigger>
          <TooltipContent>{t('moveReview.badgeHint')}</TooltipContent>
        </Tooltip>
      )}
      {state.rotationDue && (
        <Tooltip>
          <TooltipTrigger asChild>
            <Badge variant="warning">{t('lifecycle.badges.due')}</Badge>
          </TooltipTrigger>
          <TooltipContent>
            {t('lifecycle.badges.dueHint', {
              date: formatDate(secret.rotationDueAt ?? ''),
              days: secret.rotateEveryDays,
            })}
          </TooltipContent>
        </Tooltip>
      )}
      {state.expired && (
        <Tooltip>
          <TooltipTrigger asChild>
            <Badge variant="destructive">{t('lifecycle.badges.expired')}</Badge>
          </TooltipTrigger>
          <TooltipContent>
            {t('lifecycle.badges.expiredHint', { date: formatDate(secret.expiresAt ?? '') })}
          </TooltipContent>
        </Tooltip>
      )}
      {state.expiring && (
        <Tooltip>
          <TooltipTrigger asChild>
            <Badge variant="warning">{t('lifecycle.badges.expiring')}</Badge>
          </TooltipTrigger>
          <TooltipContent>
            {t('lifecycle.badges.expiringHint', { date: formatDate(secret.expiresAt ?? '') })}
          </TooltipContent>
        </Tooltip>
      )}
      {(secret.tags ?? []).map((tag) => (
        <Badge key={tag} variant="secondary" className="font-mono text-[11px]">
          {tag}
        </Badge>
      ))}
    </>
  );
}
