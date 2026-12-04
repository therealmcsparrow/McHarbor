// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { act, render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { Button } from '@resources/components/ui/Button';
import type { PermissionGate } from '@resources/hooks/usePermissionGate';
import { grantPermissions } from '../../test/permissions';
import { defineModule } from './defineModule';
import { createModuleRegistry } from './registry';
import { Slot } from './Slot';

declare module './types' {
  interface SlotMap {
    'test.actions': Record<string, never>;
    'test.region': { label: string };
  }
}

function Banner({ label }: { label: string }) {
  return <p>banner:{label}</p>;
}

function OtherBanner({ label }: { label: string }) {
  return <p>other:{label}</p>;
}

function PruneAction({ gate }: { gate: PermissionGate }) {
  return (
    <Button disabled={gate.denied} title={gate.reason || undefined}>
      prune
    </Button>
  );
}

describe('<Slot>', () => {
  it('renders nothing for a slot no module fills', () => {
    const { container } = render(<Slot name="app.banner" registry={createModuleRegistry()} />);
    expect(container.innerHTML).toBe('');
  });

  it('renders contributions in registry order with the slot’s props', () => {
    const registry = createModuleRegistry();
    registry.add(
      defineModule({ id: 'b', slots: { 'test.region': [{ id: 'second', order: 20, component: Banner }] } }),
      defineModule({ id: 'a', slots: { 'test.region': [{ id: 'first', order: 10, component: OtherBanner }] } }),
    );
    render(<Slot name="test.region" registry={registry} props={{ label: 'x' }} />);
    expect(screen.getAllByText(/:x$/).map((n) => n.textContent)).toEqual(['other:x', 'banner:x']);
  });

  it('hides a denied contribution in a region slot', () => {
    grantPermissions(['volumes.view']);
    const registry = createModuleRegistry();
    registry.add(
      defineModule({
        id: 'm',
        slots: {
          'test.region': [
            { id: 'open', component: Banner },
            { id: 'gated', component: OtherBanner, permission: 'volumes.delete' },
          ],
        },
      }),
    );
    render(<Slot name="test.region" registry={registry} props={{ label: 'y' }} />);
    expect(screen.getByText('banner:y')).toBeInTheDocument();
    expect(screen.queryByText('other:y')).toBeNull();
  });

  it('renders a denied action disabled with the missing key named, never hidden', () => {
    grantPermissions([]);
    const registry = createModuleRegistry();
    registry.add(
      defineModule({
        id: 'm',
        slots: { 'test.actions': [{ id: 'prune', component: PruneAction, permission: 'volumes.delete' }] },
      }),
    );
    render(<Slot name="test.actions" registry={registry} />);
    const button = screen.getByRole('button', { name: 'prune' });
    expect(button).toBeDisabled();
    expect(button).toHaveAttribute('title', 'Requires the volumes.delete permission');
  });

  it('enables the action once the key is granted', () => {
    grantPermissions(['volumes.delete']);
    const registry = createModuleRegistry();
    registry.add(
      defineModule({
        id: 'm',
        slots: { 'test.actions': [{ id: 'prune', component: PruneAction, permission: 'volumes.delete' }] },
      }),
    );
    render(<Slot name="test.actions" registry={registry} />);
    expect(screen.getByRole('button', { name: 'prune' })).toBeEnabled();
  });

  it('picks up a runtime contribution (a plugin bridge) after mount and drops it on removal', () => {
    const registry = createModuleRegistry();
    registry.add(
      defineModule({ id: 'host', slots: { 'test.region': [{ id: 'host', order: 10, component: Banner }] } }),
    );
    render(<Slot name="test.region" registry={registry} props={{ label: 'z' }} />);
    let remove = () => {};
    act(() => {
      remove = registry.contribute('test.region', { id: 'plugin', order: 5, component: OtherBanner }, 'plugin:acme');
    });
    expect(screen.getAllByText(/:z$/).map((n) => n.textContent)).toEqual(['other:z', 'banner:z']);
    act(() => remove());
    expect(screen.queryByText('other:z')).toBeNull();
  });
});
