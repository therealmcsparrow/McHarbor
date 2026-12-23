// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import type { SwitchJob } from '../hooks/useEncryption';
import { SwitchJobCard } from './SwitchJobCard';

const done: SwitchJob = {
  id: 'j1',
  status: 'done',
  withBackup: true,
  backupId: 'exp-1',
  startedAt: '2026-12-18T09:00:00Z',
  finishedAt: '2026-12-18T09:05:00Z',
};

function renderCard(job: SwitchJob, pendingSwitch = false) {
  return render(
    <TooltipProvider>
      <SwitchJobCard job={job} pendingSwitch={pendingSwitch} />
    </TooltipProvider>,
  );
}

describe('SwitchJobCard', () => {
  it('says what a switch cut off by a restart left behind', () => {
    const cut: SwitchJob = { id: 'j1', status: 'interrupted', withBackup: true, startedAt: '2026-12-18T09:00:00Z' };
    const { unmount } = renderCard(cut, true);
    expect(screen.getByText(/Nothing was switched/)).toBeInTheDocument();
    unmount();
    renderCard({ ...cut, backupId: 'exp-1' });
    expect(screen.getByText(/exp-1/)).toHaveTextContent('Copy it off this host yourself');
  });

  it('lists where the pre-switch backup was copied and keeps a failed copy behind StatusError', async () => {
    renderCard({
      ...done,
      copies: [
        { locationId: 'loc-nas', name: 'Office NAS', ok: true },
        { locationId: 'loc-s3', name: 'Offsite bucket', ok: false, error: 'dial tcp 10.0.0.9:443: connection refused' },
      ],
    });
    const list = screen.getByRole('list', { name: 'Where the pre-switch backup was copied' });
    expect(within(list).getByText('Copied to Office NAS')).toBeInTheDocument();
    expect(within(list).getByText('Copy to Offsite bucket failed')).toBeInTheDocument();
    expect(screen.queryByText(/connection refused/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'View the error' }));
    expect(await screen.findByText('dial tcp 10.0.0.9:443: connection refused')).toBeInTheDocument();
    expect(screen.getByText(/The key ring is active/)).toBeInTheDocument();
  });

  it('says the ring is active while the backup is still being copied off the host', () => {
    renderCard({ ...done, status: 'copying', finishedAt: undefined });
    expect(screen.getByRole('status')).toHaveTextContent(
      'The key ring is active. Copying the backup exp-1 to its storage locations.',
    );
    expect(screen.queryByText(/The switch failed/)).not.toBeInTheDocument();
  });

  it('says when the backup stayed on this host', () => {
    renderCard({ ...done, keptLocal: true });
    expect(screen.getByText(/stays on this host only/)).toBeInTheDocument();
    expect(screen.queryByRole('list', { name: 'Where the pre-switch backup was copied' })).not.toBeInTheDocument();
  });

  it('shows nothing about copies for a switch without a backup', () => {
    renderCard({ ...done, withBackup: false, backupId: undefined });
    expect(screen.queryByText(/stays on this host only/)).not.toBeInTheDocument();
    expect(screen.queryByRole('list')).not.toBeInTheDocument();
  });
});
