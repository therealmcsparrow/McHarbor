// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { IconBell, IconShieldCheck } from '@tabler/icons-react';
import { Switch } from '@resources/components/ui/Switch';
import { useSaveSelfUpdateSettings, useSelfUpdateSettings } from '../hooks/useUpdates';
import { useNotificationChannels } from '../hooks/useNotificationChannels';

export function SelfUpdateSettingsCard() {
  const { t } = useTranslation('settings');
  const { data: settings, isFetching } = useSelfUpdateSettings();
  const save = useSaveSelfUpdateSettings();
  const enabledId = useId();

  const { data: allChannels = [] } = useNotificationChannels();
  const channels = allChannels.filter((c) => c.enabled);

  if (!settings) {
    return null;
  }

  const current = settings;

  // PUT /updates/settings is a full replace: SaveSettings writes every field, so a
  // partial body would reset the schedule and auto-install settings to defaults.
  function update(patch: Partial<typeof current>) {
    save.mutate({ ...current, ...patch });
  }

  function toggleChannel(channelId: string) {
    const next = current.channelIds.includes(channelId)
      ? current.channelIds.filter((id) => id !== channelId)
      : [...current.channelIds, channelId];
    update({ channelIds: next });
  }

  return (
    <div className="rounded-lg border border-border p-5">
      <div className="mb-4 flex items-start gap-3">
        <span className="flex size-9 shrink-0 items-center justify-center rounded-md bg-primary/10 text-primary">
          <IconBell className="size-4" />
        </span>
        <div>
          <h3 className="text-sm font-semibold text-foreground">{t('about.selfUpdate.title')}</h3>
          <p className="text-xs text-muted-foreground">{t('about.selfUpdate.subtitle')}</p>
        </div>
      </div>

      <div className="space-y-4">
        {/* Enable toggle */}
        <label htmlFor={enabledId} className="flex items-center justify-between gap-4">
          <div>
            <p className="text-sm font-medium text-foreground">{t('about.selfUpdate.enabledLabel')}</p>
            <p className="text-xs text-muted-foreground">{t('about.selfUpdate.enabledHint')}</p>
          </div>
          <Switch
            id={enabledId}
            checked={settings.enabled}
            onCheckedChange={(v) => update({ enabled: v })}
            disabled={isFetching || save.isPending}
          />
        </label>

        {/* Notification channels */}
        <div>
          <label className="mb-1.5 flex items-center gap-2 text-xs font-medium text-muted-foreground">
            <IconShieldCheck className="size-3.5" />
            {t('about.selfUpdate.channelsLabel')}
          </label>
          {channels.length === 0 ? (
            <p className="rounded-md border border-dashed border-border bg-muted/30 p-3 text-xs text-muted-foreground">
              {t('about.selfUpdate.noChannels')}
            </p>
          ) : (
            <div className="space-y-1.5">
              {channels.map((c) => {
                const checked = settings.channelIds.includes(c.id);
                return (
                  <label
                    key={c.id}
                    htmlFor={`${enabledId}-${c.id}`}
                    className="mc-glass flex items-center gap-3 rounded-md px-3 py-2 text-sm"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="truncate font-medium text-foreground">{c.name}</div>
                      <div className="text-xs text-muted-foreground">{c.channelType}</div>
                    </div>
                    <Switch
                      id={`${enabledId}-${c.id}`}
                      checked={checked}
                      onCheckedChange={() => toggleChannel(c.id)}
                      disabled={isFetching || save.isPending || !settings.enabled}
                      aria-label={c.name}
                    />
                  </label>
                );
              })}
            </div>
          )}
          <p className="mt-1 text-xs text-muted-foreground">{t('about.selfUpdate.channelsHint')}</p>
        </div>
      </div>
    </div>
  );
}
