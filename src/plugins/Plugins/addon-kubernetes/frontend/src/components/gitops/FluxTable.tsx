// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconPlayerPause, IconPlayerPlay, IconRefresh } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { StatusError } from '@resources/components/ui/StatusError';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@resources/components/ui/Table';
import { KUBE_PERM } from '../../permissions';
import type { FluxObject, FluxRef } from '../../gitops-types';
import { readyTone, shortRevision } from './gitops-format';

type Props = {
  items: FluxObject[];
  onReconcile: (ref: FluxRef) => void;
  onSuspend: (ref: FluxRef) => void;
  onResume: (ref: FluxRef) => void;
};

export function FluxTable({ items, onReconcile, onSuspend, onResume }: Props) {
  const { t } = useTranslation('kubernetes');
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t('gitops.columns.name')}</TableHead>
          <TableHead>{t('gitops.columns.namespace')}</TableHead>
          <TableHead>{t('gitops.columns.kind')}</TableHead>
          <TableHead>{t('gitops.columns.source')}</TableHead>
          <TableHead>{t('gitops.columns.revision')}</TableHead>
          <TableHead>{t('gitops.columns.ready')}</TableHead>
          <TableHead>{t('gitops.columns.drift')}</TableHead>
          <TableHead className="text-right">{t('gitops.columns.actions')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {items.map((item) => (
          <FluxRow
            key={`${item.kind}/${item.namespace}/${item.name}`}
            item={item}
            onReconcile={onReconcile}
            onSuspend={onSuspend}
            onResume={onResume}
          />
        ))}
      </TableBody>
    </Table>
  );
}

function FluxRow({ item, onReconcile, onSuspend, onResume }: { item: FluxObject } & Omit<Props, 'items'>) {
  const { t } = useTranslation('kubernetes');
  const ref: FluxRef = { kind: item.kind, namespace: item.namespace, name: item.name };
  const source = item.sourceKind ? `${item.sourceKind}/${item.sourceName ?? ''}` : '';
  return (
    <TableRow>
      <TableCell className="font-medium">
        <div className="flex flex-wrap items-center gap-2">
          <span>{item.name}</span>
          {item.suspended && <Badge variant="warning">{t('gitops.status.suspended')}</Badge>}
          {item.reconciling && <Badge variant="info">{t('gitops.status.reconciling')}</Badge>}
        </div>
      </TableCell>
      <TableCell>{item.namespace}</TableCell>
      <TableCell>
        {item.kind === 'kustomizations' ? t('gitops.kinds.kustomization') : t('gitops.kinds.helmRelease')}
      </TableCell>
      <TableCell className="max-w-[14rem] truncate" title={source}>
        {source}
      </TableCell>
      <TableCell className="font-mono text-xs" title={item.lastAppliedRevision}>
        {shortRevision(item.lastAppliedRevision)}
        {item.sourceRevision && item.sourceRevision !== item.lastAppliedRevision && (
          <p className="text-muted-foreground">{shortRevision(item.sourceRevision)}</p>
        )}
      </TableCell>
      <TableCell>
        <div className="flex items-center gap-2">
          <Badge variant={readyTone(item.ready)}>
            {item.ready === 'True'
              ? t('gitops.status.ready')
              : item.ready === 'False'
                ? t('gitops.status.notReady')
                : t('gitops.status.unknown')}
          </Badge>
          {item.ready === 'False' && <StatusError error={item.readyMessage} title={item.readyReason} />}
        </div>
      </TableCell>
      <TableCell>
        <div className="flex flex-wrap gap-1">
          {item.driftReasons.length === 0 ? (
            <Badge variant="success">{t('gitops.status.inSync')}</Badge>
          ) : (
            item.driftReasons.map((reason) => (
              <Badge key={reason} variant="warning">
                {reason === 'not_ready'
                  ? t('gitops.reasons.not_ready')
                  : reason === 'revision_behind'
                    ? t('gitops.reasons.revision_behind')
                    : t('gitops.reasons.helm_drifted')}
              </Badge>
            ))
          )}
        </div>
      </TableCell>
      <TableCell>
        <div className="flex justify-end gap-1">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t('gitops.actions.reconcile')}
            permission={KUBE_PERM.GITOPS_MANAGE}
            disabled={item.suspended}
            onClick={() => onReconcile(ref)}
          >
            <IconRefresh className="size-4" />
          </Button>
          {item.suspended ? (
            <Button variant="outline" size="sm" permission={KUBE_PERM.GITOPS_MANAGE} onClick={() => onResume(ref)}>
              <IconPlayerPlay className="size-4" />
              {t('gitops.actions.resume')}
            </Button>
          ) : (
            <Button variant="outline" size="sm" permission={KUBE_PERM.GITOPS_MANAGE} onClick={() => onSuspend(ref)}>
              <IconPlayerPause className="size-4" />
              {t('gitops.actions.suspend')}
            </Button>
          )}
        </div>
      </TableCell>
    </TableRow>
  );
}
