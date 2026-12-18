// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { externalReference } from '@resources/hooks/useSecretSources';
import { InsertExternalPane } from './InsertExternalPane';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

// The searchable Select measures its list; jsdom has no ResizeObserver.
class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver;

describe('externalReference', () => {
  it('builds the reference with and without a field', () => {
    expect(externalReference('bao', 'app/db', 'password')).toBe('${secret:ext://bao/app/db#password}');
    expect(externalReference('bao', '/app/db', '')).toBe('${secret:ext://bao/app/db}');
  });
});

describe('InsertExternalPane', () => {
  it('inserts the reference for a chosen source, path and field', async () => {
    grantPermissions(['secrets.view']);
    server.use(
      http.get('*/api/secrets/sources', () =>
        HttpResponse.json({ success: true, data: [{ id: 's1', name: 'bao', mode: 'copy' }] }),
      ),
    );
    const onInsert = vi.fn();
    renderWithProviders(<InsertExternalPane onInsert={onInsert} />);
    await userEvent.click(await screen.findByRole('button', { name: 'Source' }));
    await userEvent.click(await screen.findByText('bao'));
    await userEvent.type(screen.getByLabelText('Path'), 'app/db');
    await userEvent.type(screen.getByLabelText('Field'), 'password');
    await userEvent.click(screen.getByRole('button', { name: 'Insert reference' }));
    expect(onInsert).toHaveBeenCalledWith('${secret:ext://bao/app/db#password}');
  });

  it('refuses a path that walks upwards', async () => {
    grantPermissions(['secrets.view']);
    server.use(
      http.get('*/api/secrets/sources', () =>
        HttpResponse.json({ success: true, data: [{ id: 's1', name: 'bao', mode: 'copy' }] }),
      ),
    );
    renderWithProviders(<InsertExternalPane onInsert={vi.fn()} />);
    await userEvent.click(await screen.findByRole('button', { name: 'Source' }));
    await userEvent.click(await screen.findByText('bao'));
    await userEvent.type(screen.getByLabelText('Path'), 'app/../etc');
    expect(screen.getByRole('button', { name: 'Insert reference' })).toBeDisabled();
  });

  it('points at the sources tab when none exist', async () => {
    server.use(http.get('*/api/secrets/sources', () => HttpResponse.json({ success: true, data: [] })));
    renderWithProviders(<InsertExternalPane onInsert={vi.fn()} />);
    expect(await screen.findByText('No external sources')).toBeInTheDocument();
  });
});
