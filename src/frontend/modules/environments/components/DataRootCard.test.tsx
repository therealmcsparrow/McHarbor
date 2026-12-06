// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { PERM } from '@core/auth/permissionKeys';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { DataRootCard } from './DataRootCard';

const state = {
  dataRoot: '',
  graceHours: 24,
  suggestedRoot: '',
  suggestedPlatform: '',
  appliedRoot: '',
  appliedAt: '',
  lastErrorCode: '',
  environmentId: 'env-1',
  supported: true,
  reason: '',
  moveRunning: false,
};

const okResult = {
  resolved: '/srv/data',
  ok: true,
  errors: [],
  warnings: [],
  fsType: 'ext4',
  freeBytes: 2 * 1024 ** 3,
  installKind: 'native',
};

const saves = vi.fn();
const validations = vi.fn();

function serve(opts: { state?: Partial<typeof state>; validate?: object; saveStatus?: number } = {}) {
  server.use(
    http.get('*/api/data-root/env-1/moves', () => HttpResponse.json({ success: true, data: [] })),
    http.get('*/api/data-root/env-1', () => HttpResponse.json({ success: true, data: { ...state, ...opts.state } })),
    http.post('*/api/data-root/env-1/validate', async ({ request }) => {
      validations(await request.json());
      return HttpResponse.json({ success: true, data: opts.validate ?? okResult });
    }),
    http.put('*/api/data-root/env-1', async ({ request }) => {
      saves(await request.json());
      if (opts.saveStatus && opts.saveStatus >= 400) {
        return HttpResponse.json(
          {
            success: false,
            error: 'The agent refused: /srv/data is not a folder',
            code: 'data_root_not_directory',
          },
          { status: opts.saveStatus },
        );
      }
      return HttpResponse.json({
        success: true,
        data: { ...state, ...opts.state, dataRoot: '/srv/data' },
      });
    }),
  );
}

async function typeRoot(value: string) {
  const input = await screen.findByRole('textbox', { name: 'Data root' });
  await userEvent.clear(input);
  await userEvent.type(input, value);
}

beforeEach(() => {
  saves.mockReset();
  validations.mockReset();
  grantPermissions([PERM.ENVIRONMENTS_VIEW, PERM.ENVIRONMENTS_MANAGE]);
});

describe('DataRootCard', () => {
  it('keeps Save disabled until the typed path has been checked', async () => {
    serve();
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await typeRoot('/srv/data');
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    await userEvent.click(screen.getByRole('button', { name: 'Check path' }));
    expect(await screen.findByText('All checks passed.')).toBeInTheDocument();
    expect(screen.getByText('Resolves to /srv/data')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled());
    expect(validations).toHaveBeenCalledWith({ dataRoot: '/srv/data' });
  });

  it('saves the checked root with the grace hours', async () => {
    serve();
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await typeRoot('/srv/data');
    await userEvent.click(screen.getByRole('button', { name: 'Check path' }));
    await userEvent.click(await screen.findByRole('button', { name: 'Save' }));
    await waitFor(() => expect(saves).toHaveBeenCalledWith({ dataRoot: '/srv/data', graceHours: 24 }));
  });

  it('asks for a fresh check when the path changes after a check', async () => {
    serve();
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await typeRoot('/srv/data');
    await userEvent.click(screen.getByRole('button', { name: 'Check path' }));
    await screen.findByText('All checks passed.');
    await userEvent.type(screen.getByRole('textbox', { name: 'Data root' }), '2');
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    expect(screen.queryByText('All checks passed.')).toBeNull();
  });

  it('lists each failing check with its remediation and blocks Save', async () => {
    serve({
      validate: {
        ...okResult,
        ok: false,
        errors: [{ code: 'missing', detail: '/srv/data' }, { code: 'not_mounted_in_agent' }],
      },
    });
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await typeRoot('/srv/data');
    await userEvent.click(screen.getByRole('button', { name: 'Check path' }));
    expect(await screen.findByText('The folder does not exist')).toBeInTheDocument();
    expect(
      screen.getByText('Create it on the host first. McHarbor never creates the root itself.'),
    ).toBeInTheDocument();
    expect(screen.getByText('Not mounted in the agent container')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });

  it('makes the admin acknowledge ownership warnings before Save opens', async () => {
    serve({
      validate: { ...okResult, warnings: [{ code: 'world_writable', detail: '/srv/data' }] },
    });
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await typeRoot('/srv/data');
    await userEvent.click(screen.getByRole('button', { name: 'Check path' }));
    expect(await screen.findByText('Writable by every user')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    await userEvent.click(screen.getByRole('checkbox', { name: /I understand these warnings/ }));
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled();
  });

  it('tells a Synology admin not to chmod the folder', async () => {
    serve({
      state: { suggestedPlatform: 'synology' },
      validate: { ...okResult, warnings: [{ code: 'not_root_owned' }] },
    });
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await typeRoot('/volume1/docker');
    await userEvent.click(screen.getByRole('button', { name: 'Check path' }));
    expect(await screen.findByText(/do not chmod or chown the folder/)).toBeInTheDocument();
  });

  it('fills the suggestion into the field without saving it', async () => {
    serve({ state: { suggestedRoot: '/mnt/user/appdata', suggestedPlatform: 'unraid' } });
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    expect(await screen.findByText('Suggested for unraid: /mnt/user/appdata')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Use suggestion' }));
    expect(screen.getByRole('textbox', { name: 'Data root' })).toHaveValue('/mnt/user/appdata');
    expect(saves).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });

  it('renders Save disabled and names environments.manage for a user with only an environment-scoped grant', async () => {
    grantPermissions([PERM.ENVIRONMENTS_VIEW], { 'env-1': [PERM.ENVIRONMENTS_MANAGE] });
    serve({ state: { dataRoot: '/srv/data' } });
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    const save = await screen.findByRole('button', { name: 'Save' });
    expect(save).toBeDisabled();
    await userEvent.hover(save.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the environments.manage permission')).not.toHaveLength(0);
    expect(screen.getByRole('textbox', { name: 'Data root' })).toBeDisabled();
  });

  it('shows the field disabled with the reason for a TCP, TLS or SSH environment', async () => {
    serve();
    renderWithProviders(<DataRootCard envId="env-1" connectionType="ssh" />);
    expect(await screen.findByRole('textbox', { name: 'Data root' })).toBeDisabled();
    expect(screen.getByText(/TCP, TLS and SSH connections cannot check a folder/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });

  it('keeps the typed values and shows the server message when saving is refused', async () => {
    serve({ saveStatus: 422 });
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await typeRoot('/srv/data');
    await userEvent.click(screen.getByRole('button', { name: 'Check path' }));
    await userEvent.click(await screen.findByRole('button', { name: 'Save' }));
    await waitFor(() => expect(saves).toHaveBeenCalledTimes(1));
    expect(screen.getByRole('textbox', { name: 'Data root' })).toHaveValue('/srv/data');
    expect(await screen.findByText('The agent refused: /srv/data is not a folder')).toBeInTheDocument();
  });

  it('sends one save request on a double click', async () => {
    let release: (() => void) | undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    serve();
    server.use(
      http.put('*/api/data-root/env-1', async ({ request }) => {
        saves(await request.json());
        await held;
        return HttpResponse.json({ success: true, data: { ...state, dataRoot: '/srv/data' } });
      }),
    );
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await typeRoot('/srv/data');
    await userEvent.click(screen.getByRole('button', { name: 'Check path' }));
    const save = await screen.findByRole('button', { name: 'Save' });
    await userEvent.dblClick(save);
    release?.();
    await waitFor(() => expect(saves).toHaveBeenCalledTimes(1));
  });

  it('shows the applied state and clears the root with an empty path', async () => {
    serve({ state: { dataRoot: '/srv/data', appliedRoot: '/srv/data' } });
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    expect(await screen.findByText('Applied on the host')).toBeInTheDocument();
    await userEvent.clear(screen.getByRole('textbox', { name: 'Data root' }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(saves).toHaveBeenCalledWith({ dataRoot: '', graceHours: 24 }));
  });

  it('sends acknowledgeWarnings once the admin has accepted the warnings', async () => {
    serve({
      validate: { ...okResult, warnings: [{ code: 'world_writable', detail: '/srv/data' }] },
    });
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await typeRoot('/srv/data');
    await userEvent.click(screen.getByRole('button', { name: 'Check path' }));
    await userEvent.click(await screen.findByRole('checkbox', { name: /I understand these warnings/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(saves).toHaveBeenCalledWith({
        dataRoot: '/srv/data',
        graceHours: 24,
        acknowledgeWarnings: true,
      }),
    );
  });

  it('shows the 409 message and asks for the warnings again when the server found some the check did not', async () => {
    serve();
    server.use(
      http.put('*/api/data-root/env-1', async ({ request }) => {
        saves(await request.json());
        return HttpResponse.json(
          {
            success: false,
            error: 'Acknowledge the warnings first',
            code: 'err.data_root.warnings_not_acknowledged',
          },
          { status: 409 },
        );
      }),
    );
    server.use(
      http.post('*/api/data-root/env-1/validate', async ({ request }) => {
        validations(await request.json());
        const warned = validations.mock.calls.length > 1;
        return HttpResponse.json({
          success: true,
          data: { ...okResult, warnings: warned ? [{ code: 'world_writable' }] : [] },
        });
      }),
    );
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    await typeRoot('/srv/data');
    await userEvent.click(screen.getByRole('button', { name: 'Check path' }));
    await userEvent.click(await screen.findByRole('button', { name: 'Save' }));
    await waitFor(() => expect(saves).toHaveBeenCalledTimes(1));
    expect(await screen.findAllByText('Acknowledge the warnings first')).not.toHaveLength(0);
    await waitFor(() => expect(validations).toHaveBeenCalledTimes(2));
    expect(await screen.findByRole('checkbox', { name: /I understand these warnings/ })).not.toBeChecked();
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });

  it('locks the card and says why while a move is running', async () => {
    serve({ state: { moveRunning: true, dataRoot: '/srv/data' } });
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    expect(await screen.findByText(/A data move is running/)).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Data root' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });

  it('explains an offline agent from the reason the server reports', async () => {
    serve({ state: { supported: false, reason: 'agent_offline' } });
    renderWithProviders(<DataRootCard envId="env-1" connectionType="agent" />);
    expect(await screen.findByText(/is offline/)).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Data root' })).toBeDisabled();
  });
});
