// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { useSaveAutoscalePolicy, useStackAutoscaling, useStackDeploys } from '@resources/hooks/useStacks';
import { timeAgo } from '@resources/utils/format';
import { AutoscalingServiceCard } from './AutoscalingServiceCard';

type AutoscalingTabProps = { stackName: string };

/** The scales this stack has had, newest first; a scale is a history row with the action `scale`. */
function ScaleHistory({ stackName }: AutoscalingTabProps) {
  const { t } = useTranslation('stacks');
  const { data: deploys = [] } = useStackDeploys(stackName);
  const scales = deploys.filter((d) => d.action === 'scale');
  if (scales.length === 0) {
    return <p className="py-6 text-center text-sm text-muted-foreground">{t('autoscaling.history.empty')}</p>;
  }
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-sm">
        <thead>
          <tr className="border-b border-border text-xs text-muted-foreground">
            <th className="px-2 py-2 font-medium">{t('hooks.history.when')}</th>
            <th className="px-2 py-2 font-medium">{t('autoscaling.history.change')}</th>
            <th className="px-2 py-2 font-medium">{t('hooks.history.actor')}</th>
            <th className="px-2 py-2 font-medium">{t('hooks.history.status')}</th>
          </tr>
        </thead>
        <tbody>
          {scales.map((r) => (
            <tr key={r.id} className="border-b border-border/50 align-top">
              <td className="px-2 py-2 text-muted-foreground">{timeAgo(r.startedAt)}</td>
              <td className="px-2 py-2">{r.detail}</td>
              <td className="px-2 py-2 text-muted-foreground">{r.actor}</td>
              <td className="px-2 py-2">
                <div className="flex items-center gap-1">
                  <Badge
                    variant={r.status === 'succeeded' ? 'success' : r.status === 'failed' ? 'destructive' : 'secondary'}
                  >
                    {t(`hooks.history.statusLabel.${r.status}`)}
                  </Badge>
                  {r.status === 'failed' && r.errorDetail !== '' && (
                    <StatusError error={r.errorDetail} title={t('autoscaling.history.failedTitle')} />
                  )}
                </div>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function AutoscalingTab({ stackName }: AutoscalingTabProps) {
  const { t } = useTranslation('stacks');
  const { data: view, isLoading } = useStackAutoscaling(stackName);
  const save = useSaveAutoscalePolicy();

  if (isLoading || !view) {
    return (
      <div className="flex h-64 items-center justify-center">
        <Spinner size="lg" />
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div>
        <h3 className="text-sm font-medium">{t('autoscaling.title')}</h3>
        <p className="text-xs text-muted-foreground">{t('autoscaling.description')}</p>
      </div>
      <div className="space-y-4">
        {view.services.map((service) => (
          <AutoscalingServiceCard
            // The draft restarts from what the server saved, so a rejected value never lingers after a save.
            key={`${service.name}:${JSON.stringify(service.policy)}`}
            service={service}
            saving={save.isPending}
            onSave={(policy) => save.mutate({ stackName, policy })}
          />
        ))}
      </div>
      <div className="space-y-2">
        <h3 className="text-sm font-medium">{t('autoscaling.history.title')}</h3>
        <ScaleHistory stackName={stackName} />
      </div>
    </div>
  );
}
