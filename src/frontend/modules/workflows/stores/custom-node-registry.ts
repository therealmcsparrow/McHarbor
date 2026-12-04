// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { create } from 'zustand';
import type { NodeDefinition } from '../types';

type CustomNodeRegistryState = {
  // Two writers share this list: useCustomNodeSync (goja nodes) and usePluginNodes
  // (`plugin:<slug>:<key>`). Each replaces only its own entries and keeps the other's.
  customNodes: NodeDefinition[];
  setCustomNodes: (nodes: NodeDefinition[]) => void;
};

export const useCustomNodeRegistry = create<CustomNodeRegistryState>((set) => ({
  customNodes: [],
  setCustomNodes: (nodes) => set({ customNodes: nodes }),
}));
