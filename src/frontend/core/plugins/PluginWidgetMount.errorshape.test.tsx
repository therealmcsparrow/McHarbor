// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { apiErrorOf } from '@resources/utils/api-mutation';
import { renderWithProviders } from '../../test/render';
import { envelopeCases } from '../../test/errorEnvelopeCases';
import { createPluginWidgetComponent } from './PluginWidgetMount';

describe('error envelope contract: widget loader error path', () => {
  it.each(envelopeCases())('renders a widget that fails with the envelope, optional fields or not: $name', (c) => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    const Widget = createPluginWidgetComponent('sample-widget', 'overview', {
      mount: () => {
        throw apiErrorOf(c.envelope, c.status);
      },
    });
    renderWithProviders(
      <MemoryRouter>
        <Widget colSpan={4} typeId="containers" />
      </MemoryRouter>,
    );
    expect(screen.getByText(/The sample-widget add-on could not display this\./)).toBeInTheDocument();
    expect(screen.getByText(new RegExp(c.error.replaceAll('.', '[.]')))).toBeInTheDocument();
    expect(document.body.textContent).not.toContain('undefined');
  });
});
