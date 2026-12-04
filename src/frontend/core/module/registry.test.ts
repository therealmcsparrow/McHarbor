// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { IconBox } from '@tabler/icons-react';
import { describe, expect, it } from 'vitest';
import { defineModule } from './defineModule';
import { createModuleRegistry, DuplicateModuleError } from './registry';

const Noop = () => null;

describe('module registry', () => {
  it('is valid empty: every read returns an empty list', () => {
    const registry = createModuleRegistry();
    expect(registry.modules()).toEqual([]);
    expect(registry.routes('app')).toEqual([]);
    expect(registry.nav('operate')).toEqual([]);
    expect(registry.commands()).toEqual([]);
    expect(registry.slot('app.banner')).toEqual([]);
  });

  it('orders nav items by declared order, then module id, then declaration order', () => {
    const registry = createModuleRegistry();
    registry.add(
      defineModule({
        id: 'zeta',
        nav: [
          { section: 'operate', order: 10, to: '/z1', labelKey: 'z1', icon: IconBox },
          { section: 'operate', order: 10, to: '/z2', labelKey: 'z2', icon: IconBox },
        ],
      }),
      defineModule({
        id: 'alpha',
        nav: [
          { section: 'operate', order: 20, to: '/a', labelKey: 'a', icon: IconBox, permission: 'a.view' },
          { section: 'operate', order: 10, to: '/a0', labelKey: 'a0', icon: IconBox },
          { section: 'docker', order: 1, to: '/elsewhere', labelKey: 'x', icon: IconBox },
        ],
      }),
    );
    expect(registry.nav('operate').map((n) => n.to)).toEqual(['/a0', '/z1', '/z2', '/a']);
    // The section and order are placement, not part of the item the sidebar renders.
    expect(registry.nav('operate')[3]).toEqual({ to: '/a', labelKey: 'a', icon: IconBox, permission: 'a.view' });
  });

  it('orders slot contributions the same way and keeps the first of a duplicated id', () => {
    const registry = createModuleRegistry();
    registry.add(
      defineModule({ id: 'b', slots: { 'app.banner': [{ id: 'late', order: 30, component: Noop }] } }),
      defineModule({
        id: 'a',
        slots: {
          'app.banner': [
            { id: 'first', order: 10, component: Noop },
            { id: 'late', order: 40, component: Noop },
          ],
        },
      }),
    );
    expect(registry.slot('app.banner').map((c) => `${c.id}@${c.order}`)).toEqual(['first@10', 'late@30']);
  });

  it('keeps each module’s route declaration order and filters by mount point', () => {
    const registry = createModuleRegistry();
    registry.add(
      defineModule({
        id: 'm',
        routes: [
          { path: 'b', page: Noop },
          { path: '/root', page: Noop, mount: 'root' },
          { path: 'a', page: Noop },
        ],
      }),
    );
    expect(registry.routes('app').map((r) => r.path)).toEqual(['b', 'a']);
    expect(registry.routes('root').map((r) => r.path)).toEqual(['/root']);
    expect(registry.routes('auth')).toEqual([]);
  });

  it('refuses a module id declared twice with a named error', () => {
    const registry = createModuleRegistry();
    registry.add(defineModule({ id: 'twice' }));
    expect(() => registry.add(defineModule({ id: 'twice' }))).toThrow(DuplicateModuleError);
    expect(() => registry.add(defineModule({ id: 'twice' }))).toThrow('module "twice" is declared twice');
  });

  it('merges a runtime contribution by order and notifies subscribers until it is removed', () => {
    const registry = createModuleRegistry();
    registry.add(
      defineModule({
        id: 'host',
        slots: {
          'app.pluginBridge': [
            { id: 'one', order: 10, component: Noop },
            { id: 'three', order: 30, component: Noop },
          ],
        },
      }),
    );
    let notified = 0;
    registry.subscribe(() => {
      notified += 1;
    });
    const remove = registry.contribute('app.pluginBridge', { id: 'two', order: 20, component: Noop });
    expect(registry.slot('app.pluginBridge').map((c) => c.id)).toEqual(['one', 'two', 'three']);
    remove();
    expect(registry.slot('app.pluginBridge').map((c) => c.id)).toEqual(['one', 'three']);
    expect(notified).toBe(2);
  });
});
