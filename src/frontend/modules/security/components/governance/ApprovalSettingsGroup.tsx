// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconClockHour4 } from '@tabler/icons-react';
import { SettingsGroup } from '@resources/components/settings/SettingsGroup';
import { Button } from '@resources/components/ui/Button';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Text as TypographyText } from '@resources/components/ui/Typography';
import { PERM } from '@core/auth/permissionKeys';
import { useApprovalSettings, useSaveApprovalSettings, type ApprovalSettings } from '../../hooks/useApprovals';

/** The approvals settings: how long a call parked because its API key could not step up stays open. */
export function ApprovalSettingsGroup() {
  const { t } = useTranslation('security');
  const settings = useApprovalSettings();

  return (
    <SettingsGroup
      icon={IconClockHour4}
      title={t('governance.approvalSettings.title')}
      description={t('governance.approvalSettings.description')}
    >
      {settings.isLoading && (
        <TypographyText size="sm" tone="muted">
          {t('common:common.loading')}
        </TypographyText>
      )}
      {/* Keyed on the stored value so a save, or another admin's change, reseeds the draft. */}
      {settings.data && <ParkExpiryForm key={settings.data.stepUpParkExpiryMinutes} settings={settings.data} />}
    </SettingsGroup>
  );
}

function ParkExpiryForm({ settings }: { settings: ApprovalSettings }) {
  const { t } = useTranslation('security');
  const save = useSaveApprovalSettings();
  const [draft, setDraft] = useState(String(settings.stepUpParkExpiryMinutes));
  const minutes = Number(draft);
  const valid =
    draft.trim() !== '' &&
    Number.isInteger(minutes) &&
    minutes >= settings.minMinutes &&
    minutes <= settings.maxMinutes;

  return (
    <form
      className="flex flex-wrap items-end gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (valid) save.mutate({ stepUpParkExpiryMinutes: minutes });
      }}
    >
      <div className="space-y-1">
        <Label htmlFor="approval-park-expiry">{t('governance.approvalSettings.parkExpiry')}</Label>
        <Input
          id="approval-park-expiry"
          type="number"
          inputMode="numeric"
          min={settings.minMinutes}
          max={settings.maxMinutes}
          step={1}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          aria-invalid={!valid}
          className="w-40"
        />
        <TypographyText size="xs" tone="muted">
          {t('governance.approvalSettings.parkExpiryHint', {
            min: settings.minMinutes,
            max: settings.maxMinutes,
            default: settings.defaultMinutes,
          })}
        </TypographyText>
      </div>
      <Button
        type="submit"
        size="sm"
        permission={PERM.APPROVALS_MANAGE}
        disabled={!valid || save.isPending || minutes === settings.stepUpParkExpiryMinutes}
      >
        {t('common:actions.save')}
      </Button>
    </form>
  );
}
