// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { NodeDefinition } from '@modules/workflows/types';

export const range: NodeDefinition = {
  key: 'range',
  label: 'Range',
  category: 'logic',
  description: 'Read an array property and attach range metadata',
  icon: 'IconLayoutList',
  configSchema: [
    {
      key: 'property',
      label: 'Property',
      type: 'expression',
      required: false,
      default: 'payload',
    },
  ],
  inputPorts: ['input'],
  // Splits like Loop (splitMessagesForPath): one message per array item on `output`,
  // each with `parts`. A value that is not an array passes through as one message.
  outputPorts: ['output', 'error'],
};
