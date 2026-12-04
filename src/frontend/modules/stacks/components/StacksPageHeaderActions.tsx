// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import {
  IconArrowUp,
  IconFilterOff,
  IconLayoutGrid,
  IconLayoutList,
  IconPlus,
  IconRefresh,
  IconRotate,
} from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Spinner } from '@resources/components/ui/Spinner';
import { PERM } from '@core/auth/permissionKeys';

type CommonProps = {
  t: (key: string, options?: Record<string, unknown>) => string;
  viewMode: 'table' | 'card';
  setViewMode: (mode: 'table' | 'card') => void;
};

type HeaderProps = CommonProps & {
  scope: 'header';
};

type ToolbarProps = CommonProps & {
  scope: 'toolbar';
  checkUpdatesPending: boolean;
  batchRunning: boolean;
  updatesAvailable: number;
  reinstallCount: number;
  pruneRunning: boolean;
  onCheckUpdates: () => void;
  onUpdateAll: () => void;
  onReinstallAll: () => void;
  onPruneUnused: () => void;
  setCreateOpen: (open: boolean) => void;
};

type StacksPageHeaderActionsProps = HeaderProps | ToolbarProps;

function ViewModeToggle({
  t,
  viewMode,
  setViewMode,
}: {
  t: (key: string, options?: Record<string, unknown>) => string;
  viewMode: 'table' | 'card';
  setViewMode: (mode: 'table' | 'card') => void;
}) {
  return (
    <div className="flex items-center rounded-lg border border-border">
      <Button
        variant={viewMode === 'table' ? 'default' : 'ghost'}
        size="icon-sm"
        onClick={() => setViewMode('table')}
        aria-label={t('tableView')}
      >
        <IconLayoutList className="h-4 w-4" />
      </Button>
      <Button
        variant={viewMode === 'card' ? 'default' : 'ghost'}
        size="icon-sm"
        onClick={() => setViewMode('card')}
        aria-label={t('cardView')}
      >
        <IconLayoutGrid className="h-4 w-4" />
      </Button>
    </div>
  );
}

function ActionButtons({
  t,
  checkUpdatesPending,
  batchRunning,
  updatesAvailable,
  reinstallCount,
  pruneRunning,
  onCheckUpdates,
  onUpdateAll,
  onReinstallAll,
  onPruneUnused,
  setCreateOpen,
}: {
  t: (key: string, options?: Record<string, unknown>) => string;
  checkUpdatesPending: boolean;
  batchRunning: boolean;
  updatesAvailable: number;
  reinstallCount: number;
  pruneRunning: boolean;
  onCheckUpdates: () => void;
  onUpdateAll: () => void;
  onReinstallAll: () => void;
  onPruneUnused: () => void;
  setCreateOpen: (open: boolean) => void;
}) {
  return (
    <>
      <Button variant="outline" onClick={onCheckUpdates} disabled={checkUpdatesPending || batchRunning}>
        {checkUpdatesPending ? <Spinner decorative size="sm" /> : <IconRefresh className="h-4 w-4" />}
        {t('updates.searchForUpdates')}
      </Button>
      {updatesAvailable > 0 && (
        <Button variant="outline" onClick={onUpdateAll} disabled={batchRunning}>
          {batchRunning ? <Spinner decorative size="sm" /> : <IconArrowUp className="h-4 w-4" />}
          {t('updates.updateAll', { count: updatesAvailable })}
        </Button>
      )}
      {reinstallCount > 0 && (
        <Button variant="outline" onClick={onReinstallAll} disabled={batchRunning}>
          {batchRunning ? <Spinner decorative size="sm" /> : <IconRotate className="h-4 w-4" />}
          {t('updates.reinstallAll', { count: reinstallCount })}
        </Button>
      )}
      <Button permission={PERM.STACKS_MANAGE} onClick={() => setCreateOpen(true)}>
        <IconPlus className="h-4 w-4" /> {t('deployStack')}
      </Button>
      <Button
        permission={PERM.STACKS_MANAGE}
        variant="outline"
        onClick={onPruneUnused}
        disabled={batchRunning || pruneRunning}
      >
        {pruneRunning ? <Spinner decorative size="sm" /> : <IconFilterOff className="h-4 w-4" />}
        {t('prune.button')}
      </Button>
    </>
  );
}

export function StacksPageHeaderActions(props: StacksPageHeaderActionsProps) {
  if (props.scope === 'header') {
    return <ViewModeToggle t={props.t} viewMode={props.viewMode} setViewMode={props.setViewMode} />;
  }
  return (
    <ActionButtons
      t={props.t}
      checkUpdatesPending={props.checkUpdatesPending}
      batchRunning={props.batchRunning}
      updatesAvailable={props.updatesAvailable}
      reinstallCount={props.reinstallCount}
      pruneRunning={props.pruneRunning}
      onCheckUpdates={props.onCheckUpdates}
      onUpdateAll={props.onUpdateAll}
      onReinstallAll={props.onReinstallAll}
      onPruneUnused={props.onPruneUnused}
      setCreateOpen={props.setCreateOpen}
    />
  );
}
