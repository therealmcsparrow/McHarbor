// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Secret, SecretPolicy } from '@core/types/secrets';
import { SecretPolicyTab } from './SecretPolicyTab';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

// The select popover measures itself; jsdom has no ResizeObserver.
class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver;

const secret: Secret = {
  id: 's1',
  name: 'DB_ROOT',
  kind: 'password',
  scope: 'global',
  version: 1,
  generated: false,
  system: false,
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
};

function policyIs(p: Partial<SecretPolicy>) {
  server.use(
    http.get('*/api/secrets/s1/policy', () =>
      HttpResponse.json({
        success: true,
        data: {
          secretId: 's1',
          revealMode: 'default',
          revealApprovers: 1,
          revealPrincipals: null,
          usePrincipals: null,
          onExpiry: 'warn',
          ...p,
        },
      }),
    ),
    http.get('*/api/roles', () => HttpResponse.json({ success: true, data: [] })),
    http.get('*/api/users', () => HttpResponse.json({ success: true, data: [] })),
  );
}

describe('SecretPolicyTab', () => {
  beforeEach(() => {
    grantPermissions(['secrets.view', 'secrets.manage_policy']);
  });

  it('renders the save disabled, naming secrets.manage_policy, when it is missing', async () => {
    grantPermissions(['secrets.view']);
    policyIs({});
    renderWithProviders(<SecretPolicyTab secret={secret} />);
    const save = await screen.findByRole('button', { name: 'Save policy' });
    expect(save).toBeDisabled();
    const user = userEvent.setup();
    await user.hover(save.parentElement ?? save);
    expect((await screen.findAllByText(/secrets\.manage_policy/)).length).toBeGreaterThan(0);
  });

  it('says a loosening of a protected policy needs a second person, and sends it', async () => {
    policyIs({ revealMode: 'two_person' });
    const sent = vi.fn();
    server.use(
      http.put('*/api/secrets/s1/policy', async ({ request }) => {
        sent(await request.json());
        return HttpResponse.json(
          { success: true, data: { applied: false, approvalId: 'appr1', policy: { secretId: 's1' } } },
          { status: 202 },
        );
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<SecretPolicyTab secret={secret} />);
    await screen.findByRole('button', { name: 'Save policy' });
    expect(screen.queryByText('Needs approval from a second person')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Reveal' }));
    await user.click(await screen.findByRole('button', { name: 'As roles allow' }));
    expect(await screen.findByText('Needs approval from a second person')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Request this change' }));
    await waitFor(() => expect(sent).toHaveBeenCalledTimes(1));
    expect(sent).toHaveBeenCalledWith(expect.objectContaining({ revealMode: 'default' }));
  });

  it('shows the server refusal in the tab', async () => {
    policyIs({});
    server.use(
      http.put('*/api/secrets/s1/policy', () =>
        HttpResponse.json(
          { success: false, code: 'err.secret.policy_no_approver', error: 'No other active user could approve' },
          { status: 409 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<SecretPolicyTab secret={secret} />);
    await user.click(await screen.findByRole('button', { name: 'Save policy' }));
    expect(await screen.findByText(/No other active user could approve/)).toBeInTheDocument();
  });
});
