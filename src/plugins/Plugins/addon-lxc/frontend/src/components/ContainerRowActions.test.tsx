// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import { RowActions } from './ContainerRowActions';
import type { Container } from '../types';

vi.mock('@resources/hooks/usePermissionGate', () => ({
  usePermissionGate: () => ({ allowed: true, denied: false, reason: '' }),
}));

function container(state: Container['state']): Container {
  // Only the fields RowActions reads matter; the rest satisfy the type.
  return {
    id: 'ct1',
    name: 'web',
    state,
    hostAvailable: true,
    isTemplate: false,
  } as Container;
}

// DataGridRow calls onRowClick for every click inside the <tr>, which is the
// bubbling these buttons have to stop.
function mount(state: Container['state']) {
  const onRow = vi.fn();
  const onOpen = vi.fn();
  const onAction = vi.fn();
  render(
    <TooltipProvider>
      <table>
        <tbody>
          <tr onClick={onRow}>
            <td>
              <RowActions container={container(state)} busy={false} onOpen={onOpen} onAction={onAction} />
            </td>
          </tr>
        </tbody>
      </table>
    </TooltipProvider>,
  );
  return { onRow, onOpen, onAction };
}

describe('container RowActions', () => {
  beforeEach(() => vi.clearAllMocks());

  it('shuts down and freezes a running container without opening it', async () => {
    const user = userEvent.setup();
    const { onRow, onAction } = mount('running');

    await user.click(screen.getByRole('button', { name: 'Shut down' }));
    await user.click(screen.getByRole('button', { name: 'Freeze' }));

    expect(onAction).toHaveBeenNthCalledWith(1, 'shutdown');
    expect(onAction).toHaveBeenNthCalledWith(2, 'freeze');
    expect(onRow).not.toHaveBeenCalled();
  });

  it('starts a stopped container without opening it', async () => {
    const user = userEvent.setup();
    const { onRow, onAction } = mount('stopped');

    await user.click(screen.getByRole('button', { name: 'Start' }));

    expect(onAction).toHaveBeenCalledWith('start');
    expect(onRow).not.toHaveBeenCalled();
  });

  it('opens the console once, not once for the button and again for the row', async () => {
    const user = userEvent.setup();
    const { onRow, onOpen } = mount('running');

    await user.click(screen.getByRole('button', { name: 'Console' }));

    expect(onOpen).toHaveBeenCalledTimes(1);
    expect(onRow).not.toHaveBeenCalled();
  });
});
