// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconListDetails, IconRefresh, IconRocket } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { StatusError } from '@resources/components/ui/StatusError';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@resources/components/ui/Table';
import { KUBE_PERM } from '../../permissions';
import type { ArgoApplication, ArgoRef } from '../../gitops-types';
import { ArgoStatusText } from './ArgoStatusText';
import { argoSource, healthTone, operationFailed, shortRevision, syncTone } from './gitops-format';

type Props = {
  applications: ArgoApplication[];
  onSync: (ref: ArgoRef) => void;
  onRefresh: (ref: ArgoRef) => void;
  onDetails: (ref: ArgoRef) => void;
};

export function ArgoApplicationsTable({ applications, onSync, onRefresh, onDetails }: Props) {
  const { t } = useTranslation('kubernetes');
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t('gitops.columns.name')}</TableHead>
          <TableHead>{t('gitops.columns.namespace')}</TableHead>
          <TableHead>{t('gitops.columns.source')}</TableHead>
          <TableHead>{t('gitops.columns.revision')}</TableHead>
          <TableHead>{t('gitops.columns.sync')}</TableHead>
          <TableHead>{t('gitops.columns.health')}</TableHead>
          <TableHead>{t('gitops.columns.drift')}</TableHead>
          <TableHead>{t('gitops.columns.lastOperation')}</TableHead>
          <TableHead className="text-right">{t('gitops.columns.actions')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {applications.map((app) => (
          <ArgoRow
            key={`${app.namespace}/${app.name}`}
            app={app}
            onSync={onSync}
            onRefresh={onRefresh}
            onDetails={onDetails}
          />
        ))}
      </TableBody>
    </Table>
  );
}

function ArgoRow({ app, onSync, onRefresh, onDetails }: { app: ArgoApplication } & Omit<Props, 'applications'>) {
  const { t } = useTranslation('kubernetes');
  const ref = { namespace: app.namespace, name: app.name };
  const op = app.lastOperation;
  return (
    <TableRow>
      <TableCell className="font-medium">
        <div className="flex flex-wrap items-center gap-2">
          <span>{app.name}</span>
          {app.autoSync && <Badge variant="secondary">{t('gitops.status.autoSync')}</Badge>}
          {app.deleting && <Badge variant="destructive">{t('gitops.status.deleting')}</Badge>}
        </div>
        <p className="text-xs text-muted-foreground">{app.project}</p>
      </TableCell>
      <TableCell>{app.namespace}</TableCell>
      <TableCell className="max-w-[18rem] truncate" title={argoSource(app)}>
        {argoSource(app)}
        {app.sourceCount > 1 && (
          <span className="ml-1 text-xs text-muted-foreground">
            {t('gitops.status.sources', { count: app.sourceCount - 1 })}
          </span>
        )}
      </TableCell>
      <TableCell className="font-mono text-xs" title={app.syncRevision}>
        {app.targetRevision}
        {app.syncRevision && <p className="text-muted-foreground">{shortRevision(app.syncRevision)}</p>}
      </TableCell>
      <TableCell>
        <Badge variant={syncTone(app.syncStatus)}>
          <ArgoStatusText group="sync" value={app.syncStatus} />
        </Badge>
      </TableCell>
      <TableCell>
        <Badge variant={healthTone(app.healthStatus)}>
          <ArgoStatusText group="health" value={app.healthStatus} />
        </Badge>
      </TableCell>
      <TableCell>
        <div className="flex flex-wrap gap-1">
          {app.driftCount === 0 && app.pruneCount === 0 ? (
            <Badge variant="success">{t('gitops.status.inSync')}</Badge>
          ) : (
            <>
              {app.driftCount > 0 && (
                <Badge variant="warning">{t('gitops.status.outOfSync', { count: app.driftCount })}</Badge>
              )}
              {app.pruneCount > 0 && (
                <Badge variant="secondary">{t('gitops.status.toPrune', { count: app.pruneCount })}</Badge>
              )}
            </>
          )}
        </div>
      </TableCell>
      <TableCell>
        {app.operationRunning ? (
          <Badge variant="info">{t('gitops.status.operationRunning')}</Badge>
        ) : (
          op && (
            <div className="flex items-center gap-2">
              <Badge variant={operationFailed(op.phase) ? 'destructive' : 'secondary'}>
                <ArgoStatusText group="phase" value={op.phase} />
              </Badge>
              {operationFailed(op.phase) && <StatusError error={op.message} title={op.phase} />}
            </div>
          )
        )}
      </TableCell>
      <TableCell>
        <div className="flex justify-end gap-1">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t('gitops.actions.details')}
            onClick={() => onDetails(ref)}
          >
            <IconListDetails className="size-4" />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t('gitops.actions.refresh')}
            permission={KUBE_PERM.GITOPS_MANAGE}
            onClick={() => onRefresh(ref)}
          >
            <IconRefresh className="size-4" />
          </Button>
          <Button
            variant="outline"
            size="sm"
            permission={KUBE_PERM.GITOPS_MANAGE}
            disabled={app.operationRunning || app.deleting}
            onClick={() => onSync(ref)}
          >
            <IconRocket className="size-4" />
            {t('gitops.actions.sync')}
          </Button>
        </div>
      </TableCell>
    </TableRow>
  );
}
