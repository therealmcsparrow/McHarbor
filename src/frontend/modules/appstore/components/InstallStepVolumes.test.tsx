// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import type { VolumeMount } from '../types';
import { InstallStepVolumes } from './InstallStepVolumes';

function serveRoot(dataRoot: string) {
  server.use(
    http.get('*/api/data-root/env-1', () => HttpResponse.json({ success: true, data: { dataRoot, graceHours: 24 } })),
  );
}

function renderStep(volumes: VolumeMount[], stackName = 'myapp') {
  const onVolumeChange = vi.fn();
  const onUseDefaultChange = vi.fn();
  renderWithProviders(
    <InstallStepVolumes
      volumes={volumes}
      onVolumeChange={onVolumeChange}
      onUseDefaultChange={onUseDefaultChange}
      envId="env-1"
      appSlug="myapp"
      stackName={stackName}
    />,
  );
  return { onVolumeChange, onUseDefaultChange };
}

const own: VolumeMount = { host: '/opt/appdata/myapp/data', container: '/data' };
const other: VolumeMount = { host: '/mnt/media', container: '/media' };

describe('InstallStepVolumes with a data root', () => {
  it('keeps plain host path inputs when the environment has no root', async () => {
    serveRoot('');
    renderStep([own]);
    expect(await screen.findByDisplayValue('/opt/appdata/myapp/data')).toBeEnabled();
    expect(screen.queryByRole('switch')).toBeNull();
  });

  it('offers the default on the app own data folder and previews where it lands', async () => {
    serveRoot('/srv/data');
    const { onUseDefaultChange } = renderStep([{ ...own, useDefault: true }]);
    const toggle = await screen.findByRole('switch', { name: 'Use default' });
    expect(screen.getByDisplayValue('/srv/data/myapp/myapp/data')).toHaveAttribute('readonly');
    await userEvent.click(toggle);
    expect(onUseDefaultChange).toHaveBeenCalledWith(0, false);
  });

  it('previews the folder and service names the backend derives from the stack name', async () => {
    serveRoot('/srv/data');
    renderStep([{ ...own, useDefault: true }], 'Web.V2');
    expect(await screen.findByDisplayValue('/srv/data/web-v2/webv2/data')).toBeInTheDocument();
  });

  it('turns the default on for a row that has not used it yet', async () => {
    serveRoot('/srv/data');
    const { onUseDefaultChange } = renderStep([own]);
    await userEvent.click(await screen.findByRole('switch', { name: 'Use default' }));
    expect(onUseDefaultChange).toHaveBeenCalledWith(0, true);
  });

  it('offers no default for a host path outside the app own folder', async () => {
    serveRoot('/srv/data');
    renderStep([own, other]);
    await screen.findByRole('switch', { name: 'Use default' });
    expect(screen.getAllByRole('switch')).toHaveLength(1);
    expect(screen.getByDisplayValue('/mnt/media')).toBeEnabled();
  });
});
