// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ReadableScheduleField } from '@resources/components/ReadableScheduleField';
import { Button } from '@resources/components/ui/Button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { formatDate } from '@resources/utils/format';
import { describeCron } from '@resources/utils/schedule';
import { PERM } from '@core/auth/permissionKeys';
import { useSaveLeakSchedule, type LeakSettings } from '../hooks/useLeakscan';

/** The run schedule: readable builder over the stored cron, with its next fire time. */
export function LeakScheduleCard({ settings }: { settings: LeakSettings }) {
  const { t } = useTranslation('leakscan');
  const { t: tCommon } = useTranslation('common');
  const save = useSaveLeakSchedule();
  const [cron, setCron] = useState(settings.cron);

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('settings.schedule')}</CardTitle>
        <CardDescription>
          {describeCron(settings.cron, tCommon)}
          <span className="ml-2 font-mono opacity-70">{settings.cron}</span>
          {settings.nextRunAt && (
            <span className="ml-2">{t('settings.nextRun', { time: formatDate(settings.nextRunAt) })}</span>
          )}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        <ReadableScheduleField
          value={cron}
          label={t('settings.schedule')}
          hint={t('settings.scheduleHint')}
          onChange={setCron}
        />
        <div className="flex justify-end">
          <Button
            permission={PERM.LEAKSCAN_MANAGE}
            onClick={() => save.mutate(cron)}
            disabled={save.isPending || cron === settings.cron}
          >
            {t('settings.save')}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
