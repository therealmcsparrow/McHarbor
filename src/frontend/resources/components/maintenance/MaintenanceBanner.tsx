// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconTool } from '@tabler/icons-react';
import { DockableBanner } from '@resources/layout/DockableBanner';
import { useLocaleFormat } from '@resources/hooks/useLocaleFormat';
import { useMaintenanceList } from '@resources/hooks/useMaintenance';
import { useEnvironmentStore } from '@resources/stores/environment';
import { formatDate } from '@resources/utils/format';

/**
 * Names the selected environment when it is in maintenance, on every page under the shell, so a
 * page that acts on the environment never does so without the operator seeing why alerts are quiet.
 */
export function MaintenanceBanner({ className }: { className?: string }) {
  const { t } = useTranslation('environments');
  const formatPrefs = useLocaleFormat();
  const currentId = useEnvironmentStore((s) => s.currentId);
  const list = useMaintenanceList();
  const state = list.data?.find((item) => item.environmentId === currentId);
  if (!state) return null;

  return (
    <DockableBanner
      id={`maintenance-${state.environmentId}`}
      label={t('maintenance.banner.chip', { name: state.environmentName })}
      tone="warning"
      icon={<IconTool className="size-4" aria-hidden="true" />}
      className={className}
    >
      <p className="font-medium text-foreground">{t('maintenance.banner.title', { name: state.environmentName })}</p>
      <p className="text-xs text-muted-foreground">
        {state.reason ? `${state.reason}. ` : ''}
        {t('maintenance.banner.paused')}
        {state.until ? ` ${t('maintenance.banner.until', { when: formatDate(state.until, formatPrefs) })}` : ''}
      </p>
    </DockableBanner>
  );
}
