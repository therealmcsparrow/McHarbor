// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconCopy } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { Switch } from '@resources/components/ui/Switch';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { copyToClipboard } from '@resources/utils/clipboard';
import { formatDate } from '@resources/utils/format';
import { PERM } from '@core/auth/permissionKeys';
import {
  useDecideMcpAction,
  useMcpActions,
  useMcpSettings,
  useSetMcpEnabled,
  type McpAction,
} from '../hooks/useMcpServer';

function endpointUrl(): string {
  return `${window.location.origin}/api/mcp`;
}

function ConnectionSnippet() {
  const { t } = useTranslation('settings');
  const command = `claude mcp add --transport http mcharbor ${endpointUrl()} --header "Authorization: Bearer <api-key>"`;
  return (
    <div className="space-y-1">
      <p className="text-xs text-muted-foreground">{t('mcp.connectHint')}</p>
      <div className="flex items-start gap-2 rounded-md border border-border bg-muted/50 p-2">
        <code className="min-w-0 flex-1 font-mono text-xs break-all text-foreground">{command}</code>
        <Button variant="ghost" size="icon" aria-label={t('mcp.copy')} onClick={() => void copyToClipboard(command)}>
          <IconCopy className="size-4" />
        </Button>
      </div>
    </div>
  );
}

function PendingActions() {
  const { t } = useTranslation('settings');
  const actions = useMcpActions(true);
  const approve = useDecideMcpAction('approve');
  const deny = useDecideMcpAction('deny');
  const [pending, setPending] = useState<McpAction | null>(null);

  if (actions.isError) return <ErrorState error={actions.error} onRetry={() => void actions.refetch()} />;
  const rows = actions.data ?? [];
  if (rows.length === 0) return <p className="text-xs text-muted-foreground">{t('mcp.noPending')}</p>;

  return (
    <>
      <ul className="divide-y divide-border rounded-md border border-border" aria-label={t('mcp.pendingTitle')}>
        {rows.map((a) => (
          <li key={a.id} className="flex flex-wrap items-center gap-3 px-3 py-2 text-xs">
            <Badge variant="outline">{a.tool}</Badge>
            <span className="text-muted-foreground">{formatDate(a.executedAt)}</span>
            <span className="ml-auto flex gap-2">
              <Button
                size="sm"
                variant="outline"
                permission={PERM.AI_ASSISTANT_ACT}
                disabled={deny.isPending}
                onClick={() => deny.mutate(a.id)}
              >
                {t('mcp.deny')}
              </Button>
              <Button size="sm" permission={PERM.AI_ASSISTANT_ACT} onClick={() => setPending(a)}>
                {t('mcp.approve')}
              </Button>
            </span>
          </li>
        ))}
      </ul>
      {/* Approve runs the held tool (HandleApproveMCPAction), so it shows the stored plan first.
          Deny only marks the action denied, so it needs no confirmation. */}
      <MutationConfirmDialog
        open={pending !== null}
        onOpenChange={(isOpen) => {
          if (!isOpen) setPending(null);
        }}
        title={t('mcp.confirmTitle', { tool: pending?.tool ?? '' })}
        description={t('mcp.confirmDescription')}
        confirmLabel={t('mcp.approve')}
        variant="caution"
        permission={PERM.AI_ASSISTANT_ACT}
        mutation={approve}
        variables={pending?.id ?? ''}
      >
        <pre className="max-h-[240px] overflow-auto rounded-md border border-border bg-muted/50 p-2 font-mono text-xs whitespace-pre-wrap text-foreground">
          {pending?.planJson || pending?.argsJson || ''}
        </pre>
      </MutationConfirmDialog>
    </>
  );
}

// The endpoint is off on every install: an API key alone must not open the
// instance to outside agents until an administrator decides it should.
export function McpServerCard() {
  const { t } = useTranslation('settings');
  const settings = useMcpSettings();
  const save = useSetMcpEnabled();
  const manageGate = usePermissionGate(PERM.AI_ASSISTANT_MANAGE);
  const enabled = settings.data?.enabled ?? false;

  return (
    <section className="mc-glass mt-6 space-y-4 rounded-lg p-4" aria-labelledby="mcp-card-title">
      <div className="flex items-start justify-between gap-4">
        <div className="space-y-1">
          <h3 id="mcp-card-title" className="text-sm font-semibold text-foreground">
            {t('mcp.title')}
          </h3>
          <p className="text-xs text-muted-foreground">{t('mcp.description')}</p>
          {manageGate.denied && <p className="text-xs text-muted-foreground">{manageGate.reason}</p>}
        </div>
        <Switch
          aria-labelledby="mcp-card-title"
          checked={enabled}
          disabled={settings.isLoading || save.isPending || manageGate.denied}
          onCheckedChange={(v) => save.mutate(v)}
        />
      </div>
      {settings.isError && <ErrorState error={settings.error} onRetry={() => void settings.refetch()} />}
      {enabled && (
        <>
          <ConnectionSnippet />
          <div className="space-y-2">
            <h4 className="text-xs font-semibold text-foreground">{t('mcp.pendingTitle')}</h4>
            <PendingActions />
          </div>
        </>
      )}
    </section>
  );
}
