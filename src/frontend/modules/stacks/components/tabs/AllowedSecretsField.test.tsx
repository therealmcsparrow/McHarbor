// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AllowedSecretsField } from './AllowedSecretsField';
import { allowedSecretsOutcome } from '../../hooks/useStackGitSource';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

// The picker's scroll area measures itself; jsdom has no ResizeObserver.
class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
vi.stubGlobal('ResizeObserver', globalThis.ResizeObserver ?? NoopResizeObserver);

const secret = (name: string, scope: string) => ({
  id: name.toLowerCase(),
  name,
  kind: 'generic',
  scope,
  version: 1,
  generated: false,
  system: false,
  createdAt: '2026-12-18T10:00:00Z',
  updatedAt: '2026-12-18T10:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
});

describe('AllowedSecretsField', () => {
  const saves = vi.fn();

  beforeEach(() => {
    saves.mockReset();
    server.use(
      http.get('*/api/secrets', () =>
        HttpResponse.json({
          success: true,
          data: { items: [secret('DB_PASSWORD', 'global'), secret('API_KEY', 'environment')], total: 2 },
        }),
      ),
      http.put('*/api/gitops/stacks/web/allowed-secrets', async ({ request }) => {
        saves(await request.json());
        return HttpResponse.json({ success: true, data: { stackName: 'web', allowedSecrets: [] } });
      }),
    );
  });

  it('keeps Save disabled, naming the keys, and sends nothing without stacks.manage', async () => {
    grantPermissions(['gitops.view', 'gitops.manage', 'secrets.view']);
    const user = userEvent.setup();
    renderWithProviders(<AllowedSecretsField stackName="web" allowed={['DB_PASSWORD']} />);
    const save = await screen.findByRole('button', { name: 'Save allowed secrets' });
    expect(save).toBeDisabled();
    expect(
      screen.getByText('Changing this needs stacks.manage on this stack, and secrets.use on each secret you add.'),
    ).toBeInTheDocument();
    await user.click(save);
    expect(saves).not.toHaveBeenCalled();
  });

  it('adds a secret from the vault and saves the whole list', async () => {
    grantPermissions(['gitops.view', 'gitops.manage', 'stacks.manage', 'secrets.view', 'secrets.use']);
    const user = userEvent.setup();
    renderWithProviders(<AllowedSecretsField stackName="web" allowed={['DB_PASSWORD']} />);
    await user.click(await screen.findByRole('button', { name: 'Vault secret to allow' }));
    await user.click(await screen.findByRole('option', { name: /API_KEY/ }));
    await user.keyboard('{Escape}');
    await user.click(screen.getByRole('button', { name: 'Save allowed secrets' }));
    await waitFor(() => expect(saves).toHaveBeenCalledTimes(1));
    expect(saves).toHaveBeenCalledWith({ secrets: ['DB_PASSWORD', 'API_KEY'] });
  });

  it('names the refused secret instead of the generic sentence', () => {
    const denied = {
      success: false,
      code: 'err.gitops.allowed_secrets.denied',
      error: 'generic',
      data: { secret: 'PROD_ROOT' },
    };
    expect(() => allowedSecretsOutcome(denied, (secret) => `denied:${secret}`)).toThrow('denied:PROD_ROOT');
    expect(() =>
      allowedSecretsOutcome({ success: false, code: 'err.other', error: 'other' }, (secret) => secret),
    ).toThrow();
  });
});
