// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Switch } from '@resources/components/ui/Switch';
import { Textarea } from '@resources/components/ui/Textarea';
import { FormField } from '@resources/components/ui/FormField';
import { Label } from '@resources/components/ui/Label';
import { usePermission } from '@core/auth/usePermission';
import { PERM } from '@core/auth/permissionKeys';

type PushRedeployFieldsProps = {
  enabled: boolean;
  watchPaths: string[];
  onChange: (patch: { redeployOnPush?: boolean; watchPaths?: string[] }) => void;
};

/** Opt-in to redeploy on a git push; changing it takes stacks.manage as well as the Git source key. */
export function PushRedeployFields({ enabled, watchPaths, onChange }: PushRedeployFieldsProps) {
  const { t } = useTranslation('gitops');
  const canManageStack = usePermission(PERM.STACKS_MANAGE);
  const canManageSource = usePermission(PERM.GITOPS_MANAGE);
  const allowed = canManageStack && canManageSource;

  return (
    <div className="flex flex-col gap-3 rounded-lg border border-border p-4">
      <div className="flex items-start justify-between gap-4">
        <div className="min-w-0">
          <Label htmlFor="git-source-push">{t('push.redeployOnPush')}</Label>
          <p className="text-xs text-muted-foreground">{t('push.redeployOnPushHint')}</p>
          {!allowed && <p className="mt-1 text-xs text-muted-foreground">{t('push.needsKeys')}</p>}
        </div>
        <Switch
          id="git-source-push"
          checked={enabled}
          disabled={!allowed}
          onCheckedChange={(redeployOnPush) => onChange({ redeployOnPush })}
        />
      </div>
      {enabled && (
        <FormField label={t('push.watchPaths')} htmlFor="git-source-watch" description={t('push.watchPathsHint')}>
          <Textarea
            id="git-source-watch"
            variant="outline"
            rows={3}
            disabled={!allowed}
            value={watchPaths.join('\n')}
            onChange={(e) => onChange({ watchPaths: e.target.value.split('\n') })}
          />
        </FormField>
      )}
    </div>
  );
}
