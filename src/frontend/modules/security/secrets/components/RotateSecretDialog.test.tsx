// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { delay, http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import type { Secret, SecretImpactResource } from '@core/types/secrets';
import { RotateSecretDialog } from './RotateSecretDialog';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const secret: Secret = {
  id: 's1',
  name: 'DB_PASSWORD',
  kind: 'password',
  scope: 'global',
  version: 3,
  generated: false,
  system: false,
  createdAt: '2026-09-25T00:00:00Z',
  updatedAt: '2026-09-25T00:00:00Z',
  referenceCount: 2,
  autoApply: false,
  staleCount: 0,
};

const stack: SecretImpactResource = {
  resourceType: 'stack',
  resourceId: 'web',
  resourceName: 'web',
  fields: ['DB_PASSWORD'],
  appliedVersion: 3,
  stale: false,
  missing: false,
  supported: true,
};
const workflow: SecretImpactResource = {
  ...stack,
  resourceType: 'workflow',
  resourceId: 'wf1',
  resourceName: 'nightly',
  supported: false,
};

function serve(opts: { applyStatus?: 'applied' | 'failed'; holdPut?: boolean } = {}) {
  const puts = vi.fn();
  const applies = vi.fn();
  const rollbacks = vi.fn();
  server.use(
    http.get('*/api/secrets/s1/impact', () =>
      HttpResponse.json({
        success: true,
        data: {
          secretId: 's1',
          secretName: 'DB_PASSWORD',
          version: 3,
          autoApply: false,
          resources: [stack, workflow],
          staleCount: 0,
          missingCount: 0,
          prunableCount: 0,
        },
      }),
    ),
    http.put('*/api/secrets/s1', async ({ request }) => {
      puts(await request.json());
      if (opts.holdPut) await delay('infinite');
      return HttpResponse.json({ success: true, data: { ...secret, version: 4 } });
    }),
    http.post('*/api/secrets/s1/apply', async ({ request }) => {
      applies(await request.json());
      return HttpResponse.json({
        success: true,
        data: [
          { resourceType: 'stack', resourceId: 'web', resourceName: 'web', status: opts.applyStatus ?? 'applied' },
        ],
      });
    }),
    http.post('*/api/secrets/s1/rollback', async ({ request }) => {
      rollbacks(await request.json());
      return HttpResponse.json({ success: true, data: secret });
    }),
  );
  return { puts, applies, rollbacks };
}

async function walkToConfirm(user: ReturnType<typeof userEvent.setup>) {
  await user.type(await screen.findByLabelText('New value'), 'n3w-value');
  await user.click(screen.getByRole('button', { name: 'Next' }));
  await screen.findByText('nightly');
  await user.click(screen.getByRole('button', { name: 'Next' }));
}

describe('RotateSecretDialog', () => {
  it('classifies each reference and pre-selects only what restarts', async () => {
    grantPermissions(['secrets.manage', 'secrets.apply']);
    serve();
    const user = userEvent.setup();
    renderWithProviders(<RotateSecretDialog open secret={secret} onOpenChange={vi.fn()} />);
    await user.type(await screen.findByLabelText('New value'), 'n3w-value');
    await user.click(screen.getByRole('button', { name: 'Next' }));

    expect(await screen.findByText('Restarts')).toBeInTheDocument();
    expect(screen.getByText('Reads it on next use')).toBeInTheDocument();
    expect(screen.getByRole('checkbox', { name: /web/ })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: /nightly/ })).not.toBeChecked();
  });

  it('without secrets.apply the apply step is disabled with the key named, and the rotation alone still runs', async () => {
    grantPermissions(['secrets.manage']);
    const { puts, applies } = serve();
    const user = userEvent.setup();
    renderWithProviders(<RotateSecretDialog open secret={secret} onOpenChange={vi.fn()} />);
    await user.type(await screen.findByLabelText('New value'), 'n3w-value');
    await user.click(screen.getByRole('button', { name: 'Next' }));

    expect(await screen.findByText(/Restarting resources needs secrets\.apply/)).toBeInTheDocument();
    expect(screen.getByRole('checkbox', { name: /web/ })).toBeDisabled();
    expect(screen.getByRole('checkbox', { name: /web/ })).not.toBeChecked();

    await user.click(screen.getByRole('button', { name: 'Next' }));
    await user.click(screen.getByRole('button', { name: 'Rotate' }));
    await waitFor(() => expect(puts).toHaveBeenCalledTimes(1));
    expect(applies).not.toHaveBeenCalled();
  });

  it('shows a failed row behind StatusError and offers to roll the value back', async () => {
    grantPermissions(['secrets.manage', 'secrets.apply']);
    const { applies, rollbacks } = serve({ applyStatus: 'failed' });
    const user = userEvent.setup();
    renderWithProviders(<RotateSecretDialog open secret={secret} onOpenChange={vi.fn()} />);
    await walkToConfirm(user);
    await user.click(screen.getByRole('button', { name: 'Rotate and restart 1' }));

    expect(await screen.findByRole('button', { name: 'View the error' })).toBeInTheDocument();
    expect(applies).toHaveBeenCalledWith({ resources: [{ resourceType: 'stack', resourceId: 'web' }] });
    await user.click(screen.getByRole('button', { name: 'Roll back value' }));
    await waitFor(() => expect(rollbacks).toHaveBeenCalledWith({ version: 3 }));
    await waitFor(() => expect(applies).toHaveBeenCalledTimes(2));
  });

  it('sends one rotation per click, with the response held open', async () => {
    grantPermissions(['secrets.manage', 'secrets.apply']);
    const { puts } = serve({ holdPut: true });
    const user = userEvent.setup();
    renderWithProviders(<RotateSecretDialog open secret={secret} onOpenChange={vi.fn()} />);
    await walkToConfirm(user);
    await user.dblClick(screen.getByRole('button', { name: 'Rotate and restart 1' }));

    await waitFor(() => expect(puts).toHaveBeenCalledTimes(1));
    expect(puts).toHaveBeenCalledWith({ value: 'n3w-value' });
  });
});
