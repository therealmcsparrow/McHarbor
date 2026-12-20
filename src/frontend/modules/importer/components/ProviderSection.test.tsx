// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import type { ImportItem, ImportProvider } from '../hooks/useImports';
import { ProviderSection, type ProviderChoice } from './ProviderSection';

// The Select popover measures itself; jsdom has no ResizeObserver.
class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver;

// The provider below is a fixture: the review reads whatever the server lists, never a slug.
function provider(over: Partial<ImportProvider> = {}): ImportProvider {
  return {
    plugin: 'addon-fixture',
    labelKey: 'stackImport.label',
    labelNs: 'fixture',
    permission: 'fixture.stacks.manage',
    allowed: true,
    needsTarget: false,
    ...over,
  };
}

function item(stackType: 'swarm' | 'kubernetes', providers: ImportProvider[]): ImportItem {
  return {
    id: 'i1',
    kind: 'stack',
    name: 'shop',
    sourceRef: '1',
    targetEnvironmentId: 'env1',
    decision: 'approved',
    state: 'ready',
    findings: [],
    meta: { stackType, mounts: [], namespace: stackType === 'kubernetes' ? 'shop' : undefined },
    choices: { vault: [], mounts: {}, gitMode: 'plain' },
    providers,
    env: [],
    vaultAllowed: false,
    resultSecrets: [],
    hasPassword: false,
    gitOpsAvailable: false,
  };
}

function show(it: ImportItem, value: ProviderChoice, onChange = vi.fn()) {
  renderWithProviders(<ProviderSection item={it} value={value} onChange={onChange} disabled={false} />);
  return onChange;
}

describe('ProviderSection', () => {
  it('says why a stack cannot be imported when no plugin declares its type, and offers nothing', () => {
    grantPermissions('*');
    show(item('swarm', []), { provider: '', cluster: '', namespace: '' });
    expect(screen.getByText(/No installed plugin can take a Swarm stack/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Plugin' })).not.toBeInTheDocument();
  });

  it('offers a provider found through the registry and lets the operator choose it', async () => {
    grantPermissions('*');
    const user = userEvent.setup();
    const onChange = show(item('swarm', [provider()]), { provider: '', cluster: '', namespace: '' });
    await user.click(screen.getByRole('button', { name: 'Plugin' }));
    await user.click(await screen.findByRole('button', { name: /stackImport\.label/ }));
    expect(onChange).toHaveBeenCalledWith({ provider: 'addon-fixture', cluster: '', namespace: '' });
    expect(screen.getByText(/Nothing is deployed or applied/)).toBeInTheDocument();
  });

  it('names the missing plugin key when the caller may not import through the chosen provider', () => {
    grantPermissions('*');
    show(item('swarm', [provider({ allowed: false })]), { provider: 'addon-fixture', cluster: '', namespace: '' });
    expect(screen.getByText(/Your role lacks fixture\.stacks\.manage/)).toBeInTheDocument();
  });

  it('lists the clusters from the provider targets route at the item environment, with the namespace', async () => {
    grantPermissions('*');
    let seenEnv: string | null = null;
    server.use(
      http.get('*/api/fixture/clusters', ({ request }) => {
        seenEnv = new URL(request.url).searchParams.get('env');
        return HttpResponse.json({ success: true, data: [{ id: 'c1', name: 'lab' }] });
      }),
    );
    const user = userEvent.setup();
    const onChange = show(item('kubernetes', [provider({ needsTarget: true, targetsPath: '/api/fixture/clusters' })]), {
      provider: 'addon-fixture',
      cluster: '',
      namespace: 'shop',
    });
    expect(screen.getByText(/Portainer deployed it to shop/)).toBeInTheDocument();
    await waitFor(() => expect(seenEnv).toBe('env1'));
    await user.click(screen.getByRole('button', { name: 'Cluster' }));
    await user.click(await screen.findByRole('button', { name: 'lab' }));
    expect(onChange).toHaveBeenCalledWith({ provider: 'addon-fixture', cluster: 'c1', namespace: 'shop' });
  });
});
