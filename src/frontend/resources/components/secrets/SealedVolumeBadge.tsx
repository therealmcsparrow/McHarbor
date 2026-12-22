// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconLockSquare } from '@tabler/icons-react';
import { Tooltip, TooltipContent, TooltipTrigger } from '@resources/components/ui/Tooltip';

/** The lock a sealed secret volume carries in a list: its contents are never shown, only size and owner. */
export function SealedVolumeBadge() {
  const { t } = useTranslation('secrets');
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <IconLockSquare className="size-3.5 shrink-0 text-primary" aria-label={t('sealed.badge.label')} />
      </TooltipTrigger>
      <TooltipContent>{t('sealed.badge.hint')}</TooltipContent>
    </Tooltip>
  );
}
