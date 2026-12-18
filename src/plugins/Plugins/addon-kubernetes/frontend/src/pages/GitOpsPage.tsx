// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconSettings } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@resources/components/ui/Tabs';
import { PageHeader } from '@resources/layout/PageHeader';
import { ClusterSelect } from '../components/ClusterSelect';
import { ArgoAppDrawer } from '../components/gitops/ArgoAppDrawer';
import { ArgoApplicationsTable } from '../components/gitops/ArgoApplicationsTable';
import { ArgoSettingsDialog } from '../components/gitops/ArgoSettingsDialog';
import { ArgoSyncDialog } from '../components/gitops/ArgoSyncDialog';
import { FluxSuspendDialog } from '../components/gitops/FluxSuspendDialog';
import { FluxTable } from '../components/gitops/FluxTable';
import { GitOpsAccessDenied, GitOpsNotInstalled } from '../components/gitops/GitOpsStates';
import {
  useArgoApplications,
  useArgoRefresh,
  useArgoSettings,
  useFluxObjects,
  useFluxReconcile,
  useFluxResume,
} from '../hooks/useGitOps';
import { usePluginNavigate, usePluginSplat } from '../nav-context';
import { KUBE_PERM } from '../permissions';
import type { ArgoRef, FluxRef } from '../gitops-types';

type GitOpsTab = 'argocd' | 'flux';

/** `gitops`, `gitops/flux`, or `gitops/argocd/<ns>/<name>` (a palette hit opens its drawer). */
function parseSplat(splat: string): { tab: GitOpsTab; app: ArgoRef | null } {
  const [, tab, namespace, appName] = splat.split('/');
  if (tab === 'flux') return { tab: 'flux', app: null };
  return { tab: 'argocd', app: namespace && appName ? { namespace, name: appName } : null };
}

export function GitOpsPage() {
  const { t } = useTranslation('kubernetes');
  const navigate = usePluginNavigate();
  const { tab, app: linkedApp } = parseSplat(usePluginSplat());
  const settings = useArgoSettings();
  const [settingsOpen, setSettingsOpen] = useState(false);

  return (
    <div className="flex h-full min-h-0 w-full flex-col gap-4">
      <PageHeader
        title={t('gitops.title')}
        description={t('gitops.description')}
        actions={
          <div className="flex items-center gap-2">
            <ClusterSelect />
            <Button
              variant="outline"
              size="sm"
              permission={KUBE_PERM.CLUSTERS_MANAGE}
              disabled={!settings.data}
              onClick={() => setSettingsOpen(true)}
            >
              <IconSettings className="size-4" />
              {t('gitops.actions.settings')}
            </Button>
          </div>
        }
      />
      <Tabs value={tab} onValueChange={(value) => navigate(value === 'flux' ? 'gitops/flux' : 'gitops')}>
        <TabsList aria-label={t('gitops.tabs.label')}>
          <TabsTrigger value="argocd">{t('gitops.tabs.argocd')}</TabsTrigger>
          <TabsTrigger value="flux">{t('gitops.tabs.flux')}</TabsTrigger>
        </TabsList>
        <TabsContent value="argocd" className="min-h-0 overflow-y-auto">
          <ArgoTab linkedApp={linkedApp} />
        </TabsContent>
        <TabsContent value="flux" className="min-h-0 overflow-y-auto">
          <FluxTab />
        </TabsContent>
      </Tabs>
      {settings.data && settingsOpen && (
        <ArgoSettingsDialog settings={settings.data} open={settingsOpen} onOpenChange={setSettingsOpen} />
      )}
    </div>
  );
}

function ArgoTab({ linkedApp }: { linkedApp: ArgoRef | null }) {
  const { t } = useTranslation('kubernetes');
  const navigate = usePluginNavigate();
  const list = useArgoApplications();
  const settings = useArgoSettings();
  const refresh = useArgoRefresh();
  const [syncTarget, setSyncTarget] = useState<ArgoRef | null>(null);
  const [drawerTarget, setDrawerTarget] = useState<ArgoRef | null>(null);
  const shownDrawer = drawerTarget ?? linkedApp;

  if (list.isLoading) return <Spinner />;
  if (list.error) {
    return <ErrorState variant="card" title={t('gitops.errors.loadFailed')} error={list.error} onRetry={() => void list.refetch()} />;
  }
  if (!list.data) return null;
  if (list.data.denied) return <GitOpsAccessDenied denied={list.data.denied} />;
  if (!list.data.installed) return <GitOpsNotInstalled controller="argocd" />;
  if (list.data.applications.length === 0) {
    return <p className="p-4 text-sm text-muted-foreground">{t('gitops.empty.noApplications')}</p>;
  }
  return (
    <>
      <ArgoApplicationsTable
        applications={list.data.applications}
        onSync={setSyncTarget}
        onRefresh={(ref) => refresh.mutate({ ...ref, hard: false })}
        onDetails={setDrawerTarget}
      />
      {syncTarget && (
        <ArgoSyncDialog
          key={`${syncTarget.namespace}/${syncTarget.name}`}
          target={syncTarget}
          sourceCount={
            list.data.applications.find(
              (app) => app.namespace === syncTarget.namespace && app.name === syncTarget.name,
            )?.sourceCount
          }
          settings={settings.data}
          open
          onOpenChange={(nextOpen) => {
            if (!nextOpen) setSyncTarget(null);
          }}
        />
      )}
      <ArgoAppDrawer
        target={shownDrawer}
        onOpenChange={(nextOpen) => {
          if (nextOpen) return;
          setDrawerTarget(null);
          if (linkedApp) navigate('gitops', { replace: true });
        }}
      />
    </>
  );
}

function FluxTab() {
  const { t } = useTranslation('kubernetes');
  const list = useFluxObjects();
  const reconcile = useFluxReconcile();
  const resume = useFluxResume();
  const [suspendTarget, setSuspendTarget] = useState<FluxRef | null>(null);

  if (list.isLoading) return <Spinner />;
  if (list.error) {
    return <ErrorState variant="card" title={t('gitops.errors.loadFailed')} error={list.error} onRetry={() => void list.refetch()} />;
  }
  if (!list.data) return null;
  if (list.data.denied) return <GitOpsAccessDenied denied={list.data.denied} />;
  if (!list.data.installed) return <GitOpsNotInstalled controller="flux" />;
  if (list.data.items.length === 0) {
    return <p className="p-4 text-sm text-muted-foreground">{t('gitops.empty.noFluxObjects')}</p>;
  }
  return (
    <>
      <FluxTable
        items={list.data.items}
        onReconcile={(ref) => reconcile.mutate(ref)}
        onSuspend={setSuspendTarget}
        onResume={(ref) => resume.mutate(ref)}
      />
      {suspendTarget && (
        <FluxSuspendDialog
          target={suspendTarget}
          open
          onOpenChange={(nextOpen) => {
            if (!nextOpen) setSuspendTarget(null);
          }}
        />
      )}
    </>
  );
}
