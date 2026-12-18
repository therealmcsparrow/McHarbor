// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Secret, SecretReference } from '@core/types/secrets';
import { DeleteSecretDialog } from './DeleteSecretDialog';
import { describeDestructiveDialog } from '../../../../test/destructive';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const secret: Secret = {
  id: 's1',
  name: 'db-password',
  kind: 'password',
  scope: 'global',
  version: 1,
  generated: false,
  system: false,
  createdAt: '2026-09-25T00:00:00Z',
  updatedAt: '2026-09-25T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
};

describeDestructiveDialog({
  name: 'DeleteSecretDialog',
  method: 'delete',
  path: '*/api/secrets/s1',
  permission: 'secrets.delete',
  confirmLabel: 'Delete',
  reportsSuccess: false,
  handlers: [http.get('*/api/secrets/s1/references', () => HttpResponse.json({ success: true, data: [] }))],
  render: ({ onOpenChange }) => <DeleteSecretDialog open secret={secret} onOpenChange={onOpenChange} />,
});

const linkReference = (over: Partial<SecretReference>): SecretReference => ({
  id: 'r1',
  secretId: 's1',
  resourceType: 'link:registries',
  resourceId: 'reg1',
  resourceName: 'ghcr',
  field: 'password',
  appliedVersion: 0,
  createdAt: '2026-12-16T00:00:00Z',
  ...over,
});

describe('secret references and linked deletes', () => {
  beforeEach(() => {
    grantPermissions(['secrets.view', 'secrets.delete']);
  });

  it('lists link references with store, name and field', async () => {
    server.use(
      http.get('*/api/secrets/s1/references', () =>
        HttpResponse.json({
          success: true,
          data: [
            linkReference({}),
            linkReference({
              id: 'r2',
              resourceType: 'link:communication_channels',
              resourceId: 'c1',
              resourceName: 'ops-mail',
              field: 'smtp_password',
            }),
            linkReference({ id: 'r3', resourceType: 'stack', resourceId: 'web', resourceName: undefined, field: 'DB' }),
          ],
        }),
      ),
    );
    renderWithProviders(<DeleteSecretDialog open secret={secret} onOpenChange={vi.fn()} />);

    const rows = await screen.findAllByRole('listitem');
    expect(rows[0]).toHaveTextContent('Registry');
    expect(rows[0]).toHaveTextContent('ghcr');
    expect(rows[0]).toHaveTextContent('password');
    expect(rows[1]).toHaveTextContent('Communication channel');
    expect(rows[1]).toHaveTextContent('ops-mail');
    expect(rows[1]).toHaveTextContent('smtp_password');
    expect(rows[2]).toHaveTextContent('stack / web · DB');
  });

  it('blocks the delete up front when credential fields link the secret', async () => {
    server.use(
      http.get('*/api/secrets/s1/references', () => HttpResponse.json({ success: true, data: [linkReference({})] })),
    );
    renderWithProviders(<DeleteSecretDialog open secret={secret} onOpenChange={vi.fn()} />);

    expect(await screen.findByText('Linked in 1 setting')).toBeInTheDocument();
    expect(screen.getByText('ghcr')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete' })).toBeDisabled();
    expect(screen.queryByText('Type the name to confirm')).not.toBeInTheDocument();
    expect(screen.queryByText(/will fail the next deploy/)).not.toBeInTheDocument();
  });

  describe('a secret linked by a field and used by something else', () => {
    beforeEach(() => {
      server.use(
        http.get('*/api/secrets/s1/references', () =>
          HttpResponse.json({
            success: true,
            data: [
              linkReference({}),
              linkReference({ id: 'r3', resourceType: 'stack', resourceId: 'web', resourceName: undefined }),
            ],
          }),
        ),
      );
    });

    it('hides the typed-name field, since the links block the delete outright', async () => {
      renderWithProviders(<DeleteSecretDialog open secret={secret} onOpenChange={vi.fn()} />);

      expect(await screen.findByText('Linked in 1 setting')).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Delete' })).toBeDisabled();
      expect(screen.queryByText('Type the name to confirm')).not.toBeInTheDocument();
      expect(screen.queryByPlaceholderText('db-password')).not.toBeInTheDocument();
    });

    it('never nests one alert inside another', async () => {
      renderWithProviders(<DeleteSecretDialog open secret={secret} onOpenChange={vi.fn()} />);

      await screen.findByText('Linked in 1 setting');
      const alerts = screen.getAllByRole('alert');
      expect(alerts.length).toBeGreaterThan(0);
      for (const alert of alerts) expect(alert.querySelector('[role="alert"]')).toBeNull();
    });

    it('points the disabled Delete at the reason it is disabled', async () => {
      renderWithProviders(<DeleteSecretDialog open secret={secret} onOpenChange={vi.fn()} />);

      await screen.findByText('Linked in 1 setting');
      const describedBy = screen.getByRole('button', { name: 'Delete' }).getAttribute('aria-describedby');
      expect(describedBy).toBeTruthy();
      expect(document.getElementById(describedBy ?? '')).toHaveTextContent('Linked in 1 setting');
    });
  });

  it('points a Delete that waits for the typed name at that field', async () => {
    server.use(
      http.get('*/api/secrets/s1/references', () =>
        HttpResponse.json({
          success: true,
          data: [linkReference({ id: 'r3', resourceType: 'stack', resourceId: 'web', resourceName: undefined })],
        }),
      ),
    );
    renderWithProviders(<DeleteSecretDialog open secret={secret} onOpenChange={vi.fn()} />);

    await screen.findByPlaceholderText('db-password');
    const describedBy = screen.getByRole('button', { name: 'Delete' }).getAttribute('aria-describedby');
    expect(document.getElementById(describedBy ?? '')).toHaveTextContent('Type the name to confirm');
  });

  it('forces the delete only for references that are not links', async () => {
    const user = userEvent.setup();
    const query = vi.fn();
    server.use(
      http.get('*/api/secrets/s1/references', () =>
        HttpResponse.json({
          success: true,
          data: [linkReference({ id: 'r3', resourceType: 'stack', resourceId: 'web', resourceName: undefined })],
        }),
      ),
      http.delete('*/api/secrets/s1', ({ request }) => {
        query(new URL(request.url).searchParams.get('force'));
        return HttpResponse.json({ success: true });
      }),
    );
    renderWithProviders(<DeleteSecretDialog open secret={secret} onOpenChange={vi.fn()} />);

    await user.type(await screen.findByPlaceholderText('db-password'), 'db-password');
    await user.click(screen.getByRole('button', { name: 'Delete' }));

    await waitFor(() => expect(query).toHaveBeenCalledWith('true'));
  });

  it('delete of a linked secret keeps the dialog open and lists the users', async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    server.use(
      http.get('*/api/secrets/s1/references', () => HttpResponse.json({ success: true, data: [] })),
      http.delete('*/api/secrets/s1', () =>
        HttpResponse.json(
          {
            success: false,
            code: 'err.secret.linked_in_use',
            error: 'This secret is linked by a credential field; unlink it there first.',
            data: { usedBy: [linkReference({ resourceName: 'ghcr' })] },
          },
          { status: 409 },
        ),
      ),
    );
    renderWithProviders(<DeleteSecretDialog open secret={secret} onOpenChange={onOpenChange} />);

    await user.click(await screen.findByRole('button', { name: 'Delete' }));

    const alert = await screen.findByText('Linked in 1 setting');
    expect(alert).toBeInTheDocument();
    const dialog = screen.getByRole('dialog');
    await waitFor(() => expect(within(dialog).getByText('ghcr')).toBeInTheDocument());
    expect(within(dialog).getByText('Registry')).toBeInTheDocument();
    expect(within(dialog).getByText('password')).toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
  });
});
