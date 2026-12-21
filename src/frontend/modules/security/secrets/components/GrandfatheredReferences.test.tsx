// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { GrandfatheredReferences } from './GrandfatheredReferences';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const references = [
  {
    id: 'ref-reg',
    secretId: 's1',
    resourceType: 'link:registries',
    resourceId: 'reg1',
    resourceName: 'ghcr',
    field: 'password',
    appliedVersion: 1,
    createdAt: '2026-12-01T00:00:00Z',
  },
  {
    id: 'ref-git',
    secretId: 's1',
    resourceType: 'link:git_repos',
    resourceId: 'git1',
    resourceName: 'infra',
    field: 'token',
    appliedVersion: 1,
    createdAt: '2026-12-01T00:00:00Z',
  },
  {
    id: 'ref-stack',
    secretId: 's1',
    resourceType: 'stack',
    resourceId: 'shop',
    resourceName: 'shop',
    appliedVersion: 1,
    createdAt: '2026-12-01T00:00:00Z',
  },
];

describe('GrandfatheredReferences', () => {
  beforeEach(() => {
    grantPermissions(['secrets.view', 'secrets.manage']);
    server.use(http.get('*/api/secrets/s1/references', () => HttpResponse.json({ success: true, data: references })));
  });

  it('gives each credential link its own unlink and leaves a stack to the Used by tab', async () => {
    renderWithProviders(<GrandfatheredReferences secretId="s1" />);
    expect(await screen.findByRole('button', { name: 'Unlink ghcr' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Unlink infra' })).toBeInTheDocument();
    expect(screen.getAllByRole('button')).toHaveLength(2);
  });

  it('asks first and unlinks exactly the row chosen', async () => {
    const sent = vi.fn();
    server.use(
      http.delete('*/api/secrets/s1/references/:id', ({ params }) => {
        sent(params.id);
        return HttpResponse.json({ success: true, data: { unlinked: true } });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<GrandfatheredReferences secretId="s1" />);
    await user.click(await screen.findByRole('button', { name: 'Unlink infra' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/Git repository infra stops using this secret/)).toBeInTheDocument();
    expect(sent).not.toHaveBeenCalled();
    await user.click(within(dialog).getByRole('button', { name: 'Unlink' }));
    await waitFor(() => expect(sent).toHaveBeenCalledWith('ref-git'));
    expect(sent).toHaveBeenCalledTimes(1);
  });

  it('renders the unlink disabled, naming secrets.manage, when it is missing', async () => {
    grantPermissions(['secrets.view']);
    const user = userEvent.setup();
    renderWithProviders(<GrandfatheredReferences secretId="s1" />);
    const button = await screen.findByRole('button', { name: 'Unlink ghcr' });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement ?? button);
    expect((await screen.findAllByText(/secrets\.manage/)).length).toBeGreaterThan(0);
  });
});
