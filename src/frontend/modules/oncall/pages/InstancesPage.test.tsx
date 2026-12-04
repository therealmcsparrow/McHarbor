// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { MemoryRouter } from 'react-router';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it } from 'vitest';
import { useSavedInstances } from '@core/pwa/savedInstances';
import { renderWithProviders } from '../../../test/render';
import InstancesPage from './InstancesPage';

describe('saved instances page', () => {
  beforeEach(() => {
    localStorage.clear();
    useSavedInstances.setState({ instances: [] });
  });

  it('saves an address, opens it by link, and removes it only after confirmation', async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <MemoryRouter>
        <InstancesPage />
      </MemoryRouter>,
    );
    await user.type(screen.getByLabelText('Address'), 'lab.example.com');
    await user.click(screen.getByRole('button', { name: 'Save instance' }));
    expect(screen.getByRole('link', { name: 'Open lab.example.com' })).toHaveAttribute(
      'href',
      'https://lab.example.com',
    );

    await user.click(screen.getByRole('button', { name: 'Remove lab.example.com' }));
    expect(useSavedInstances.getState().instances).toHaveLength(1);
    await user.click(screen.getByRole('button', { name: 'Remove' }));
    expect(useSavedInstances.getState().instances).toHaveLength(0);
  });

  it('refuses an invalid address and says why', async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <MemoryRouter>
        <InstancesPage />
      </MemoryRouter>,
    );
    await user.type(screen.getByLabelText('Address'), 'ftp://nope');
    await user.click(screen.getByRole('button', { name: 'Save instance' }));
    expect(screen.getByRole('alert')).toHaveTextContent('Enter a valid http or https address.');
    expect(useSavedInstances.getState().instances).toHaveLength(0);
  });
});
