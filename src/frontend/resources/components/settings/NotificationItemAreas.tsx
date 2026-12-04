// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { Disclosure } from '@resources/components/ui/Disclosure';
import { Switch } from '@resources/components/ui/Switch';

export type NotificationItemRow = {
  key: string;
  action: string;
  checked: boolean;
  disabled: boolean;
  /** Already translated, shown under the label (for example why the switch is locked). */
  note?: string;
  /** The second switch of the Settings screen: whether users may change the item. */
  secondary?: { checked: boolean; disabled: boolean };
};

export type NotificationItemAreaData = { key: string; rows: NotificationItemRow[] };

type NotificationItemAreasProps = {
  areas: NotificationItemAreaData[];
  onToggle: (item: string, next: boolean) => void;
  onToggleSecondary?: (item: string, next: boolean) => void;
  onAreaAll?: (area: string, next: boolean) => void;
  /** Disables the area-level all on and all off buttons. */
  areaAllDisabled?: boolean;
};

/**
 * The grouped item list shared by Settings (policy) and Profile (preferences).
 * It only renders: what a switch means, and whether it may move, is decided by
 * the caller, so the two screens cannot drift on the rules.
 */
export function NotificationItemAreas({
  areas,
  onToggle,
  onToggleSecondary,
  onAreaAll,
  areaAllDisabled = false,
}: NotificationItemAreasProps) {
  const { t } = useTranslation('settings');
  return (
    <div className="space-y-2">
      {areas.map((area) => {
        const onCount = area.rows.filter((row) => row.checked).length;
        const areaLabel = t(`notificationItems.areas.${area.key}`);
        return (
          <Disclosure
            key={area.key}
            title={areaLabel}
            trailing={
              <span className="text-xs text-muted-foreground">
                {t('notificationItems.onCount', { on: onCount, total: area.rows.length })}
              </span>
            }
          >
            {onAreaAll && (
              <div className="flex gap-2">
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={areaAllDisabled}
                  onClick={() => onAreaAll(area.key, true)}
                >
                  {t('notificationItems.allOn')}
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={areaAllDisabled}
                  onClick={() => onAreaAll(area.key, false)}
                >
                  {t('notificationItems.allOff')}
                </Button>
              </div>
            )}
            <ul className="divide-y divide-border">
              {area.rows.map((row) => {
                const label = t('notificationItems.itemLabel', {
                  area: areaLabel,
                  action: t(`notificationItems.actions.${row.action}`),
                });
                return (
                  <li key={row.key} className="flex flex-wrap items-center gap-x-6 gap-y-2 py-2">
                    <div className="min-w-0 flex-1">
                      <p className="text-sm text-foreground">{label}</p>
                      {row.note && <p className="text-xs text-muted-foreground">{row.note}</p>}
                    </div>
                    <div className="flex items-center gap-2 text-xs text-muted-foreground">
                      <span aria-hidden="true">{t('notificationItems.on')}</span>
                      <Switch
                        checked={row.checked}
                        disabled={row.disabled}
                        onCheckedChange={(next) => onToggle(row.key, next)}
                        aria-label={t('notificationItems.onFor', { item: label })}
                      />
                    </div>
                    {row.secondary && onToggleSecondary && (
                      <div className="flex items-center gap-2 text-xs text-muted-foreground">
                        <span aria-hidden="true">{t('notificationItems.usersMayChange')}</span>
                        <Switch
                          checked={row.secondary.checked}
                          disabled={row.secondary.disabled}
                          onCheckedChange={(next) => onToggleSecondary(row.key, next)}
                          aria-label={t('notificationItems.usersMayChangeFor', { item: label })}
                        />
                      </div>
                    )}
                  </li>
                );
              })}
            </ul>
          </Disclosure>
        );
      })}
    </div>
  );
}
