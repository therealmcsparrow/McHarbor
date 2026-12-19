// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Secret, SecretImpactResource, SecretReference } from '@core/types/secrets';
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

// The live-reference list links to each resource, so the dialog renders inside a router.
function dialog(onOpenChange: (open: boolean) => void = vi.fn()) {
  return (
    <MemoryRouter>
      <DeleteSecretDialog open secret={secret} onOpenChange={onOpenChange} />
    </MemoryRouter>
  );
}

const noReferences = http.get('*/api/secrets/s1/references', () => HttpResponse.json({ success: true, data: [] }));

function impactOf(resources: SecretImpactResource[]) {
  return http.get('*/api/secrets/s1/impact', () =>
    HttpResponse.json({
      success: true,
      data: {
        secretId: 's1',
        secretName: 'db-password',
        version: 1,
        autoApply: false,
        resources,
        staleCount: 0,
        missingCount: resources.filter((r) => r.missing).length,
        prunableCount: 0,
      },
    }),
  );
}

const stack = (over: Partial<SecretImpactResource> = {}): SecretImpactResource => ({
  resourceType: 'stack',
  resourceId: 'web',
  resourceName: 'web',
  fields: ['DB_PASSWORD'],
  appliedVersion: 1,
  stale: false,
  missing: false,
  supported: true,
  ...over,
});

describeDestructiveDialog({
  name: 'DeleteSecretDialog',
  method: 'delete',
  path: '*/api/secrets/s1',
  permission: 'secrets.delete',
  confirmLabel: 'Delete',
  reportsSuccess: false,
  handlers: [noReferences, impactOf([])],
  render: ({ onOpenChange }) => dialog(onOpenChange),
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
    server.use(impactOf([]));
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
          ],
        }),
      ),
    );
    renderWithProviders(dialog());

    const rows = await screen.findAllByRole('listitem');
    expect(rows[0]).toHaveTextContent('Registry');
    expect(rows[0]).toHaveTextContent('ghcr');
    expect(rows[0]).toHaveTextContent('password');
    expect(rows[1]).toHaveTextContent('Communication channel');
    expect(rows[1]).toHaveTextContent('ops-mail');
    expect(rows[1]).toHaveTextContent('smtp_password');
  });

  it('blocks the delete up front when credential fields link the secret', async () => {
    server.use(
      http.get('*/api/secrets/s1/references', () => HttpResponse.json({ success: true, data: [linkReference({})] })),
    );
    renderWithProviders(dialog());

    expect(await screen.findByText('Linked in 1 setting')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete' })).toBeDisabled();
    expect(screen.queryByText('Type the name to confirm')).not.toBeInTheDocument();
  });

  it('never nests one alert inside another', async () => {
    server.use(
      http.get('*/api/secrets/s1/references', () => HttpResponse.json({ success: true, data: [linkReference({})] })),
      impactOf([stack()]),
    );
    renderWithProviders(dialog());

    await screen.findByText('Linked in 1 setting');
    for (const alert of screen.getAllByRole('alert')) expect(alert.querySelector('[role="alert"]')).toBeNull();
  });

  it('delete of a linked secret keeps the dialog open and lists the users', async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    server.use(
      noReferences,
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
    renderWithProviders(dialog(onOpenChange));

    await user.click(await screen.findByRole('button', { name: 'Delete' }));

    expect(await screen.findByText('Linked in 1 setting')).toBeInTheDocument();
    const shown = screen.getByRole('dialog');
    await waitFor(() => expect(within(shown).getByText('ghcr')).toBeInTheDocument());
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
  });
});

describe('the live-reference rule', () => {
  beforeEach(() => {
    server.use(noReferences);
  });

  it('blocks a normal delete and offers no force without secrets.manage_global', async () => {
    grantPermissions(['secrets.view', 'secrets.delete']);
    server.use(impactOf([stack()]));
    renderWithProviders(dialog());

    expect(await screen.findByText('Still used by 1 running resource')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open to unlink or edit' })).toHaveAttribute('href', '/stacks/web');
    const remove = screen.getByRole('button', { name: 'Delete' });
    expect(remove).toBeDisabled();
    expect(screen.queryByPlaceholderText('db-password')).not.toBeInTheDocument();
    expect(document.getElementById(remove.getAttribute('aria-describedby') ?? '')).toHaveTextContent(
      'Still used by 1 running resource',
    );
  });

  it('lets an administrator force after typing the name, and sends force=true once', async () => {
    grantPermissions(['secrets.view', 'secrets.delete', 'secrets.manage_global']);
    const user = userEvent.setup();
    const query = vi.fn();
    server.use(
      impactOf([stack()]),
      http.delete('*/api/secrets/s1', ({ request }) => {
        query(new URL(request.url).searchParams.get('force'));
        return HttpResponse.json({ success: true });
      }),
    );
    renderWithProviders(dialog());

    const field = await screen.findByPlaceholderText('db-password');
    const remove = screen.getByRole('button', { name: 'Delete' });
    expect(remove).toBeDisabled();
    expect(document.getElementById(remove.getAttribute('aria-describedby') ?? '')).toHaveTextContent(
      'Type the name to confirm',
    );
    await user.type(field, 'db-password');
    await user.click(remove);

    await waitFor(() => expect(query).toHaveBeenCalledWith('true'));
    expect(query).toHaveBeenCalledTimes(1);
  });

  it('does not block on references to removed resources, and does not force', async () => {
    grantPermissions(['secrets.view', 'secrets.delete']);
    const user = userEvent.setup();
    const query = vi.fn();
    server.use(
      impactOf([stack({ resourceId: 'old', resourceName: 'old', missing: true })]),
      http.delete('*/api/secrets/s1', ({ request }) => {
        query(new URL(request.url).searchParams.get('force'));
        return HttpResponse.json({ success: true });
      }),
    );
    renderWithProviders(dialog());

    expect(await screen.findByText(/1 reference points at a removed resource/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Delete' }));
    await waitFor(() => expect(query).toHaveBeenCalledWith(null));
  });

  it('shows the live references the server names when it refuses, and stays open', async () => {
    grantPermissions(['secrets.view', 'secrets.delete']);
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    server.use(
      impactOf([]),
      http.delete('*/api/secrets/s1', () =>
        HttpResponse.json(
          {
            success: false,
            code: 'err.secret.live_in_use',
            error: 'Running resources still use this secret; unlink or edit them first.',
            data: { usedBy: [stack({ resourceName: 'shop' })], canForce: false },
          },
          { status: 409 },
        ),
      ),
    );
    renderWithProviders(dialog(onOpenChange));

    await user.click(await screen.findByRole('button', { name: 'Delete' }));

    expect(await screen.findByText('Still used by 1 running resource')).toBeInTheDocument();
    expect(screen.getByText('shop')).toBeInTheDocument();
    expect(screen.getByText(/Running resources still use this secret/)).toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
  });
});
