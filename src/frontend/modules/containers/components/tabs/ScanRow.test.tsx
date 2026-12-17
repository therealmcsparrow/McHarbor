// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ScanRow } from './ScanRow';
import type { Scan } from '../../hooks/useScans';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';

const scan: Scan = {
  id: 'scan 1',
  imageRef: 'nginx:1.27',
  scanner: 'trivy',
  status: 'completed',
  severity: 'high',
  totalVulns: 2,
  criticalCount: 0,
  highCount: 2,
  mediumCount: 0,
  lowCount: 0,
  environmentId: 'env-1',
  startedAt: '2026-12-01T10:00:00Z',
  completedAt: '2026-12-01T10:01:00Z',
  createdAt: '2026-12-01T10:00:00Z',
  updatedAt: '2026-12-01T10:01:00Z',
};

function mount(over: Partial<Scan> = {}) {
  renderWithProviders(<ScanRow scan={{ ...scan, ...over }} selected={false} onSelect={vi.fn()} onDelete={vi.fn()} />);
}

describe('ScanRow SARIF download', () => {
  beforeEach(() => grantPermissions(['scans.view', 'scans.manage']));

  it('links a completed scan to its SARIF export, with the id escaped', () => {
    mount();
    const link = screen.getByRole('link', { name: 'Download SARIF' });
    expect(link).toHaveAttribute('href', '/api/scans/scan%201/sarif');
    expect(link).toHaveAttribute('download');
  });

  it('offers no export for a scan that has no findings to export yet', () => {
    mount({ status: 'running' });
    expect(screen.queryByRole('link', { name: 'Download SARIF' })).not.toBeInTheDocument();
  });

  it('disables the control for someone without scans.view', () => {
    grantPermissions([]);
    mount();
    const wrapper = screen.getByRole('link', { name: 'Download SARIF' }).closest('button');
    expect(wrapper).not.toBeNull();
    expect(wrapper).toBeDisabled();
  });
});
