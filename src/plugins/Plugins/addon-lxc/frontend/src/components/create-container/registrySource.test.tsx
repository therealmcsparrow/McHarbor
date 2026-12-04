// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { act, render, renderHook, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Container } from '../../types';
import { OciSourceFields } from './OciSourceFields';
import { prefillFromContainer } from './prefill';
import { SummaryStep } from './SummaryStep';
import { useCreateContainerForm } from './useCreateContainerForm';

const state = vi.hoisted(() => ({
  mutate: vi.fn(),
  denied: new Set<string>(),
  registries: [] as { id: string; name: string; url: string }[],
}));

vi.mock('../../hooks/useHostEnvironment', () => ({ useHostEnvironment: () => 'env-a' }));
vi.mock('../../hooks/useContainers', () => ({ useCreateContainer: () => ({ mutate: state.mutate }) }));
vi.mock('../../hooks/useComputeNetworks', () => ({ useComputeNetworks: () => ({ data: [] }) }));
vi.mock('../../hooks/useVaultSecrets', () => ({ useVaultSecrets: () => ({ data: [] }) }));
vi.mock('../../hooks/useRegistries', () => ({
  useRegistries: (enabled: boolean) => ({ data: enabled ? state.registries : [] }),
}));
vi.mock('@resources/hooks/usePermissionGate', () => ({
  usePermissionGate: (key: string) =>
    state.denied.has(key) ? { allowed: false, reason: `Requires ${key}` } : { allowed: true, reason: undefined },
}));

const REGISTRIES = [
  { id: 'reg-hub', name: 'Docker Hub', url: 'https://index.docker.io/v1/' },
  { id: 'reg-gh', name: 'GitHub', url: 'https://ghcr.io' },
];

function body() {
  return state.mutate.mock.calls[0]?.[0];
}

function source(): Container {
  return {
    id: 'ct-old',
    environmentId: 'env-a',
    name: 'web',
    state: 'running',
    hostAvailable: true,
    poolId: 'pool-1',
    poolBackend: 'zfs',
    poolTarget: 'tank/ct',
    rootfsPath: '/tank/ct/web',
    initSystem: 'none',
    ociImage: 'ghcr.io/acme/app:1.2',
    ociDigest: 'sha256:abc',
    privileged: false,
    nesting: false,
    limits: { memoryMaxBytes: 1024 * 1024 * 1024, cpuMax: '300000 100000', pidsMax: 512, swapMaxBytes: 0 },
    autostart: false,
    autostartOrder: 0,
    autostartDelaySeconds: 0,
    isTemplate: false,
    createdAt: '',
    updatedAt: '',
  };
}

function deepFreeze<T>(value: T): T {
  if (value && typeof value === 'object') {
    Object.values(value).forEach(deepFreeze);
    Object.freeze(value);
  }
  return value;
}

describe('stored registry login on the OCI source', () => {
  beforeEach(() => {
    state.mutate.mockClear();
    state.denied.clear();
    state.registries = REGISTRIES;
  });

  it('sends the registry id, never with a vault secret beside it', () => {
    const hook = renderHook(() => useCreateContainerForm([{ id: 'env-a', name: 'a' }], vi.fn()));
    act(() => {
      hook.result.current.setSourceKind('oci');
      hook.result.current.setOciImage('ghcr.io/acme/app:1.2');
      hook.result.current.setRegistrySecret('acme-pull');
      hook.result.current.setRegistryId('reg-gh');
    });
    act(() => hook.result.current.submit());
    expect(body().oci).toEqual({ image: 'ghcr.io/acme/app:1.2', registryId: 'reg-gh', registrySecret: undefined });

    state.mutate.mockClear();
    act(() => hook.result.current.setRegistrySecret('acme-pull'));
    act(() => hook.result.current.submit());
    expect(body().oci).toEqual({ image: 'ghcr.io/acme/app:1.2', registrySecret: 'acme-pull', registryId: undefined });
  });

  it('disables the registry picker and names registry.view when it is missing', () => {
    state.denied.add('registry.view');
    const hook = renderHook(() => useCreateContainerForm([{ id: 'env-a', name: 'a' }], vi.fn()));
    render(<OciSourceFields form={hook.result.current} />);
    expect(screen.getByRole('button', { name: 'Stored registry login' })).toBeDisabled();
    expect(screen.getByText('Requires registry.view')).toBeInTheDocument();
  });
});

describe('New container from this image', () => {
  beforeEach(() => {
    state.mutate.mockClear();
    state.registries = REGISTRIES;
  });

  it('pre-fills a separate create from the source and leaves the source untouched', () => {
    const old = deepFreeze(source());
    const prefill = prefillFromContainer(old, REGISTRIES);
    expect(prefill).toMatchObject({
      environmentId: 'env-a',
      ociImage: 'ghcr.io/acme/app:1.2',
      registryId: 'reg-gh',
      poolId: 'pool-1',
      memoryMb: 1024,
      cpuMax: '300000 100000',
      pidsMax: 512,
    });

    const hook = renderHook(() => useCreateContainerForm([{ id: 'env-a', name: 'a' }], vi.fn(), prefill));
    expect(hook.result.current.ctName).toBe('');
    act(() => hook.result.current.setCtName('web-new'));
    act(() => hook.result.current.submit());
    expect(state.mutate).toHaveBeenCalledTimes(1);
    const sent = body();
    expect(sent.name).toBe('web-new');
    expect(sent.oci).toEqual({ image: 'ghcr.io/acme/app:1.2', registryId: 'reg-gh', registrySecret: undefined });
    expect(sent.poolId).toBe('pool-1');
    expect(sent.limits).toMatchObject({ memoryMaxBytes: 1024 * 1024 * 1024, cpuMax: '300000 100000', pidsMax: 512 });
    expect(JSON.stringify(sent)).not.toContain('ct-old');
    expect(old).toEqual(source());
  });

  it('picks no registry when none or several serve the image host', () => {
    expect(prefillFromContainer(source(), []).registryId).toBe('');
    const twice = [...REGISTRIES, { id: 'reg-gh2', name: 'GitHub 2', url: 'ghcr.io' }];
    expect(prefillFromContainer(source(), twice).registryId).toBe('');
    const hub = { ...source(), ociImage: 'alpine:3.20' };
    expect(prefillFromContainer(hub, REGISTRIES).registryId).toBe('reg-hub');
  });
});

describe('registry prefill when the list arrives late', () => {
  beforeEach(() => state.mutate.mockClear());

  function open(registryId: string) {
    const prefill = { ...prefillFromContainer(source(), REGISTRIES), registryId };
    return renderHook(
      ({ id }) => useCreateContainerForm([{ id: 'env-a', name: 'a' }], vi.fn(), { ...prefill, registryId: id }),
      { initialProps: { id: registryId } },
    );
  }

  it('adopts the single match once the registry list has loaded', () => {
    expect(prefillFromContainer(source(), []).registryId).toBe('');
    const hook = open('');
    expect(hook.result.current.registryId).toBe('');
    hook.rerender({ id: prefillFromContainer(source(), REGISTRIES).registryId });
    expect(hook.result.current.registryId).toBe('reg-gh');
  });

  it('never overrides a login the operator chose meanwhile', () => {
    const hook = open('');
    act(() => hook.result.current.setRegistryId('reg-hub'));
    hook.rerender({ id: 'reg-gh' });
    expect(hook.result.current.registryId).toBe('reg-hub');
    act(() => hook.result.current.setRegistryId(''));
    hook.rerender({ id: 'reg-gh' });
    expect(hook.result.current.registryId).toBe('');
  });

  it('shows the environment name on the summary, not its id', () => {
    const hook = renderHook(() => useCreateContainerForm([{ id: 'env-a', name: 'Homelab 01' }], vi.fn()));
    render(<SummaryStep form={hook.result.current} />);
    expect(screen.getByText('Homelab 01')).toBeInTheDocument();
    expect(screen.queryByText('env-a')).not.toBeInTheDocument();
  });
});
