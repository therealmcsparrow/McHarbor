// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Secret } from '@core/types/secrets';
import { SecretBulkDialog } from './SecretBulkDialog';
import { MoveWarning } from './MoveWarning';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const row = (id: string, name: string): Secret => ({
  id,
  name,
  kind: 'env',
  scope: 'global',
  version: 1,
  generated: false,
  system: false,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
});

const sent = vi.fn();

describe('SecretBulkDialog', () => {
  beforeEach(() => {
    sent.mockReset();
    grantPermissions(['secrets.view', 'secrets.manage']);
  });

  it('moves the selection and lists every skipped row with its reason, staying open', async () => {
    server.use(
      http.post('*/api/secrets/bulk', async ({ request }) => {
        sent(await request.json());
        return HttpResponse.json({ success: true, data: { updated: ['a'], skipped: [{ id: 'b', reason: 'denied' }] } });
      }),
    );
    const onClose = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(
      <SecretBulkDialog
        mode="move"
        onClose={onClose}
        selected={[row('a', 'API_KEY'), row('b', 'ROOT_TOKEN')]}
        folders={[
          { path: 'prod', explicit: true, hasGrants: false, restricted: false, secretCount: 0, canManage: true },
        ]}
      />,
    );
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Move' }));
    await waitFor(() => expect(sent).toHaveBeenCalledTimes(1));
    expect(sent).toHaveBeenCalledWith({ ids: ['a', 'b'], folder: '' });
    expect(await within(dialog).findByText('1 updated, 1 skipped')).toBeInTheDocument();
    expect(within(dialog).getByText('ROOT_TOKEN')).toBeInTheDocument();
    expect(within(dialog).getByText(/you may not manage it here or in the target folder/)).toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
  });

  it('the move warning names what keeps using the secret, and says nothing when nothing does', async () => {
    const { unmount } = renderWithProviders(<MoveWarning users={['stack: web', 'link:registries: ghcr']} />);
    expect(await screen.findByText('What already uses it keeps working')).toBeInTheDocument();
    expect(screen.getByText('stack: web')).toBeInTheDocument();
    expect(screen.getByText(/These 2 existing uses keep resolving/)).toBeInTheDocument();
    unmount();
    renderWithProviders(<MoveWarning users={[]} />);
    expect(screen.queryByText('What already uses it keeps working')).not.toBeInTheDocument();
  });

  it('refuses an invalid tag before sending anything', async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <SecretBulkDialog mode="tag" onClose={vi.fn()} selected={[row('a', 'API_KEY')]} folders={[]} />,
    );
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('textbox', { name: 'Add tags' }), 'bad%tag');
    expect(within(dialog).getByRole('button', { name: 'Apply tags' })).toBeDisabled();
    expect(sent).not.toHaveBeenCalled();
  });
});
