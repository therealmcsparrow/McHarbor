// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconBellRinging } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Skeleton } from '@resources/components/ui/Skeleton';
import { SettingsGroup } from '@resources/components/settings/SettingsGroup';
import {
  NotificationItemAreas,
  type NotificationItemAreaData,
} from '@resources/components/settings/NotificationItemAreas';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import {
  useNotificationPolicy,
  useSaveNotificationPolicy,
  type NotificationPolicyChange,
} from '@resources/hooks/useNotificationItems';

type Edit = { enabled?: boolean; userChangeable?: boolean };

/**
 * Settings → Notifications → in-app items.
 *
 * Each item is one area and action. "On" decides whether it reaches anyone's
 * bell; "Users may change" decides whether an account can hide it for itself,
 * and only means something while the item is on, so that switch is disabled
 * otherwise. Edits stay local until Save, so one change set is one audit row.
 */
export function NotificationItemsCard() {
  const { t } = useTranslation('settings');
  const { t: tc } = useTranslation('common');
  const policy = useNotificationPolicy();
  const save = useSaveNotificationPolicy();
  const { allowed: canManage, reason } = usePermissionGate(PERM.SETTINGS_MANAGE);
  const [edits, setEdits] = useState<Record<string, Edit>>({});

  const areas = useMemo<NotificationItemAreaData[]>(
    () =>
      (policy.data?.areas ?? []).map((area) => ({
        key: area.key,
        rows: area.items.map((item) => {
          const enabled = edits[item.key]?.enabled ?? item.enabled;
          const changeable = edits[item.key]?.userChangeable ?? item.userChangeable;
          return {
            key: item.key,
            action: item.action,
            checked: enabled,
            disabled: !canManage,
            secondary: { checked: enabled && changeable, disabled: !canManage || !enabled },
          };
        }),
      })),
    [policy.data, edits, canManage],
  );

  const changes = useMemo<NotificationPolicyChange[]>(() => {
    const out: NotificationPolicyChange[] = [];
    for (const area of policy.data?.areas ?? []) {
      for (const item of area.items) {
        const edit = edits[item.key];
        if (!edit) continue;
        const enabled = edit.enabled ?? item.enabled;
        const userChangeable = edit.userChangeable ?? item.userChangeable;
        // core/notifyprefs ignores userChangeable while an item is off, so flipping only
        // that switch on a disabled item is not a change and is left out of the PUT.
        if (enabled === item.enabled && (!enabled || userChangeable === item.userChangeable)) continue;
        out.push(enabled ? { item: item.key, enabled, userChangeable } : { item: item.key, enabled });
      }
    }
    return out;
  }, [policy.data, edits]);

  const setEdit = (item: string, patch: Edit) =>
    setEdits((current) => ({ ...current, [item]: { ...current[item], ...patch } }));

  function toggleArea(areaKey: string, next: boolean) {
    const area = policy.data?.areas.find((candidate) => candidate.key === areaKey);
    for (const item of area?.items ?? []) setEdit(item.key, { enabled: next });
  }

  return (
    <SettingsGroup
      icon={IconBellRinging}
      title={t('notificationItems.title')}
      description={t('notificationItems.description')}
      scope={t('general.scopeGlobal')}
      actions={
        <Button
          permission={PERM.SETTINGS_MANAGE}
          disabled={save.isPending || changes.length === 0}
          onClick={() => save.mutate(changes, { onSuccess: () => setEdits({}) })}
        >
          {save.isPending ? t('general.saving') : tc('actions.save')}
        </Button>
      }
    >
      {!canManage && <Alert variant="info" title={t('notifications.readOnlyTitle')} description={reason} />}
      {policy.isPending && <Skeleton className="h-40 w-full" />}
      {policy.isError && <ErrorState variant="banner" error={policy.error} onRetry={() => void policy.refetch()} />}
      {policy.data && (
        <NotificationItemAreas
          areas={areas}
          areaAllDisabled={!canManage}
          onAreaAll={toggleArea}
          onToggle={(item, enabled) => setEdit(item, { enabled })}
          onToggleSecondary={(item, userChangeable) => setEdit(item, { userChangeable })}
        />
      )}
    </SettingsGroup>
  );
}
