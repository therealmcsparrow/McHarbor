// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { IconArrowLeft } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { PageHeader } from '@resources/layout/PageHeader';
import { formatBytes } from '@resources/utils/format';
import { LeakRunsCard } from '../components/LeakRunsCard';
import { LeakScheduleCard } from '../components/LeakScheduleCard';
import { LeakSourcesCard } from '../components/LeakSourcesCard';
import { LeakWeakCard } from '../components/LeakWeakCard';
import { useLeakSettings } from '../hooks/useLeakscan';

export default function LeakScanSettingsPage() {
  const { t } = useTranslation('leakscan');
  const navigate = useNavigate();
  const settings = useLeakSettings();

  return (
    <div className="space-y-4">
      <PageHeader
        title={t('settings.title')}
        description={t('settings.description', { budget: formatBytes(settings.data?.budget ?? 0) })}
        actions={
          <Button variant="outline" onClick={() => void navigate('/security/leaks')}>
            <IconArrowLeft className="size-4" aria-hidden="true" />
            {t('settings.back')}
          </Button>
        }
      />
      {settings.isError ? (
        <ErrorState error={settings.error} onRetry={() => void settings.refetch()} />
      ) : !settings.data ? (
        <div className="flex justify-center py-8">
          <Spinner />
        </div>
      ) : (
        <div className="grid gap-4 lg:grid-cols-2">
          <LeakScheduleCard key={settings.data.cron} settings={settings.data} />
          <LeakSourcesCard settings={settings.data} />
          <LeakRunsCard />
          <LeakWeakCard />
        </div>
      )}
    </div>
  );
}
