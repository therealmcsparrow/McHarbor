// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { act, renderHook, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CreateVMData } from '../../../plugins/Plugins/addon-kvm/frontend/src/hooks/useCreateVMData';
import type { CreateVMFields } from '../../../plugins/Plugins/addon-kvm/frontend/src/hooks/useCreateVMFields';
import { useCreateVMSubmit } from '../../../plugins/Plugins/addon-kvm/frontend/src/hooks/useCreateVMSubmit';
import { createTestQueryClient } from '../render';
import { server } from '../server';

const calls = vi.fn();

async function create(source: string, startAfterCreate: boolean) {
  const fields = {
    environmentId: 'env-1',
    nameValue: 'web',
    source,
    startAfterCreate,
    hostname: '',
    username: '',
    sshKeys: '',
    sshKeySecrets: [],
    template: { id: 'tpl-1' },
  } as unknown as CreateVMFields;
  const data = {
    pool: { id: 'pool-1', backend: 'dir', target: '/data' },
    network: { id: 'net-1', bridge: 'br0' },
  } as unknown as CreateVMData;
  const onCreated = vi.fn();
  const client = createTestQueryClient();
  const { result } = renderHook(() => useCreateVMSubmit(fields, data, onCreated), {
    wrapper: ({ children }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
  });
  await act(() => result.current.submit());
  await waitFor(() => expect(onCreated).toHaveBeenCalledWith('vm-1'));
}

describe('addon-kvm create and start', () => {
  beforeEach(() => {
    calls.mockReset();
    const made = () => HttpResponse.json({ success: true, data: { id: 'vm-1' } }, { status: 201 });
    server.use(
      http.post('*/api/vms', async ({ request }) => {
        calls('create', await request.json());
        return made();
      }),
      http.post('*/api/vms/tpl-1/clone', made),
      http.post('*/api/vms/vm-1/start', () => {
        calls('start');
        return HttpResponse.json({ success: true, data: null });
      }),
    );
  });

  it.each(['image', 'iso', 'blank', 'template'])('starts the new machine made from: %s', async (source) => {
    await create(source, true);
    await waitFor(() => expect(calls).toHaveBeenCalledWith('start'));
  });

  it('leaves the machine off when the switch is off, and never turns on start with the host', async () => {
    await create('blank', false);
    await create('blank', true);
    await waitFor(() => expect(calls).toHaveBeenCalledWith('start'));
    expect(calls.mock.calls.filter(([name]) => name === 'start')).toHaveLength(1);
    for (const [, body] of calls.mock.calls.filter(([name]) => name === 'create')) {
      expect(body).not.toHaveProperty('autostart');
    }
  });
});
