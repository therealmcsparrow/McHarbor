// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it, vi } from 'vitest';
import { createModuleRegistry } from '@core/module/registry';
import { defineModule } from '@core/module/defineModule';
import type { NodeDefinition } from '../types';
import { allNodeDefinitions, builtinNodeDefinition, loadNodeCatalogue } from './catalogue';

const def = (key: string, category = 'action'): NodeDefinition => ({
  key,
  label: key,
  category,
  description: '',
  icon: 'puzzle',
  configSchema: [],
  inputPorts: [],
  outputPorts: ['output'],
});

describe('node catalogue', () => {
  it('knows nothing until a module declared catalogue is loaded, then serves it from the registry', async () => {
    const load = vi.fn(async () => [def('zz-late', 'logic'), def('aa-first', 'trigger')]);
    const registry = createModuleRegistry();
    expect(builtinNodeDefinition('aa-first')).toBeUndefined();
    registry.add(defineModule({ id: 'probe', nodes: [{ load }] }));
    await loadNodeCatalogue(registry);
    await loadNodeCatalogue(registry);
    expect(load).toHaveBeenCalledTimes(1);
    expect(builtinNodeDefinition('aa-first')?.category).toBe('trigger');
    expect(allNodeDefinitions([]).map((d) => d.key)).toEqual(['aa-first', 'zz-late']);
  });

  it('lets a custom node join but never shadow a built-in', () => {
    const shadow = { ...def('aa-first', 'trigger'), label: 'impostor' };
    const merged = allNodeDefinitions([shadow, def('custom-one', 'integration')]);
    expect(merged.map((d) => d.key)).toEqual(['aa-first', 'zz-late', 'custom-one']);
    expect(merged.find((d) => d.key === 'aa-first')?.label).toBe('aa-first');
  });

  it('is empty, not broken, when no module declares a catalogue', async () => {
    await expect(loadNodeCatalogue(createModuleRegistry())).resolves.toBeUndefined();
  });
});
