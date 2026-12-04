// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useCreateRepo } from '@resources/hooks/useGitRepos';
import { HostKeyField } from './HostKeyField';
import { CreateRepoDialog } from './CreateRepoDialog';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

// The auth Select's popover measures itself; jsdom has no ResizeObserver.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

const URL = 'git@git.example.com:team/app.git';
const FINGERPRINT = 'SHA256:2bG0cYp8y5n0Zk3uVv8wQ1Jx9H7r6T5s4E3d2C1b0Aa';
const LINE = 'git.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFakeHostKeyForTheConfirmFlowTest0000000';

let fetches: string[];
let creates: unknown[];

beforeEach(() => {
  fetches = [];
  creates = [];
  server.use(
    http.post('*/api/git/fetch-host-key', async ({ request }) => {
      const body = (await request.json()) as { url: string };
      fetches.push(body.url);
      return HttpResponse.json({
        success: true,
        data: { url: body.url, keys: [{ algorithm: 'ssh-ed25519', fingerprint: FINGERPRINT, knownHostsLine: LINE }] },
      });
    }),
    http.post('*/api/git', async ({ request }) => {
      creates.push(await request.json());
      return HttpResponse.json({ success: true, data: { id: 'r1' } }, { status: 201 });
    }),
  );
});

function Dialog() {
  const createRepo = useCreateRepo((k) => k);
  return <CreateRepoDialog open onOpenChange={vi.fn()} createRepo={createRepo} />;
}

function Field({ onChange }: { onChange: (v: string) => void }) {
  const [value, setValue] = useState('');
  return (
    <HostKeyField
      repoUrl={URL}
      value={value}
      onChange={(v) => {
        setValue(v);
        onChange(v);
      }}
    />
  );
}

describe('HostKeyField confirm flow', () => {
  it('shows the fingerprint and pins nothing until the operator trusts it', async () => {
    grantPermissions(['git.manage']);
    const onChange = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<Field onChange={onChange} />);
    await user.click(screen.getByRole('button', { name: /Fetch host key/ }));
    expect(await screen.findByText(FINGERPRINT)).toBeInTheDocument();
    expect(fetches).toEqual([URL]);
    expect(onChange).not.toHaveBeenCalled();
    expect(creates).toHaveLength(0);
    await user.click(screen.getByRole('button', { name: 'Trust this key' }));
    expect(onChange).toHaveBeenCalledWith(LINE);
    expect(await screen.findByText('Pinned')).toBeInTheDocument();
    expect(creates).toHaveLength(0);
  });

  it('renders the fetch disabled, naming git.manage, when the permission is missing', async () => {
    grantPermissions([]);
    const user = userEvent.setup();
    renderWithProviders(<Field onChange={vi.fn()} />);
    const button = screen.getByRole('button', { name: /Fetch host key/ });
    expect(button).toBeDisabled();
    await user.click(button);
    expect(fetches).toHaveLength(0);
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the git.manage permission')).not.toHaveLength(0);
  });

  it('saves the SSH repository only after a host key is trusted, and sends the confirmed line', async () => {
    grantPermissions(['git.manage']);
    const user = userEvent.setup();
    renderWithProviders(<Dialog />);
    await user.type(screen.getByPlaceholderText('my-project'), 'app');
    await user.type(screen.getByPlaceholderText('https://github.com/user/repo.git'), URL);
    await user.click(screen.getByRole('button', { name: 'Authentication' }));
    await user.click(await screen.findByText('SSH key'));
    await user.type(screen.getByLabelText('Private key'), 'KEY');
    const add = screen.getByRole('button', { name: 'Add Repository' });
    expect(add).toBeDisabled();
    await user.click(screen.getByRole('button', { name: /Fetch host key/ }));
    await screen.findByText(FINGERPRINT);
    expect(add).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Trust this key' }));
    await waitFor(() => expect(add).toBeEnabled());
    await user.click(add);
    await waitFor(() => expect(creates).toHaveLength(1));
    expect(creates[0]).toMatchObject({ url: URL, authType: 'ssh_key', credentialRef: 'KEY', hostKeys: LINE });
  });
});

describe('CreateRepoDialog SSH sidecar secrets', () => {
  it('sends the key passphrase and API token with an SSH repository, and omits them when left empty', async () => {
    grantPermissions(['git.manage']);
    const user = userEvent.setup();
    renderWithProviders(<Dialog />);
    await user.type(screen.getByPlaceholderText('my-project'), 'app');
    await user.type(screen.getByPlaceholderText('https://github.com/user/repo.git'), URL);
    await user.click(screen.getByRole('button', { name: 'Authentication' }));
    await user.click(await screen.findByText('SSH key'));
    await user.type(screen.getByLabelText('Private key'), 'KEY');
    await user.click(screen.getByRole('button', { name: /Fetch host key/ }));
    await screen.findByText(FINGERPRINT);
    await user.click(screen.getByRole('button', { name: 'Trust this key' }));
    const passphrase = screen.getByLabelText('Key passphrase (optional)');
    const token = screen.getByLabelText('API token (optional)');
    expect(passphrase).toHaveAttribute('type', 'password');
    expect(token).toHaveAttribute('type', 'password');
    await user.type(passphrase, 'pass phrase');
    await user.type(token, 'forge-token');
    await user.click(screen.getByRole('button', { name: 'Add Repository' }));
    await waitFor(() => expect(creates).toHaveLength(1));
    expect(creates[0]).toMatchObject({ authType: 'ssh_key', sshPassphrase: 'pass phrase', apiToken: 'forge-token' });
  });

  it('leaves both out when they are empty', async () => {
    grantPermissions(['git.manage']);
    const user = userEvent.setup();
    renderWithProviders(<Dialog />);
    await user.type(screen.getByPlaceholderText('my-project'), 'app');
    await user.type(screen.getByPlaceholderText('https://github.com/user/repo.git'), URL);
    await user.click(screen.getByRole('button', { name: 'Authentication' }));
    await user.click(await screen.findByText('SSH key'));
    await user.type(screen.getByLabelText('Private key'), 'KEY');
    await user.click(screen.getByRole('button', { name: /Fetch host key/ }));
    await screen.findByText(FINGERPRINT);
    await user.click(screen.getByRole('button', { name: 'Trust this key' }));
    await user.click(screen.getByRole('button', { name: 'Add Repository' }));
    await waitFor(() => expect(creates).toHaveLength(1));
    expect(creates[0]).not.toHaveProperty('apiToken');
    expect(creates[0]).not.toHaveProperty('sshPassphrase');
  });
});
