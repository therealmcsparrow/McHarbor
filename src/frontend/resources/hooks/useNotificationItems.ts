// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { inAppNotificationQueryKeys } from './useInAppNotifications';

export type NotificationPolicyItem = { key: string; action: string; enabled: boolean; userChangeable: boolean };
export type NotificationPolicy = { areas: { key: string; items: NotificationPolicyItem[] }[] };
export type NotificationPolicyChange = { item: string; enabled: boolean; userChangeable?: boolean };

export type NotificationPreferenceItem = {
  key: string;
  action: string;
  policyEnabled: boolean;
  changeable: boolean;
  enabled: boolean;
};
export type NotificationPreferences = { areas: { key: string; items: NotificationPreferenceItem[] }[] };
export type NotificationPreferenceChange = { item: string; enabled: boolean };

export const notificationPolicyKey = ['notification-policy'] as const;
export const notificationPreferencesKey = ['notification-preferences'] as const;

/** The administrator policy per notification item; the route is gated by settings.view. */
export function useNotificationPolicy() {
  return useQuery({
    queryKey: notificationPolicyKey,
    queryFn: () => api.get<NotificationPolicy>('/notifications/policy').then(assertSuccess),
  });
}

/** Saves policy changes; the bell is refetched because hidden items leave its list and counts. */
export function useSaveNotificationPolicy() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('settings');
  return useMutation({
    mutationFn: (items: NotificationPolicyChange[]) =>
      api.put<NotificationPolicy>('/notifications/policy', { items }).then(assertSuccess),
    meta: { success: t('notificationItems.saved'), error: t('notificationItems.saveFailed') },
    onSuccess: (data) => {
      queryClient.setQueryData(notificationPolicyKey, data);
      void queryClient.invalidateQueries({ queryKey: notificationPreferencesKey });
      void queryClient.invalidateQueries({ queryKey: inAppNotificationQueryKeys.all });
    },
  });
}

/** The signed-in user's effective view of every item. */
export function useNotificationPreferences() {
  return useQuery({
    queryKey: notificationPreferencesKey,
    queryFn: () => api.get<NotificationPreferences>('/profile/notification-preferences').then(assertSuccess),
  });
}

/** Saves the user's own choices; the server refuses items the policy locked or turned off. */
export function useSaveNotificationPreferences() {
  const queryClient = useQueryClient();
  const { t } = useTranslation('settings');
  return useMutation({
    mutationFn: (items: NotificationPreferenceChange[]) =>
      api.put<NotificationPreferences>('/profile/notification-preferences', { items }).then(assertSuccess),
    meta: { error: t('notificationItems.profileSaveFailed') },
    onSuccess: (data) => {
      queryClient.setQueryData(notificationPreferencesKey, data);
      void queryClient.invalidateQueries({ queryKey: inAppNotificationQueryKeys.all });
    },
  });
}
