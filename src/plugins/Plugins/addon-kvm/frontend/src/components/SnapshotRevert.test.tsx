// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import type { Snapshot, VM } from '../types';
import { RevertDialog } from './RevertSnapshotDialog';
import { SnapshotTree } from './SnapshotTree';

vi.mock('@resources/hooks/usePermissionGate', () => ({
  usePermissionGate: () => ({ allowed: true, denied: false, reason: '' }),
}));

const snapshot = (id: string, over: Partial<Snapshot> = {}) =>
  ({
    id,
    name: id,
    createdAt: '2026-12-23T10:00:00Z',
    mechanism: 'dir',
    consistency: 'crash',
    childCount: 0,
    chainDepth: 1,
    ...over,
  }) as Snapshot;
const vm = { id: 'vm-1', name: 'web', hostAvailable: true, state: 'stopped', currentSnapshotId: 'first' } as VM;

describe('going back to a snapshot', () => {
  it('is offered for the first snapshot, although the guest still builds on it', async () => {
    const onRevert = vi.fn();
    const first = snapshot('first');
    render(
      <TooltipProvider>
        <SnapshotTree vm={vm} snapshots={[first]} onRevert={onRevert} onDelete={vi.fn()} />
      </TooltipProvider>,
    );
    await userEvent.click(screen.getByRole('button', { name: /revert/i }));
    expect(onRevert).toHaveBeenCalledWith(first);
  });

  const dialog = (mechanism: string, withMemory = false) => {
    const first = snapshot('first', { mechanism, withMemory });
    const later = snapshot('later', { mechanism, createdAt: '2026-12-23T11:00:00Z' });
    render(
      <TooltipProvider>
        <RevertDialog
          vm={vm}
          snapshot={first}
          snapshots={[first, later]}
          pending={false}
          restartAfter={false}
          onRestartAfterChange={vi.fn()}
          onClose={vi.fn()}
          onConfirm={vi.fn()}
        />
      </TooltipProvider>,
    );
  };

  it('names the newer snapshots ZFS will remove', () => {
    dialog('zfs');
    expect(screen.getByText(/later/)).toBeInTheDocument();
  });

  it('offers to continue a stopped guest only when the snapshot holds its memory', () => {
    dialog('dir', true);
    expect(screen.getByRole('switch')).toBeInTheDocument();
    expect(screen.getByText('Continue where the machine was')).toBeInTheDocument();
  });

  it('has nothing to restart for a stopped guest without memory', () => {
    dialog('dir');
    expect(screen.queryByRole('switch')).not.toBeInTheDocument();
  });

  it('does not warn on storage that keeps them', () => {
    dialog('dir');
    expect(screen.queryByText(/later/)).not.toBeInTheDocument();
  });
});
