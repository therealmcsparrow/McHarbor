// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type { HostFSStatus } from '@core/types/docker';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { HostMountList } from './HostMountList';

const GIB = 1024 ** 3;

function status(over: Partial<HostFSStatus>): HostFSStatus {
  return {
    environmentId: 'e1',
    state: 'ok',
    level: 'normal',
    path: '/',
    totalBytes: 100 * GIB,
    usedBytes: 10 * GIB,
    percent: 10,
    lastSeen: new Date().toISOString(),
    thresholds: { warning: 85, critical: 95 },
    ...over,
  };
}

function serve(row: HostFSStatus) {
  server.use(http.get('*/api/metrics/host/fs', () => HttpResponse.json({ success: true, data: row })));
}

describe('HostMountList', () => {
  it('lists every mount and colours a full data disk critical while root is fine', async () => {
    grantPermissions(['host.view']);
    serve(
      status({
        mounts: [
          { path: '/', fstype: 'ext4', total: 100 * GIB, used: 10 * GIB, percent: 10 },
          {
            path: '/var/lib/docker',
            fstype: 'xfs',
            total: 500 * GIB,
            used: 480 * GIB,
            percent: 96,
            inodesTotal: 1000,
            inodesUsed: 250,
          },
        ],
      }),
    );
    renderWithProviders(<HostMountList envId="e1" />);
    expect(await screen.findByText('Mounted filesystems')).toBeInTheDocument();
    const docker = screen.getByText('96.0% of 500 GB used');
    expect(docker.className).toContain('text-danger');
    expect(screen.getByText('10.0% of 100 GB used').className).toContain('text-foreground');
    expect(screen.getByText('250 of 1000 inodes used')).toBeInTheDocument();
  });

  it('says why the list is empty for an agent that reports root only', async () => {
    grantPermissions(['host.view']);
    serve(status({}));
    renderWithProviders(<HostMountList envId="e1" />);
    expect(await screen.findByText(/reports the root filesystem only/)).toBeInTheDocument();
  });
});
