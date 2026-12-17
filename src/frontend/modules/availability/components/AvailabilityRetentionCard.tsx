// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconTimeline } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { SettingsField, SettingsGroup } from '@resources/components/settings/SettingsGroup';
import {
  useAvailabilitySettings,
  useSaveAvailabilitySettings,
  type AvailabilitySettings,
} from '../hooks/useAvailability';

const MIN_DAYS = 7;
const MAX_DAYS = 730;
const DEFAULT_DAYS = 90;

/** Settings → Data retention: how long closed availability spans are kept. */
export function AvailabilityRetentionCard() {
  const { t } = useTranslation('availability');
  const { t: ts } = useTranslation('settings');
  const { data } = useAvailabilitySettings();
  const save = useSaveAvailabilitySettings();
  const [days, setDays] = useState(DEFAULT_DAYS);
  const [synced, setSynced] = useState<AvailabilitySettings | undefined>(undefined);
  if (data !== synced) {
    setSynced(data);
    if (data) setDays(data.retentionDays);
  }

  return (
    <SettingsGroup
      icon={IconTimeline}
      title={t('retention.title')}
      description={t('retention.description')}
      scope={ts('general.scopeGlobal')}
      actions={
        <Button
          permission={PERM.SETTINGS_MANAGE}
          onClick={() => save.mutate({ retentionDays: days })}
          disabled={save.isPending || days < MIN_DAYS || days > MAX_DAYS}
        >
          {t('retention.save')}
        </Button>
      }
    >
      <SettingsField label={t('retention.days')} hint={t('retention.daysHint')} htmlFor="availability-retention-days">
        <NumberInput
          id="availability-retention-days"
          value={days}
          onChange={setDays}
          min={MIN_DAYS}
          max={MAX_DAYS}
          suffix={t('retention.daysSuffix')}
        />
      </SettingsField>
    </SettingsGroup>
  );
}
