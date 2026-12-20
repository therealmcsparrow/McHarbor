// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconRocket, IconTrash } from '@tabler/icons-react';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import { PERM } from '../permissions';
import { formatDateTime } from '../date-format';
import {
  SwarmDeployRejectedError,
  useDeploySwarmStackDraft,
  useRemoveSwarmStackDraft,
  useSwarmStackDrafts,
} from '../hooks/useSwarmStacks';
import type { SwarmStackDraft } from '../types';

type Pending = { draft: SwarmStackDraft; action: 'deploy' | 'remove' };

/**
 * Stacks the host's stack importer recorded here without deploying them. Deploy substitutes the
 * stored env and runs the same deploy as the Deploy stack dialog; the panel is absent when none wait.
 */
export function StackDraftsPanel() {
  const { t } = useTranslation('swarm');
  const { data: drafts = [] } = useSwarmStackDrafts();
  const deploy = useDeploySwarmStackDraft();
  const remove = useRemoveSwarmStackDraft();
  const [pending, setPending] = useState<Pending | null>(null);
  if (drafts.length === 0) return null;
  const rejected = deploy.error instanceof SwarmDeployRejectedError ? deploy.error.rejected : [];

  return (
    <section className="space-y-3 rounded-lg border border-border bg-card p-4" aria-labelledby="swarm-stack-drafts">
      <div>
        <h2 id="swarm-stack-drafts" className="text-sm font-semibold text-foreground">
          {t('stackDrafts.title')}
        </h2>
        <p className="text-xs text-muted-foreground">{t('stackDrafts.description')}</p>
      </div>
      {deploy.isError && (
        <Alert
          variant="destructive"
          description={
            <>
              <span>{deploy.error.message}</span>
              {rejected.length > 0 && (
                <ul className="mt-1 list-disc pl-5">
                  {rejected.map((r) => (
                    <li key={r.service}>
                      <span className="font-mono">{r.service}</span>: {r.reason}
                    </li>
                  ))}
                </ul>
              )}
            </>
          }
        />
      )}
      <ul className="divide-y divide-border">
        {drafts.map((d) => (
          <li key={d.id} className="flex flex-wrap items-center justify-between gap-3 py-2">
            <div className="min-w-0">
              <p className="truncate font-mono text-sm text-foreground">{d.name}</p>
              <p className="truncate text-xs text-muted-foreground">
                {d.origin || t('stackDrafts.noOrigin')} · {formatDateTime(d.createdAt)} ·{' '}
                {t('stackDrafts.envKeys', { count: d.envKeys.length })}
              </p>
            </div>
            <div className="flex gap-2">
              <Button
                size="sm"
                permission={PERM.SWARM_STACKS_MANAGE}
                aria-label={t('stackDrafts.deployLabel', { name: d.name })}
                onClick={() => setPending({ draft: d, action: 'deploy' })}
              >
                <IconRocket className="size-4" />
                {t('stackDrafts.deploy')}
              </Button>
              <Button
                size="icon-sm"
                variant="ghost"
                permission={PERM.SWARM_STACKS_MANAGE}
                aria-label={t('stackDrafts.removeLabel', { name: d.name })}
                onClick={() => setPending({ draft: d, action: 'remove' })}
              >
                <IconTrash className="size-4" />
              </Button>
            </div>
          </li>
        ))}
      </ul>
      <ConfirmDialog
        open={pending !== null}
        onOpenChange={(next) => !next && setPending(null)}
        title={t(pending?.action === 'remove' ? 'stackDrafts.removeTitle' : 'stackDrafts.deployTitle', {
          name: pending?.draft.name ?? '',
        })}
        description={t(
          pending?.action === 'remove' ? 'stackDrafts.removeDescription' : 'stackDrafts.deployDescription',
        )}
        confirmLabel={t(pending?.action === 'remove' ? 'stackDrafts.remove' : 'stackDrafts.deploy')}
        variant={pending?.action === 'remove' ? 'destructive' : 'default'}
        permission={PERM.SWARM_STACKS_MANAGE}
        loading={deploy.isPending || remove.isPending}
        onConfirm={() => {
          if (!pending) return;
          if (pending.action === 'remove') remove.mutate(pending.draft.id);
          else deploy.mutate(pending.draft.id);
          setPending(null);
        }}
      />
    </section>
  );
}
