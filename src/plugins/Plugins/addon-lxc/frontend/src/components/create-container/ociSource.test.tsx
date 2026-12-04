// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useCreateContainerForm } from './useCreateContainerForm';

const state = vi.hoisted(() => ({ mutate: vi.fn() }));


vi.mock('../../hooks/useHostEnvironment', () => ({ useHostEnvironment: () => 'env-a' }));
vi.mock('../../hooks/useContainers', () => ({ useCreateContainer: () => ({ mutate: state.mutate }) }));
vi.mock('../../hooks/useComputeNetworks', () => ({ useComputeNetworks: () => ({ data: [] }) }));

function form(onCreated = vi.fn()) {
  return renderHook(() => useCreateContainerForm([{ id: 'env-a', name: 'a' }], onCreated));
}

function body() {
  return state.mutate.mock.calls[0]?.[0];
}

describe('OCI source on the create wizard', () => {
  beforeEach(() => state.mutate.mockClear());

  it('sends the image reference and the secret name, and no cached image id', () => {
    const hook = form();
    act(() => {
      hook.result.current.setImageId('img-left-over');
      hook.result.current.setSourceKind('oci');
      hook.result.current.setOciImage(' ghcr.io/acme/app:1.2 ');
      hook.result.current.setRegistrySecret('acme-pull');
    });
    act(() => hook.result.current.submit());
    expect(body().oci).toEqual({ image: 'ghcr.io/acme/app:1.2', registrySecret: 'acme-pull' });
    expect(body().imageId).toBeUndefined();
  });

  it('sends no secret for a public image and no oci block for a cached image', () => {
    const hook = form();
    act(() => {
      hook.result.current.setSourceKind('oci');
      hook.result.current.setOciImage('alpine:3.20');
    });
    act(() => hook.result.current.submit());
    expect(body().oci).toEqual({ image: 'alpine:3.20', registrySecret: undefined });

    state.mutate.mockClear();
    act(() => {
      hook.result.current.setSourceKind('image');
      hook.result.current.setImageId('img-1');
    });
    act(() => hook.result.current.submit());
    expect(body().oci).toBeUndefined();
    expect(body().imageId).toBe('img-1');
  });

  it('is not ready until the chosen source is filled in', () => {
    const hook = form();
    expect(hook.result.current.sourceReady).toBe(false);
    act(() => hook.result.current.setSourceKind('oci'));
    expect(hook.result.current.sourceReady).toBe(false);
    act(() => hook.result.current.setOciImage('alpine'));
    expect(hook.result.current.sourceReady).toBe(true);
  });
});

describe('create warnings', () => {
  beforeEach(() => state.mutate.mockReset());

  it('holds the dialog open with the warnings instead of navigating away', () => {
    const onCreated = vi.fn();
    state.mutate.mockImplementation((_body, options) =>
      options?.onSuccess({ id: 'ct-1', warnings: [{ code: 'no_shell' }] }),
    );
    const hook = form(onCreated);
    act(() => {
      hook.result.current.setSourceKind('oci');
      hook.result.current.setOciImage('alpine');
    });
    act(() => hook.result.current.submit());
    expect(onCreated).not.toHaveBeenCalled();
    expect(hook.result.current.warned?.warnings).toEqual([{ code: 'no_shell' }]);
  });

  it('navigates straight away when there is nothing to report', () => {
    const onCreated = vi.fn();
    state.mutate.mockImplementation((_body, options) => options?.onSuccess({ id: 'ct-2' }));
    const hook = form(onCreated);
    act(() => {
      hook.result.current.setSourceKind('oci');
      hook.result.current.setOciImage('alpine');
    });
    act(() => hook.result.current.submit());
    expect(onCreated).toHaveBeenCalledWith('ct-2');
    expect(hook.result.current.warned).toBeNull();
  });
});
