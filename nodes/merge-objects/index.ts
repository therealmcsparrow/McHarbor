// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { NodeDefinition } from '@modules/workflows/types';

export const mergeObjects: NodeDefinition = {
  key: 'merge-objects',
  label: 'Merge Objects',
  category: 'utility',
  description: 'Merge multiple source objects into one output',
  icon: 'IconArrowMergeBoth',
  configSchema: [
    {
      // Each entry is a msg path. Later sources overwrite earlier keys, and a path that
      // is missing or not an object is skipped without an error.
      key: 'sources',
      label: 'Sources',
      type: 'multiselect',
      allowCustom: true,
      required: true,
    },
    {
      key: 'output_property',
      label: 'Output Property',
      type: 'expression',
      required: false,
      default: 'payload',
    },
  ],
  inputPorts: ['input'],
  outputPorts: ['output'],
};
