// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ScannerCard } from './ScannerCard';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import type { ScannerConfig } from '../hooks/useScanners';

const scanner: ScannerConfig = {
  id: 's1',
  name: 'Nightly',
  scannerType: 'demo',
  displayName: 'Demo scanner',
  installed: true,
  available: false,
  enabled: true,
  isDefault: true,
  requiresLocalBinary: true,
  supportsTest: true,
  encryptedCredentials: false,
  fields: [],
};

const hint = /downloads Demo scanner into its own folder when it starts/;

beforeEach(() => grantPermissions(['*']));

// The image no longer carries the scanner programs, so the first minutes after an upgrade show this
// state in a container too, not only on a native install.
describe('ScannerCard while the scanner program is missing', () => {
  it('says where the program comes from, whatever the install kind', () => {
    renderWithProviders(<ScannerCard scanner={scanner} onEdit={vi.fn()} />);
    expect(screen.getByText('Binary missing')).toBeInTheDocument();
    expect(screen.getByText(hint)).toBeInTheDocument();
  });

  it('stays silent once the scanner runs, and for one that needs no program', () => {
    const { unmount } = renderWithProviders(<ScannerCard scanner={{ ...scanner, available: true }} onEdit={vi.fn()} />);
    expect(screen.queryByText(hint)).not.toBeInTheDocument();
    unmount();
    renderWithProviders(<ScannerCard scanner={{ ...scanner, requiresLocalBinary: false }} onEdit={vi.fn()} />);
    expect(screen.queryByText(hint)).not.toBeInTheDocument();
  });
});
