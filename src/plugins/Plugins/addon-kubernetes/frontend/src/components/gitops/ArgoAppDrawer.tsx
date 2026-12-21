// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { useArgoApplication, useArgoDiff, useArgoDiffReveal } from '../../hooks/useGitOps';
import { KUBE_PERM } from '../../permissions';
import { ArgoStatusText } from './ArgoStatusText';
import type { ArgoRef, ArgoResourceDiff } from '../../gitops-types';
import { healthTone, syncTone } from './gitops-format';

type Props = {
  target: ArgoRef | null;
  onOpenChange: (open: boolean) => void;
};

/**
 * Resource-level drift from the cluster, always; field-level differences from Argo CD's
 * API only when the operator asks and the cluster has a token.
 */
export function ArgoAppDrawer({ target, onOpenChange }: Props) {
  const { t } = useTranslation('kubernetes');
  const [showDiff, setShowDiff] = useState(false);
  const detail = useArgoApplication(target);
  const diff = useArgoDiff(target, showDiff);
  const reveal = useArgoDiffReveal();
  const shown = reveal.data ?? diff.data;
  const hasHiddenValues = Boolean(
    diff.data?.available && diff.data.resources.some((r) => !r.redacted && r.fields.some((f) => f.redacted)),
  );

  return (
    <Dialog
      open={Boolean(target)}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) {
          setShowDiff(false);
          reveal.reset();
        }
        onOpenChange(nextOpen);
      }}
    >
      <DialogContent className="max-w-3xl">
        <DialogHeader>
          <DialogTitle>{t('gitops.drawer.title', { name: target?.name ?? '' })}</DialogTitle>
          <DialogDescription>{t('gitops.drawer.description')}</DialogDescription>
        </DialogHeader>
        <DialogBody className="flex max-h-[70vh] flex-col gap-4 overflow-y-auto">
          {detail.isLoading && <Spinner />}
          {detail.error && <ErrorState variant="inline" title={t('gitops.errors.detailFailed')} error={detail.error} />}
          {detail.data && detail.data.drift.length === 0 && (
            <p className="text-sm text-muted-foreground">{t('gitops.drawer.empty')}</p>
          )}
          {detail.data && detail.data.drift.length > 0 && (
            <ul className="flex flex-col divide-y divide-border rounded-md border border-border">
              {detail.data.drift.map((r) => (
                <li
                  key={`${r.group}/${r.kind}/${r.namespace}/${r.name}`}
                  className="flex items-center gap-2 p-2 text-sm"
                >
                  <span className="font-mono text-xs text-muted-foreground">{r.kind}</span>
                  <span className="font-medium">{r.namespace ? `${r.namespace}/${r.name}` : r.name}</span>
                  <span className="ml-auto flex gap-1">
                    {r.requiresPruning ? (
                      <Badge variant="secondary">{t('gitops.drawer.prune')}</Badge>
                    ) : (
                      <Badge variant={syncTone(r.status)}>
                        <ArgoStatusText group="sync" value={r.status} />
                      </Badge>
                    )}
                    {r.health && (
                      <Badge variant={healthTone(r.health)}>
                        <ArgoStatusText group="health" value={r.health} />
                      </Badge>
                    )}
                  </span>
                </li>
              ))}
            </ul>
          )}

          <div>
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                reveal.reset();
                setShowDiff((v) => !v);
              }}
            >
              {showDiff ? t('gitops.drawer.hideDiff') : t('gitops.drawer.showDiff')}
            </Button>
            {showDiff && hasHiddenValues && !reveal.data && target && (
              <Button
                variant="outline"
                size="sm"
                className="ml-2"
                permission={KUBE_PERM.GITOPS_MANAGE}
                disabled={reveal.isPending}
                onClick={() => reveal.mutate(target)}
              >
                {t('gitops.drawer.reveal')}
              </Button>
            )}
          </div>
          {showDiff && reveal.error && (
            <ErrorState variant="inline" title={t('gitops.errors.revealFailed')} error={reveal.error} />
          )}
          {showDiff && reveal.data && <p className="text-xs text-muted-foreground">{t('gitops.drawer.revealNote')}</p>}
          {showDiff && diff.isLoading && <Spinner />}
          {showDiff && diff.error && (
            <ErrorState variant="inline" title={t('gitops.errors.diffFailed')} error={diff.error} />
          )}
          {showDiff && shown && !shown.available && (
            <p className="text-sm text-muted-foreground">{t('gitops.drawer.diffUnavailable')}</p>
          )}
          {showDiff && shown?.available && shown.resources.length === 0 && (
            <p className="text-sm text-muted-foreground">{t('gitops.drawer.diffEmpty')}</p>
          )}
          {showDiff &&
            shown?.available &&
            shown.resources.map((r) => <DiffEntry key={diffKey(r)} entry={r} revealed={Boolean(reveal.data)} />)}
          {showDiff && shown?.truncated && (
            <p className="text-xs text-muted-foreground">{t('gitops.drawer.truncated')}</p>
          )}
        </DialogBody>
      </DialogContent>
    </Dialog>
  );
}

function diffKey(r: ArgoResourceDiff): string {
  return `${r.group}/${r.kind}/${r.namespace}/${r.name}`;
}

function DiffEntry({ entry, revealed }: { entry: ArgoResourceDiff; revealed: boolean }) {
  const { t } = useTranslation('kubernetes');
  return (
    <section className="rounded-md border border-border">
      <header className="flex items-center gap-2 border-b border-border p-2 text-sm">
        <span className="font-mono text-xs text-muted-foreground">{entry.kind}</span>
        <span className="font-medium">{entry.namespace ? `${entry.namespace}/${entry.name}` : entry.name}</span>
        {entry.state === 'missing' && <Badge variant="warning">{t('gitops.drawer.missing')}</Badge>}
        {entry.state === 'extra' && <Badge variant="secondary">{t('gitops.drawer.extra')}</Badge>}
      </header>
      {entry.redacted && <p className="p-2 text-xs text-muted-foreground">{t('gitops.drawer.redacted')}</p>}
      {!entry.redacted && entry.fields.length > 0 && (
        <dl className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)] gap-x-3 gap-y-1 p-2 font-mono text-xs">
          <dt className="font-sans text-muted-foreground" />
          <dd className="font-sans text-muted-foreground">{t('gitops.drawer.target')}</dd>
          <dd className="font-sans text-muted-foreground">{t('gitops.drawer.live')}</dd>
          {entry.fields.map((f) => (
            <div key={f.path} className="contents">
              <dt className="break-all">{f.path}</dt>
              {f.redacted ? (
                <dd className="col-span-2 font-sans text-muted-foreground">
                  {t(revealed ? 'gitops.drawer.valueMasked' : 'gitops.drawer.valueHidden')}
                </dd>
              ) : (
                <>
                  <dd className="break-all text-success">{f.target}</dd>
                  <dd className="break-all text-warning">{f.inLive ? f.live : t('gitops.drawer.notSet')}</dd>
                </>
              )}
            </div>
          ))}
        </dl>
      )}
      {entry.truncated && <p className="p-2 text-xs text-muted-foreground">{t('gitops.drawer.truncated')}</p>}
    </section>
  );
}
