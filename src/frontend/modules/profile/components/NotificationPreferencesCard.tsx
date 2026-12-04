// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { IconBellRinging } from '@tabler/icons-react';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Skeleton } from '@resources/components/ui/Skeleton';
import { SettingsGroup } from '@resources/components/settings/SettingsGroup';
import {
  NotificationItemAreas,
  type NotificationItemAreaData,
} from '@resources/components/settings/NotificationItemAreas';
import { useNotificationPreferences, useSaveNotificationPreferences } from '@resources/hooks/useNotificationItems';

/**
 * Profile → Notifications → which in-app items reach this account's bell.
 *
 * The server returns the effective state, so a locked item shows its enforced
 * value and an item an administrator turned off shows as off; only items that
 * are on and changeable can move. Each switch saves at once because there is no
 * draft worth reviewing and a hidden item keeps its history.
 */
export function NotificationPreferencesCard() {
  const { t } = useTranslation('settings');
  const prefs = useNotificationPreferences();
  const save = useSaveNotificationPreferences();

  const areas = useMemo<NotificationItemAreaData[]>(
    () =>
      (prefs.data?.areas ?? []).map((area) => ({
        key: area.key,
        rows: area.items.map((item) => ({
          key: item.key,
          action: item.action,
          checked: item.enabled,
          disabled: !item.changeable || save.isPending,
          note: !item.policyEnabled
            ? t('notificationItems.offForEveryone')
            : item.changeable
              ? undefined
              : t('notificationItems.lockedNote'),
        })),
      })),
    [prefs.data, save.isPending, t],
  );

  function toggleArea(areaKey: string, enabled: boolean) {
    const area = prefs.data?.areas.find((candidate) => candidate.key === areaKey);
    const items = (area?.items ?? []).filter((item) => item.changeable).map((item) => ({ item: item.key, enabled }));
    if (items.length > 0) save.mutate(items);
  }

  return (
    <SettingsGroup
      icon={IconBellRinging}
      title={t('notificationItems.profileTitle')}
      description={t('notificationItems.profileDescription')}
      className="mc-glass"
    >
      {prefs.isPending && <Skeleton className="h-40 w-full" />}
      {prefs.isError && <ErrorState variant="banner" error={prefs.error} onRetry={() => void prefs.refetch()} />}
      {prefs.data && (
        <NotificationItemAreas
          areas={areas}
          areaAllDisabled={save.isPending}
          onAreaAll={toggleArea}
          onToggle={(item, enabled) => save.mutate([{ item, enabled }])}
        />
      )}
    </SettingsGroup>
  );
}
