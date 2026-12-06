// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Label } from '@resources/components/ui/Label';
import { Switch } from '@resources/components/ui/Switch';

type Props = {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  /** False without host_self.manage: the switch stays off and says which key is missing. */
  allowed: boolean;
  /** The default folder, or null until the names it is built from are valid. */
  path: string | null;
};

export function DataRootDefaultSwitch({ checked, onCheckedChange, allowed, path }: Props) {
  const { t } = useTranslation('podman');
  const switchId = useId();
  return (
    <div className="flex flex-col gap-1 rounded-md border border-border p-3">
      <div className="flex items-center gap-2">
        <Switch id={switchId} checked={checked} disabled={!allowed} onCheckedChange={onCheckedChange} />
        <Label htmlFor={switchId}>{t('dataRoot.useDefault')}</Label>
      </div>
      {!allowed && <p className="text-xs text-muted-foreground">{t('dataRoot.needsHostSelf')}</p>}
      {allowed && checked && (
        <p className="font-mono text-xs break-all text-muted-foreground">
          {path === null ? t('dataRoot.nameFirst') : t('dataRoot.folder', { path })}
        </p>
      )}
    </div>
  );
}
