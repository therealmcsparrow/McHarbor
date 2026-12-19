// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { EnvironmentTab } from './EnvironmentTab';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

describe('EnvironmentTab import button', () => {
  beforeEach(() => {
    server.use(
      http.get('*/api/stacks/web/env-vars', () => HttpResponse.json({ success: true, data: { PLAIN: '1' } })),
      http.get('*/api/stacks/web', () =>
        HttpResponse.json({ success: true, data: { name: 'web', secretFileMode: false } }),
      ),
    );
  });

  it('is disabled, naming stacks.manage, for a viewer', async () => {
    grantPermissions(['stacks.view']);
    const user = userEvent.setup();
    renderWithProviders(<EnvironmentTab stackName="web" />);
    const button = await screen.findByRole('button', { name: 'Import .env' });
    expect(button).toBeDisabled();
    await user.click(button);
    expect(screen.queryByRole('dialog')).toBeNull();
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the stacks.manage permission')).not.toHaveLength(0);
  });

  it('opens the import dialog for stacks.manage', async () => {
    grantPermissions(['stacks.view', 'stacks.manage']);
    renderWithProviders(<EnvironmentTab stackName="web" />);
    await userEvent.click(await screen.findByRole('button', { name: 'Import .env' }));
    expect(await screen.findByText('Import a .env file')).toBeInTheDocument();
  });

  it('is not offered on a read-only tab', async () => {
    grantPermissions(['stacks.view', 'stacks.manage']);
    renderWithProviders(<EnvironmentTab stackName="web" readOnly />);
    await screen.findByText('PLAIN');
    expect(screen.queryByRole('button', { name: 'Import .env' })).toBeNull();
  });
});
