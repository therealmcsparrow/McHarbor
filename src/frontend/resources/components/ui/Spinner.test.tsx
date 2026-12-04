// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import { Spinner } from './Spinner';

describe('Spinner', () => {
  it('announces the translated loading label as a status', () => {
    renderWithProviders(<Spinner />);

    expect(screen.getByRole('status', { name: 'Loading...' })).toBeInTheDocument();
  });

  it('uses a caller label instead of the default', () => {
    renderWithProviders(<Spinner label="Saving backup" />);

    expect(screen.getByRole('status', { name: 'Saving backup' })).toBeInTheDocument();
    expect(screen.queryByRole('status', { name: 'Loading...' })).not.toBeInTheDocument();
  });

  it('is hidden from assistive tech when decorative', () => {
    const { container } = renderWithProviders(<Spinner decorative />);

    expect(screen.queryByRole('status')).not.toBeInTheDocument();
    expect(container.querySelector('[aria-hidden="true"]')).toHaveClass('animate-spin');
  });

  it('applies the size variant and caller classes', () => {
    renderWithProviders(<Spinner size="xl" className="mx-auto" />);

    expect(screen.getByRole('status')).toHaveClass('h-8', 'w-8', 'mx-auto', 'animate-spin');
  });
});
