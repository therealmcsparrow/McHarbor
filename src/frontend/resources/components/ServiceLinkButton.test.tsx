// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { renderWithProviders } from '../../test/render';
import { ServiceLinkButton } from './ServiceLinkButton';

describe('ServiceLinkButton', () => {
  it('renders nothing without links', () => {
    const { container } = renderWithProviders(<ServiceLinkButton links={[]} />);
    expect(container).toBeEmptyDOMElement();
  });

  it('opens a single link in a new tab without leaking the opener', () => {
    renderWithProviders(<ServiceLinkButton links={[{ name: 'Grafana', url: 'https://g.example.com/' }]} />);
    const link = screen.getByRole('link', { name: 'Open Grafana' });
    expect(link).toHaveAttribute('href', 'https://g.example.com/');
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  });

  it('offers a menu of safe links when there are several', async () => {
    renderWithProviders(
      <ServiceLinkButton
        links={[
          { name: 'Web', url: 'https://a.example.com/' },
          { name: 'Admin', url: 'https://a.example.com/admin' },
        ]}
      />,
    );
    await userEvent.click(screen.getByRole('button', { name: 'Open linked services (2)' }));
    const admin = await screen.findByRole('link', { name: /Admin/ });
    expect(admin).toHaveAttribute('href', 'https://a.example.com/admin');
    expect(admin).toHaveAttribute('rel', 'noopener noreferrer');
  });
});
