// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { ConfigGitSourceCard } from './ConfigGitSourceCard';

const source = {
  repoId: 'r1',
  branch: 'main',
  path: 'mcharbor',
  mode: 'propose',
  prune: false,
  enabled: true,
  intervalMinutes: 15,
  ownerUserId: 'u1',
  ownerName: 'alice',
  lastStatus: 'failed',
  lastError: 'cloning branch main: authentication required',
  pendingCommit: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
  pendingFingerprint: 'fp-pending',
  pendingSummary: { create: 2, change: 1, delete: 0, unmanaged: 0, invalid: 0, readonly: 0, unchanged: 0, denied: 0 },
  updatedAt: '2026-12-03T14:00:00Z',
};

const planned = {
  commit: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
  plan: {
    fingerprint: 'fp-head',
    prune: false,
    kinds: ['Role'],
    summary: { create: 1, change: 0, delete: 0, unmanaged: 0, invalid: 0, readonly: 0, unchanged: 0, denied: 0 },
    skippedKinds: [],
    steps: [{ action: 'create', kind: 'Role', name: 'ops', allowed: true, permission: 'roles.manage' }],
  },
};

describe('ConfigGitSourceCard', () => {
  const planCalls = vi.fn();
  const applyCalls = vi.fn();

  beforeEach(() => {
    planCalls.mockReset();
    applyCalls.mockReset();
    server.use(
      http.get('*/api/config-sync/git-source', () => HttpResponse.json({ success: true, data: { source } })),
      http.get('*/api/git', () =>
        HttpResponse.json({ success: true, data: { items: [{ id: 'r1', name: 'infra' }], total: 1 } }),
      ),
      http.post('*/api/config-sync/git-source/plan', async ({ request }) => {
        planCalls(await request.json());
        return HttpResponse.json({ success: true, data: planned });
      }),
      http.post('*/api/config-sync/git-source/apply', async ({ request }) => {
        applyCalls(await request.json());
        return HttpResponse.json({
          success: true,
          data: {
            commit: planned.commit,
            result: { fingerprint: 'fp-head', applied: 1, skipped: 0, failed: 0, results: [] },
          },
        });
      }),
    );
  });

  it('shows the pending proposal and the last failure behind its error icon', async () => {
    grantPermissions(['config_sync.view']);
    renderWithProviders(<ConfigGitSourceCard />);
    expect(await screen.findByText(/Commit aaaaaaaaaaaa is waiting for review: 2 to create/)).toBeInTheDocument();
    expect(screen.getByText('Failed')).toBeInTheDocument();
    expect(screen.queryByText(/authentication required/)).not.toBeInTheDocument();
  });

  it('disables saving and applying for a viewer, naming config_sync.manage', async () => {
    grantPermissions(['config_sync.view']);
    renderWithProviders(<ConfigGitSourceCard />);
    const save = await screen.findByRole('button', { name: 'Save source' });
    expect(save).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Apply plan' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Remove source' })).toBeDisabled();
  });

  it('reviews the stored proposal by planning its own commit', async () => {
    grantPermissions(['config_sync.view', 'config_sync.manage']);
    const user = userEvent.setup();
    renderWithProviders(<ConfigGitSourceCard />);
    await user.click(await screen.findByRole('button', { name: 'Review proposal' }));
    await waitFor(() => expect(planCalls).toHaveBeenCalledWith({ commit: source.pendingCommit }));
  });

  it('applies exactly the planned commit with the plan fingerprint', async () => {
    grantPermissions(['config_sync.view', 'config_sync.manage']);
    const user = userEvent.setup();
    renderWithProviders(<ConfigGitSourceCard />);
    await user.click(await screen.findByRole('button', { name: 'Plan latest commit' }));
    await waitFor(() => expect(planCalls).toHaveBeenCalledWith({ commit: '' }));
    await user.click(await screen.findByRole('button', { name: 'Apply plan' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Apply' }));
    await waitFor(() =>
      expect(applyCalls).toHaveBeenCalledWith({
        commit: planned.commit,
        fingerprint: 'fp-head',
        acceptWidening: false,
      }),
    );
    expect(await screen.findByText('1 applied, 0 skipped, 0 failed')).toBeInTheDocument();
  });
});
