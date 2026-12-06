// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { useEffect, useState } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useEnvironmentStore } from '@resources/stores/environment';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import type { VolumeMount } from '../hooks/useCreateContainer';
import { CreateContainerVolumesSection } from './CreateContainerVolumesSection';

const seen = vi.fn();

function latest(): VolumeMount[] {
  return (seen.mock.lastCall?.[0] as VolumeMount[] | undefined) ?? [];
}

function row(extra: Partial<VolumeMount> = {}): VolumeMount {
  return { host: '', container: '/config', mode: 'rw', __id: 'v1', ...extra } as VolumeMount;
}

function Harness({ initial }: { initial: VolumeMount[] }) {
  const [volumes, setVolumes] = useState(initial);
  useEffect(() => {
    seen(volumes);
  }, [volumes]);
  return <CreateContainerVolumesSection volumes={volumes} setVolumes={setVolumes} containerName="web" />;
}

function serveRoot(dataRoot: string) {
  server.use(
    http.get('*/api/data-root/env-1', () => HttpResponse.json({ success: true, data: { dataRoot, graceHours: 24 } })),
  );
}

beforeEach(() => {
  seen.mockReset();
  useEnvironmentStore.setState({ currentId: 'env-1' });
});

describe('CreateContainerVolumesSection', () => {
  it('keeps the plain host path input when the environment has no data root', async () => {
    serveRoot('');
    renderWithProviders(<Harness initial={[row({ container: '' })]} />);
    expect(await screen.findByPlaceholderText('Host path or volume')).toBeInTheDocument();
    expect(screen.queryByRole('switch')).toBeNull();
  });

  it('offers the default under a data root and previews the folder the container gets', async () => {
    serveRoot('/srv/data');
    renderWithProviders(<Harness initial={[row()]} />);
    await userEvent.click(await screen.findByRole('switch', { name: 'Use default' }));
    expect(latest()[0]).toMatchObject({ useDefault: true, container: '/config' });
    expect(screen.getByDisplayValue('/srv/data/web/config')).toBeInTheDocument();
  });

  it('goes back to a typed host path with the reset', async () => {
    serveRoot('/srv/data');
    renderWithProviders(<Harness initial={[row({ useDefault: true })]} />);
    await screen.findByRole('switch', { name: 'Use default' });
    await userEvent.click(screen.getByRole('switch', { name: 'Use default' }));
    expect(latest()[0]?.useDefault).toBe(false);
    expect(await screen.findByRole('button', { name: 'Reset to default' })).toBeInTheDocument();
  });
});
