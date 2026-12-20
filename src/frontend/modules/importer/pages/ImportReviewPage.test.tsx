// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { MemoryRouter, Route, Routes } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import ImportReviewPage from './ImportReviewPage';

const failure = 'stack web: the env import refused line 3: invalid_key';

function item(over: Record<string, unknown>) {
  return {
    id: 'i1',
    kind: 'stack',
    name: 'web',
    sourceRef: 'web',
    targetEnvironmentId: 'env1',
    decision: 'approved',
    state: 'ready',
    findings: [],
    meta: { stackType: 'compose', mounts: [] },
    choices: { vault: [], mounts: {}, gitMode: 'plain' },
    env: [],
    vaultAllowed: true,
    resultSecrets: [],
    hasPassword: false,
    ...over,
  };
}

const session = {
  id: 's1',
  sourceKind: 'dockge',
  sourceLabel: 'dockge',
  version: '1.4.2',
  warnings: [],
  toolRunning: false,
  endpoints: [],
  status: 'staged',
  expiresAt: '',
  createdAt: '',
  itemCount: 3,
  items: [
    item({}),
    item({
      id: 'i2',
      name: 'db',
      state: 'failed',
      lastError: 'err.importer.env_import_failed',
      lastErrorMessage: failure,
    }),
    item({
      id: 'i3',
      name: 'swarmy',
      decision: 'skipped',
      state: 'skipped',
      meta: { stackType: 'swarm', skipReason: 'stack_type_not_supported', mounts: [] },
    }),
    item({
      id: 'i4',
      name: 'kube',
      decision: 'applied',
      state: 'applied',
      resultStack: 'draft-1',
      meta: { stackType: 'kubernetes', mounts: [] },
      choices: { vault: [], mounts: {}, gitMode: 'plain', provider: 'addon-fixture', cluster: 'c1', namespace: 'shop' },
      providers: [
        {
          plugin: 'addon-fixture',
          labelKey: 'stackImport.label',
          labelNs: 'fixture',
          permission: 'fixture.stacks.manage',
          allowed: true,
          needsTarget: true,
        },
      ],
    }),
  ],
};

const applied = vi.fn();
const urls = vi.fn();

function mount(entry = '/stacks/import/s1') {
  renderWithProviders(
    <MemoryRouter initialEntries={[entry]}>
      <Routes>
        <Route path="/stacks/import/:id" element={<ImportReviewPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe('ImportReviewPage', () => {
  beforeEach(() => {
    applied.mockReset();
    urls.mockReset();
    server.use(
      http.get('*/api/imports/s1', ({ request }) => {
        urls(request.url);
        return HttpResponse.json({ success: true, data: session });
      }),
      http.get('*/api/environments', () =>
        HttpResponse.json({ success: true, data: [{ id: 'env1', name: 'homelab' }] }),
      ),
      http.post('*/api/imports/s1/apply', async ({ request }) => {
        urls(request.url);
        applied(await request.json());
        return HttpResponse.json({ success: true, data: { results: [] } });
      }),
    );
  });

  it('disables apply and the review toggles, naming imports.manage, when the key is missing', async () => {
    grantPermissions([]);
    const user = userEvent.setup();
    mount();
    const apply = await screen.findByRole('button', { name: 'Import approved items' });
    expect(apply).toBeDisabled();
    expect(screen.getByRole('checkbox', { name: 'Import web' })).toBeDisabled();
    await user.click(apply);
    expect(applied).not.toHaveBeenCalled();
    await user.hover(apply.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the imports.manage permission')).not.toHaveLength(0);
  });

  it('applies the approved items with the key, and shows a failed row with the server message intact', async () => {
    grantPermissions(['imports.manage']);
    const user = userEvent.setup();
    mount();
    await user.click(await screen.findByRole('button', { name: 'View the error' }));
    expect(await screen.findByText(failure)).toBeInTheDocument();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByText(failure)).not.toBeInTheDocument());
    expect(screen.getByText(/Swarm stacks are listed but not imported/)).toBeInTheDocument();
    expect(screen.getByRole('checkbox', { name: 'Import swarmy' })).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Import approved items' }));
    await waitFor(() => expect(applied).toHaveBeenCalledTimes(1));
    expect(applied).toHaveBeenCalledWith({ items: [] });
  });

  it('shows a Swarm or Kubernetes stack as recorded in its plugin, with no host deploy', async () => {
    grantPermissions(['imports.manage', 'stacks.manage']);
    mount();
    expect(await screen.findByText(/Recorded in stackImport\.label, not deployed/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Deploy draft-1/ })).not.toBeInTheDocument();
  });

  it('names the environment the session is pinned to on every session call', async () => {
    grantPermissions(['imports.manage']);
    const user = userEvent.setup();
    mount('/stacks/import/s1?env=env1');
    await user.click(await screen.findByRole('button', { name: 'Import approved items' }));
    await waitFor(() => expect(applied).toHaveBeenCalledTimes(1));
    const seen = urls.mock.calls.map(([u]) => new URL(u as string).searchParams.get('env'));
    expect(seen.length).toBeGreaterThanOrEqual(2);
    expect(seen.every((env) => env === 'env1')).toBe(true);
  });
});
