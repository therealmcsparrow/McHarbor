// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { GitSourceTab } from './GitSourceTab';
import { outcomeOf, sourceOrNull, type StackGitSource } from '../../hooks/useStackGitSource';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const linked: StackGitSource = {
  stackId: 'st1',
  stackName: 'web',
  repoId: 'repo-1',
  branch: 'main',
  composePath: 'deploy/compose.yml',
  envPath: '',
  writeback: 'branch',
  lastCommit: '1111111111111111111111111111111111111111',
  updatedAt: '2026-12-02T17:04:00Z',
  redeployOnPush: false,
  watchPaths: [],
  allowedSecrets: [],
};

const conflict = {
  branch: 'main',
  path: 'deploy/compose.yml',
  recordedCommit: linked.lastCommit,
  remoteCommit: '2222222222222222222222222222222222222222',
  remote: 'image: nginx:3\n',
  local: 'image: nginx:2\n',
  diff: '-image: nginx:3\n+image: nginx:2\n',
};

describe('GitSourceTab', () => {
  const saves = vi.fn();
  const writebacks = vi.fn();

  beforeEach(() => {
    saves.mockReset();
    writebacks.mockReset();
    server.use(
      http.get('*/api/git', () =>
        HttpResponse.json({ success: true, data: { items: [{ id: 'repo-1', name: 'infra' }], total: 1 } }),
      ),
      http.get('*/api/gitops/stacks/web/source', () => HttpResponse.json({ success: true, data: linked })),
      http.put('*/api/gitops/stacks/web/source', async ({ request }) => {
        saves(await request.json());
        return HttpResponse.json({ success: true, data: linked });
      }),
    );
  });

  it('renders Save disabled, naming gitops.manage, and sends nothing when denied', async () => {
    grantPermissions(['gitops.view']);
    const user = userEvent.setup();
    renderWithProviders(<GitSourceTab stackName="web" />);
    const save = await screen.findByRole('button', { name: 'Save Git source' });
    expect(save).toBeDisabled();
    await user.click(save);
    await user.hover(save.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the gitops.manage permission')).not.toHaveLength(0);
    expect(saves).not.toHaveBeenCalled();
    expect(screen.queryByRole('button', { name: 'Commit current files' })).toBeNull();
  });

  it('saves the edited source as one request on a double click, with the response held open', async () => {
    grantPermissions(['gitops.view', 'gitops.manage']);
    let release: () => void = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.put('*/api/gitops/stacks/web/source', async ({ request }) => {
        saves(await request.json());
        await held;
        return HttpResponse.json({ success: true, data: linked });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<GitSourceTab stackName="web" />);
    const branch = await screen.findByLabelText('Branch');
    await waitFor(() => expect(branch).toHaveValue('main'));
    await user.clear(branch);
    await user.type(branch, 'release');
    await user.dblClick(screen.getByRole('button', { name: 'Save Git source' }));
    await waitFor(() => expect(saves).toHaveBeenCalled());
    expect(saves).toHaveBeenCalledTimes(1);
    expect(saves).toHaveBeenCalledWith({
      repoId: 'repo-1',
      branch: 'release',
      composePath: 'deploy/compose.yml',
      envPath: '',
      writeback: 'branch',
      redeployOnPush: false,
      watchPaths: [],
    });
    release();
  });

  it('keeps Redeploy on push locked, naming both keys, without stacks.manage', async () => {
    grantPermissions(['gitops.view', 'gitops.manage']);
    renderWithProviders(<GitSourceTab stackName="web" />);
    const toggle = await screen.findByRole('switch', { name: 'Redeploy on push' });
    expect(toggle).toBeDisabled();
    expect(
      screen.getByText('Changing this needs the stacks.manage and gitops.manage permissions.'),
    ).toBeInTheDocument();
    await userEvent.setup().click(toggle);
    expect(toggle).toHaveAttribute('aria-checked', 'false');
  });

  it('shows the last push redeploy, with a failure kept behind its error icon', async () => {
    grantPermissions(['gitops.view', 'gitops.manage']);
    const failure = 'the new files were saved but not deployed: service "web" failed';
    server.use(
      http.get('*/api/gitops/stacks/web/source', () =>
        HttpResponse.json({
          success: true,
          data: {
            ...linked,
            redeployOnPush: true,
            lastPush: {
              status: 'failed',
              message: failure,
              commit: '2'.repeat(40),
              finishedAt: '2026-12-18T10:00:00Z',
            },
          },
        }),
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<GitSourceTab stackName="web" />);
    expect(await screen.findByText('Last push redeploy')).toBeInTheDocument();
    expect(screen.getByText('Failed')).toBeInTheDocument();
    expect(screen.getByText('22222222')).toBeInTheDocument();
    expect(screen.queryByText(failure)).toBeNull();
    await user.click(screen.getByRole('button', { name: 'View the error' }));
    expect(within(await screen.findByRole('dialog')).getByText(failure)).toBeInTheDocument();
  });

  it('saves Redeploy on push with the extra watched paths once both keys are held', async () => {
    grantPermissions(['gitops.view', 'gitops.manage', 'stacks.manage']);
    const user = userEvent.setup();
    renderWithProviders(<GitSourceTab stackName="web" />);
    const toggle = await screen.findByRole('switch', { name: 'Redeploy on push' });
    await waitFor(() => expect(toggle).toBeEnabled());
    expect(screen.queryByLabelText('Also watch')).toBeNull();
    await user.click(toggle);
    await user.type(await screen.findByLabelText('Also watch'), 'shared/**{Enter}*.conf');
    await user.click(screen.getByRole('button', { name: 'Save Git source' }));
    await waitFor(() => expect(saves).toHaveBeenCalledTimes(1));
    expect(saves).toHaveBeenCalledWith(
      expect.objectContaining({ redeployOnPush: true, watchPaths: ['shared/**', '*.conf'] }),
    );
  });

  it('shows a refused writeback as a diff, never retries on its own, and commits on top only when asked', async () => {
    grantPermissions(['gitops.view', 'gitops.manage']);
    server.use(
      http.post('*/api/gitops/stacks/web/writeback', async ({ request }) => {
        const body = (await request.json()) as { message: string; onTopOf?: string };
        writebacks(body);
        if (!body.onTopOf) {
          return HttpResponse.json(
            { success: false, code: 'err.gitops.writeback.conflict', error: 'branch moved', data: conflict },
            { status: 409 },
          );
        }
        return HttpResponse.json({
          success: true,
          data: { mode: 'branch', branch: 'main', commit: '3333333333', unchanged: false, withheld: [] },
        });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<GitSourceTab stackName="web" />);
    await user.type(await screen.findByLabelText('Commit message'), 'Bump nginx');
    await user.click(screen.getByRole('button', { name: 'Commit current files' }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('The branch moved on the remote')).toBeInTheDocument();
    expect(within(dialog).getByText('-image: nginx:3')).toBeInTheDocument();
    expect(within(dialog).getByText('+image: nginx:2')).toBeInTheDocument();
    expect(writebacks).toHaveBeenCalledTimes(1);
    expect(writebacks).toHaveBeenCalledWith({ message: 'Bump nginx' });

    await user.click(within(dialog).getByRole('button', { name: 'Commit on top of the remote' }));
    await waitFor(() => expect(writebacks).toHaveBeenCalledTimes(2));
    expect(writebacks).toHaveBeenLastCalledWith({ message: 'Bump nginx', onTopOf: conflict.remoteCommit });
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });
});

describe('writeback envelopes', () => {
  it('reads a conflict as data and an unlinked stack as null', () => {
    expect(outcomeOf({ success: false, code: 'err.gitops.writeback.conflict', data: conflict })).toEqual({
      kind: 'conflict',
      conflict,
    });
    expect(sourceOrNull({ success: false, code: 'err.gitops.writeback.not_linked' })).toBeNull();
  });

  it('still throws every other failure', () => {
    expect(() => outcomeOf({ success: false, code: 'err.gitops.writeback.failed', error: 'push failed' })).toThrow();
    expect(() => sourceOrNull({ success: false, code: 'err.gitops.writeback.failed' })).toThrow();
  });
});
