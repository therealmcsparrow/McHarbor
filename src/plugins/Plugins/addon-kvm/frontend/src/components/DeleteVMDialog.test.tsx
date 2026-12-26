// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import type { VM } from '../types';
import { DeleteVMDialog } from './DeleteVMDialog';

const gate = vi.hoisted(() => ({ current: { allowed: true, denied: false, reason: '' } }));
vi.mock('@resources/hooks/usePermissionGate', () => ({ usePermissionGate: () => gate.current }));

const vm = { id: 'vm-1', name: 'web', state: 'stopped', disks: [] as VM['disks'] } as VM;

type Reply = { status: number; body: unknown };
const ok = (data: unknown): Reply => ({ status: 200, body: { success: true, data } });
const missing: Reply = { status: 404, body: { success: false, error: 'Virtual machine not found' } };

let guest: Reply;
let answerDelete: () => Promise<Reply>;
let deletes: number;

beforeEach(() => {
  gate.current = { allowed: true, denied: false, reason: '' };
  guest = ok({ ...vm, state: 'deleting' });
  answerDelete = async () => ok(null);
  deletes = 0;
  vi.stubGlobal(
    'fetch',
    vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
      let reply = guest;
      if (init?.method === 'DELETE') {
        deletes += 1;
        reply = await answerDelete();
      }
      return new Response(JSON.stringify(reply.body), {
        status: reply.status,
        headers: { 'content-type': 'application/json' },
      });
    }),
  );
});

afterEach(() => vi.unstubAllGlobals());

function open() {
  const onClose = vi.fn();
  const onDeleted = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient()}>
      <TooltipProvider>
        <DeleteVMDialog vm={vm} onClose={onClose} onDeleted={onDeleted} />
      </TooltipProvider>
    </QueryClientProvider>,
  );
  return { onClose, onDeleted };
}

const submit = () => screen.getByRole('button', { name: 'Delete' });

describe('deleting a virtual machine', () => {
  it('sends nothing until it is confirmed', () => {
    open();
    expect(deletes).toBe(0);
  });

  it('closes by itself once the guest is gone', async () => {
    guest = missing;
    const { onClose, onDeleted } = open();
    await userEvent.click(submit());
    await waitFor(() => expect(onDeleted).toHaveBeenCalledTimes(1));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('stays open while the host is still removing it', async () => {
    const { onClose } = open();
    guest = ok({ ...vm, state: 'deleting', deleteProgress: { percent: 40, step: 'disks' } });
    await userEvent.click(submit());
    expect(await screen.findByText(/40%/)).toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
  });

  it('says why when the host could not remove it, and offers Delete again', async () => {
    guest = ok({ ...vm, state: 'stopped', lastError: 'volume web.qcow2 is in use' });
    const { onClose } = open();
    await userEvent.click(submit());
    expect(await screen.findByText('volume web.qcow2 is in use')).toBeInTheDocument();
    expect(submit()).toBeEnabled();
    expect(onClose).not.toHaveBeenCalled();
  });

  it('returns to the form when the request is refused', async () => {
    answerDelete = async () => ({ status: 409, body: { success: false, error: 'A linked clone still uses it' } });
    const { onClose } = open();
    await userEvent.click(submit());
    await waitFor(() => expect(deletes).toBe(1));
    await waitFor(() => expect(submit()).toBeEnabled());
    expect(onClose).not.toHaveBeenCalled();
  });

  it('sends one request on a double click', async () => {
    let release: (reply: Reply) => void = () => {};
    answerDelete = () => new Promise((resolve) => (release = resolve));
    open();
    await userEvent.dblClick(submit());
    expect(deletes).toBe(1);
    release(ok(null));
  });

  it('is disabled without the permission', () => {
    gate.current = { allowed: false, denied: true, reason: 'Requires vm.delete' };
    open();
    const button = submit();
    expect(button.hasAttribute('disabled') || button.getAttribute('aria-disabled') === 'true').toBe(true);
  });
});
