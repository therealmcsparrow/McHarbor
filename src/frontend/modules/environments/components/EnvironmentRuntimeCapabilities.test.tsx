// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { useTranslation } from 'react-i18next';
import { beforeEach, describe, expect, it } from 'vitest';
import { capabilitiesOf } from '@resources/hooks/useEnvironmentCapabilities';
import { EnvironmentDockerTab } from './EnvironmentDockerTab';
import { PrunePanel } from './EnvironmentHostPanels';
import { runtimeLabelKey } from '../runtime';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const baseEnv = { connectionType: 'socket', isDefault: false, isActive: true };

const info = {
  id: 'x',
  serverVersion: '5.2.2',
  apiVersion: '1.41',
  minApiVersion: '1.24',
  gitCommit: '',
  goVersion: 'go1.22',
  os: 'linux',
  architecture: 'amd64',
  kernelVersion: '6.10',
  hostname: 'pod-host',
  ncpu: 2,
  memTotal: 1024,
  storageDriver: 'overlay',
  dockerRootDir: '/var/lib/containers',
  driverStatus: [],
  cgroupDriver: 'systemd',
  cgroupVersion: '2',
  defaultRuntime: 'crun',
  runtimes: [],
  containers: 0,
  containersRunning: 0,
  containersPaused: 0,
  containersStopped: 0,
  images: 0,
  securityOptions: [],
  pluginsVolume: [],
  pluginsNetwork: [],
  pluginsLog: [],
  labels: [],
  swarmActive: false,
  swarmNodeId: '',
  swarmManagers: 0,
  swarmNodes: 0,
  loggingDriver: 'journald',
  isolation: '',
};

function useEnvironments(list: Array<Record<string, unknown>>) {
  server.use(http.get('*/api/environments', () => HttpResponse.json({ success: true, data: list })));
}

function Prune({ envId }: { envId: string }) {
  const { t } = useTranslation('environments');
  return <PrunePanel envId={envId} onPrune={() => {}} busy={false} agentLimited={false} t={t} />;
}

describe('environment runtime capabilities', () => {
  beforeEach(() => {
    grantPermissions(['host.manage', 'environments.view']);
    server.use(http.get('*/api/docker/info', () => HttpResponse.json({ success: true, data: info })));
  });

  it('keeps every feature for an environment that reports none', () => {
    expect(capabilitiesOf(undefined)).toEqual({ swarm: true, buildCachePrune: true });
    expect(capabilitiesOf({ capabilities: { swarm: false } })).toEqual({ swarm: false, buildCachePrune: true });
  });

  it('labels an unknown runtime as Docker rather than a raw key', () => {
    expect(runtimeLabelKey('podman')).toBe('runtime.podman');
    expect(runtimeLabelKey('lxc')).toBe('runtime.docker');
    expect(runtimeLabelKey(undefined)).toBe('runtime.docker');
  });

  it('disables build-cache prune on a Podman environment and names the reason', async () => {
    useEnvironments([
      { ...baseEnv, id: 'p1', runtime: 'podman', capabilities: { swarm: false, buildCachePrune: false } },
    ]);
    const user = userEvent.setup();
    renderWithProviders(<Prune envId="p1" />);
    await waitFor(() => expect(screen.getByRole('button', { name: /builder cache/i })).toBeDisabled());
    const builder = screen.getByRole('button', { name: /builder cache/i });
    await user.hover(builder.parentElement as HTMLElement);
    expect(await screen.findAllByText('Podman has no build cache to prune.')).not.toHaveLength(0);
  });

  it('leaves build-cache prune enabled on a Docker environment', async () => {
    useEnvironments([
      { ...baseEnv, id: 'd1', runtime: 'docker', capabilities: { swarm: true, buildCachePrune: true } },
    ]);
    renderWithProviders(<Prune envId="d1" />);
    const builder = await screen.findByRole('button', { name: /builder cache/i });
    expect(builder).toBeEnabled();
  });

  it('replaces the Swarm section with a reason on Podman', async () => {
    useEnvironments([
      { ...baseEnv, id: 'p1', runtime: 'podman', capabilities: { swarm: false, buildCachePrune: false } },
    ]);
    renderWithProviders(<EnvironmentDockerTab envId="p1" />);
    expect(await screen.findByText('Swarm is not available on Podman environments.')).toBeInTheDocument();
    expect(screen.queryByText('Inactive')).not.toBeInTheDocument();
  });

  it('still shows Swarm status on a Docker environment', async () => {
    useEnvironments([
      { ...baseEnv, id: 'd1', runtime: 'docker', capabilities: { swarm: true, buildCachePrune: true } },
    ]);
    renderWithProviders(<EnvironmentDockerTab envId="d1" />);
    expect(await screen.findByText('Inactive')).toBeInTheDocument();
    expect(screen.queryByText('Swarm is not available on Podman environments.')).not.toBeInTheDocument();
  });
});
