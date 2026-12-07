// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { DataRootPathField } from '@resources/components/storage/DataRootPathField';
import { appServiceName, stackFolderName } from '../installPaths';
import type { VolumeMount } from '../types';

interface InstallStepVolumesProps {
  volumes: VolumeMount[];
  onVolumeChange: (index: number, field: 'host' | 'container', value: string) => void;
  onUseDefaultChange: (index: number, useDefault: boolean) => void;
  envId: string;
  appSlug: string;
  /** The stack name the install will use; it is the folder under the data root. */
  stackName: string;
}

/** The part of a catalog host path below the app's own `/opt/appdata/<slug>/`, or null when it lies elsewhere. */
function ownDataPath(host: string, appSlug: string): string | null {
  const prefix = `/opt/appdata/${appSlug}/`;
  return host.startsWith(prefix) ? host.slice(prefix.length) : null;
}

export function InstallStepVolumes({
  volumes,
  onVolumeChange,
  onUseDefaultChange,
  envId,
  appSlug,
  stackName,
}: InstallStepVolumesProps) {
  const { t } = useTranslation('common');
  const installName = stackName.trim() || appSlug;

  if (volumes.length === 0) {
    return <p className="text-sm text-muted-foreground">{t('appStore.noVolumesConfigured')}</p>;
  }

  return (
    <div className="space-y-3">
      <table className="w-full text-sm">
        <thead className="bg-muted">
          <tr className="border-b border-border text-left">
            <th className="pb-2 font-medium text-foreground">{t('appStore.hostPath')}</th>
            <th className="pb-2 font-medium text-foreground">{t('appStore.containerPath')}</th>
          </tr>
        </thead>
        <tbody>
          {volumes.map((v, i) => {
            const rest = ownDataPath(v.host, appSlug);
            return (
              <tr key={`vol-${v.container}`} className="border-b border-border/50">
                <td className="py-2 pr-2">
                  {rest === null ? (
                    <input
                      type="text"
                      value={v.host}
                      aria-label={t('appStore.hostPath')}
                      onChange={(e) => onVolumeChange(i, 'host', e.target.value)}
                      className="mc-control w-full rounded border border-border bg-background px-2 text-sm text-foreground focus:border-primary focus:outline-none"
                    />
                  ) : (
                    <DataRootPathField
                      envId={envId}
                      workload={stackFolderName(installName)}
                      sub={`${appServiceName(installName)}/${rest}`}
                      value={v.host}
                      onValueChange={(host) => onVolumeChange(i, 'host', host)}
                      useDefault={v.useDefault === true}
                      onUseDefaultChange={(useDefault) => onUseDefaultChange(i, useDefault)}
                      label={t('appStore.hostPath')}
                    />
                  )}
                </td>
                <td className="py-2">
                  <input
                    type="text"
                    value={v.container}
                    aria-label={t('appStore.containerPath')}
                    onChange={(e) => onVolumeChange(i, 'container', e.target.value)}
                    className="mc-control w-full rounded border border-border bg-background px-2 text-sm text-foreground focus:border-primary focus:outline-none"
                  />
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
