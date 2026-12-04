// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { StackGitBackupCard } from './StackGitBackupCard';
import { StackGitRunsDialog } from './StackGitRunsDialog';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const plan = {
  id: 'p1',
  name: 'nightly',
  repoId: 'r1',
  branch: 'main',
  pathPrefix: '',
  cron: '',
  enabled: true,
};

const FAILURE = 'pushing the backup branch: the remote refused a non-fast-forward update to refs/heads/main';

let runRequests: number;

beforeEach(() => {
  runRequests = 0;
  server.use(
    http.get('*/api/gitops/stack-backups/p1/runs', () => {
      runRequests++;
      return HttpResponse.json({
        success: true,
        data: [
          {
            id: 'r2',
            planId: 'p1',
            trigger: 'scheduled',
            status: 'failed',
            changed: false,
            stacks: 4,
            error: FAILURE,
            startedAt: '2026-12-03T03:00:00Z',
          },
          {
            id: 'r1',
            planId: 'p1',
            trigger: 'manual',
            status: 'success',
            commit: 'abcdef0123456789',
            changed: true,
            stacks: 4,
            startedAt: '2026-12-02T03:00:00Z',
          },
        ],
      });
    }),
    http.get('*/api/gitops/stack-backups', () => HttpResponse.json({ success: true, data: [plan] })),
  );
});

describe('StackGitRunsDialog', () => {
  it('lists every run with its trigger and result, and keeps a failure behind StatusError', async () => {
    grantPermissions(['backups.view']);
    const user = userEvent.setup();
    renderWithProviders(<StackGitRunsDialog plan={plan} onOpenChange={vi.fn()} />);
    expect(await screen.findByText('Run history of nightly')).toBeInTheDocument();
    expect(await screen.findByText('Scheduled')).toBeInTheDocument();
    expect(screen.getByText('Manual')).toBeInTheDocument();
    expect(screen.getByText('Failed')).toBeInTheDocument();
    expect(screen.getByText('Committed')).toBeInTheDocument();
    expect(screen.getByText('abcdef01')).toBeInTheDocument();
    expect(screen.queryByText(FAILURE)).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'View the error' }));
    expect(await screen.findByText(FAILURE)).toBeInTheDocument();
  });

  it('asks for nothing while closed', () => {
    grantPermissions(['backups.view']);
    renderWithProviders(<StackGitRunsDialog plan={null} onOpenChange={vi.fn()} />);
    expect(runRequests).toBe(0);
  });
});

describe('StackGitBackupCard run history', () => {
  it('opens the history from the plan row', async () => {
    grantPermissions(['backups.view']);
    const user = userEvent.setup();
    renderWithProviders(<StackGitBackupCard />);
    await user.click(await screen.findByRole('button', { name: 'Run history' }));
    expect(await screen.findByText('Run history of nightly')).toBeInTheDocument();
    expect(runRequests).toBe(1);
  });

  it('renders the history control disabled, naming backups.view, when the permission is missing', async () => {
    grantPermissions([]);
    const user = userEvent.setup();
    renderWithProviders(<StackGitBackupCard />);
    const button = await screen.findByRole('button', { name: 'Run history' });
    expect(button).toBeDisabled();
    await user.click(button);
    expect(runRequests).toBe(0);
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the backups.view permission')).not.toHaveLength(0);
  });
});
