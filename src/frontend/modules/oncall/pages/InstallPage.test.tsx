// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { MemoryRouter } from 'react-router';
import { screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import InstallPage from './InstallPage';

vi.mock('qrcode.react', () => ({
  QRCodeSVG: ({ value }: { value: string }) => <svg data-testid="qr" data-value={value} />,
}));

describe('install guide', () => {
  it('encodes the current instance address in the QR code and carries the iOS web-push note', () => {
    renderWithProviders(
      <MemoryRouter>
        <InstallPage />
      </MemoryRouter>,
    );
    const origin = window.location.origin;
    expect(screen.getByTestId('qr')).toHaveAttribute('data-value', origin);
    expect(screen.getByText(origin)).toBeInTheDocument();
    expect(screen.getByText(/iOS 16\.4 or later/)).toBeInTheDocument();
  });
});
