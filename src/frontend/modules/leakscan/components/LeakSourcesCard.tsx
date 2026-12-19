// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { Switch } from '@resources/components/ui/Switch';
import { useEnvironmentList } from '@resources/hooks/useEnvironmentList';
import { usePermission } from '@core/auth/usePermission';
import { PERM } from '@core/auth/permissionKeys';
import { useSaveLeakSources, type LeakKind, type LeakSettings, type LeakSourceSetting } from '../hooks/useLeakscan';

/** The switch a kind shows: its own row if there is one, else its default. */
function kindEnabled(rows: LeakSourceSetting[], kind: LeakKind, fallback: boolean) {
  return rows.find((r) => r.kind === kind && !r.environmentId)?.enabled ?? fallback;
}

/** Applies one switch to the draft rows, adding or replacing the row it names. */
export function setRow(rows: LeakSourceSetting[], kind: LeakKind, environmentId: string, enabled: boolean) {
  const rest = rows.filter((r) => !(r.kind === kind && (r.environmentId ?? '') === environmentId));
  const prev = rows.find((r) => r.kind === kind && (r.environmentId ?? '') === environmentId);
  return [...rest, { kind, enabled, maxBytes: prev?.maxBytes ?? 0, ...(environmentId ? { environmentId } : {}) }];
}

/**
 * One switch per source kind, and the per-environment opt-in for container logs read over a
 * remote agent, which is off unless an environment is switched on here.
 */
export function LeakSourcesCard({ settings }: { settings: LeakSettings }) {
  const { t } = useTranslation('leakscan');
  const save = useSaveLeakSources();
  const canManage = usePermission(PERM.LEAKSCAN_MANAGE);
  const environments = useEnvironmentList();
  const [rows, setRows] = useState<LeakSourceSetting[]>(settings.sources);
  const agents = (environments.data ?? []).filter((e) => e.connectionType === 'agent');

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('settings.sources')}</CardTitle>
        <CardDescription>{t('settings.sourcesHint')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <ul className="divide-y divide-border">
          {settings.kinds.map((k) => (
            <li key={k.kind} className="flex items-center justify-between gap-4 py-2">
              <span className="flex flex-col">
                <span className="text-sm font-medium text-foreground">{t(`kind.${k.kind}`)}</span>
                <span className="text-xs text-muted-foreground">
                  {k.registered
                    ? t(k.defaultEnabled ? 'settings.defaultOn' : 'settings.defaultOff')
                    : t('settings.notLoaded')}
                </span>
              </span>
              <span className="flex items-center gap-2">
                {!k.registered && <Badge variant="secondary">{t('settings.notLoaded')}</Badge>}
                <Switch
                  checked={kindEnabled(rows, k.kind, k.defaultEnabled)}
                  disabled={!canManage || !k.registered}
                  onCheckedChange={(on) => setRows((r) => setRow(r, k.kind, '', on))}
                  aria-label={t(`kind.${k.kind}`)}
                />
              </span>
            </li>
          ))}
        </ul>
        <div className="space-y-2">
          <p className="text-sm font-medium text-foreground">{t('settings.agentEnvironments')}</p>
          <p className="text-xs text-muted-foreground">{t('settings.agentHint')}</p>
          {agents.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t('settings.noAgents')}</p>
          ) : (
            <ul className="divide-y divide-border">
              {agents.map((env) => (
                <li key={env.id} className="flex items-center justify-between py-2">
                  <span className="text-sm text-foreground">{env.name}</span>
                  <Switch
                    checked={rows.some((r) => r.kind === 'container_logs' && r.environmentId === env.id && r.enabled)}
                    disabled={!canManage}
                    onCheckedChange={(on) => setRows((r) => setRow(r, 'container_logs', env.id, on))}
                    aria-label={env.name}
                  />
                </li>
              ))}
            </ul>
          )}
        </div>
        <div className="flex justify-end">
          <Button permission={PERM.LEAKSCAN_MANAGE} onClick={() => save.mutate(rows)} disabled={save.isPending}>
            {t('settings.save')}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
