// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import type { StatusPageItemInput } from '../hooks/useStatusPages';
import { StatusItemRow } from './StatusItemRow';

// The Select popover's scroll area measures itself; jsdom has no ResizeObserver.
class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver;

/** The dropdown's rows are plain buttons, named by their label. */
const choice = (name: string) => screen.findByRole('button', { name });

const envs = [
  { value: 'env-1', label: 'Alpha' },
  { value: 'env-2', label: 'Beta' },
];

function Harness({ start, seen }: { start: StatusPageItemInput; seen: StatusPageItemInput[] }) {
  const [item, setItem] = useState(start);
  return (
    <StatusItemRow
      item={item}
      environments={envs}
      onChange={(next) => {
        seen.push(next);
        setItem(next);
      }}
      onRemove={() => undefined}
    />
  );
}

function serve(hits: string[]) {
  server.use(
    http.get('*/api/containers', () => {
      hits.push('containers');
      return HttpResponse.json({ success: true, data: [{ Id: 'c1', Names: ['/web-1'] }] });
    }),
    http.get('*/api/stacks', () => {
      hits.push('stacks');
      return HttpResponse.json({
        success: true,
        data: [{ id: 's1', name: 'shop-stack', status: 'running', services: [] }],
      });
    }),
    // env-1 offers the kind, env-2 has no such plugin data, env-3 declares it without the caller's key.
    http.get('*/api/status-pages/sources', ({ request }) => {
      const env = new URL(request.url).searchParams.get('env');
      const kind = { kind: 'thing', labelKey: 'missing.label', labelNs: 'nowhere', allowed: env !== 'env-3' };
      return HttpResponse.json({ success: true, data: env === 'env-2' ? [] : [kind] });
    }),
    http.get('*/api/status-pages/sources/thing/subjects', () => {
      hits.push('thing');
      return HttpResponse.json({ success: true, data: [{ id: 'guest-9', name: 'Guest nine' }] });
    }),
  );
}

describe('StatusItemRow', () => {
  it('lists only what matches the kind, and fetches only that list', async () => {
    const hits: string[] = [];
    serve(hits);
    const user = userEvent.setup();
    renderWithProviders(
      <Harness start={{ kind: 'container', environmentId: 'env-1', ref: '', displayName: '' }} seen={[]} />,
    );
    await user.click(screen.getByRole('button', { name: 'Service' }));
    expect(await choice('web-1')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'shop-stack' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Enter manually' })).toBeInTheDocument();
    expect(hits).toEqual(['containers']);
  });

  it('offers a plugin kind and its services, labelled by the kind when the plugin text is not loaded', async () => {
    const hits: string[] = [];
    serve(hits);
    const user = userEvent.setup();
    renderWithProviders(
      <Harness start={{ kind: 'thing', environmentId: 'env-1', ref: '', displayName: '' }} seen={[]} />,
    );
    await user.click(screen.getByRole('button', { name: 'Service' }));
    expect(await choice('Guest nine')).toBeInTheDocument();
    expect(hits).toEqual(['thing']);
    await user.keyboard('{Escape}');
    await user.click(screen.getByRole('button', { name: 'Kind' }));
    expect(await choice('thing')).toBeInTheDocument();
  });

  it('pre-fills the public name from the chosen service and clears the reference when the kind changes', async () => {
    serve([]);
    const seen: StatusPageItemInput[] = [];
    const user = userEvent.setup();
    renderWithProviders(
      <Harness start={{ kind: 'container', environmentId: 'env-1', ref: '', displayName: '' }} seen={seen} />,
    );
    await user.click(screen.getByRole('button', { name: 'Service' }));
    await user.click(await choice('web-1'));
    expect(seen.at(-1)).toMatchObject({ ref: 'web-1', displayName: 'web-1' });
    await user.click(screen.getByRole('button', { name: 'Kind' }));
    await user.click(await choice('Stack'));
    expect(seen.at(-1)).toMatchObject({ kind: 'stack', ref: '' });
  });

  it('clears the reference when the environment changes', async () => {
    serve([]);
    const seen: StatusPageItemInput[] = [];
    const user = userEvent.setup();
    renderWithProviders(
      <Harness start={{ kind: 'container', environmentId: 'env-1', ref: 'web-1', displayName: 'Site' }} seen={seen} />,
    );
    await user.click(screen.getByRole('button', { name: 'Environment' }));
    await user.click(await choice('Beta'));
    expect(seen.at(-1)).toMatchObject({ environmentId: 'env-2', ref: '', displayName: 'Site' });
  });

  it('lets a reference that is not listed be typed, and shows an uninstalled plugin kind as such', async () => {
    serve([]);
    const user = userEvent.setup();
    renderWithProviders(
      <Harness start={{ kind: 'gone_kind', environmentId: 'env-1', ref: 'old-id', displayName: 'Old' }} seen={[]} />,
    );
    expect(await screen.findByText('gone_kind (provider not installed)')).toBeInTheDocument();
    expect(await screen.findByDisplayValue('old-id')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Choose from list' }));
    expect(screen.queryByDisplayValue('old-id')).not.toBeInTheDocument();
  });

  it('falls back to a kind the new environment offers when the environment changes', async () => {
    serve([]);
    const seen: StatusPageItemInput[] = [];
    const user = userEvent.setup();
    renderWithProviders(
      <Harness start={{ kind: 'thing', environmentId: 'env-1', ref: 'guest-9', displayName: 'Guest' }} seen={seen} />,
    );
    await screen.findByRole('button', { name: 'Kind' });
    await user.click(screen.getByRole('button', { name: 'Environment' }));
    await user.click(await choice('Beta'));
    await waitFor(() => expect(seen.at(-1)).toMatchObject({ environmentId: 'env-2', kind: 'stack', ref: '' }));
  });

  it('keeps the plugin kind when the new environment still offers it', async () => {
    serve([]);
    const seen: StatusPageItemInput[] = [];
    const user = userEvent.setup();
    renderWithProviders(
      <Harness start={{ kind: 'thing', environmentId: 'env-2', ref: '', displayName: '' }} seen={seen} />,
    );
    await screen.findByRole('button', { name: 'Kind' });
    await user.click(screen.getByRole('button', { name: 'Environment' }));
    await user.click(await choice('Alpha'));
    await screen.findByText('thing');
    expect(seen.at(-1)).toMatchObject({ environmentId: 'env-1', kind: 'thing' });
  });

  it('says why a stored plugin kind is not offered: no permission, or kinds that failed to load', async () => {
    serve([]);
    renderWithProviders(
      <Harness start={{ kind: 'thing', environmentId: 'env-3', ref: 'x', displayName: 'X' }} seen={[]} />,
    );
    expect(await screen.findByText('thing (no permission for it here)')).toBeInTheDocument();
  });

  it('says so when the kinds request fails', async () => {
    serve([]);
    server.use(http.get('*/api/status-pages/sources', () => HttpResponse.json({ success: false }, { status: 500 })));
    renderWithProviders(
      <Harness start={{ kind: 'thing', environmentId: 'env-1', ref: 'x', displayName: 'X' }} seen={[]} />,
    );
    expect(await screen.findByText('thing (kinds could not be loaded)')).toBeInTheDocument();
  });

  it('associates the display name and the manual reference with their labels', async () => {
    serve([]);
    renderWithProviders(
      <Harness start={{ kind: 'gone_kind', environmentId: 'env-1', ref: 'old-id', displayName: 'Old' }} seen={[]} />,
    );
    expect(await screen.findByLabelText('Name shown publicly')).toHaveValue('Old');
    await screen.findByDisplayValue('old-id');
    expect(screen.getByLabelText('Service')).toHaveValue('old-id');
  });
});
