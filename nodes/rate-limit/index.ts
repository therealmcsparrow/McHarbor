// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { NodeDefinition } from '@modules/workflows/types';

export const rateLimit: NodeDefinition = {
  key: 'rate-limit',
  label: 'Rate Limit',
  category: 'logic',
  description: 'Throttle workflow throughput with a simple rate policy',
  icon: 'IconHourglass',
  configSchema: [
    {
      // A message over the limit is dropped, not queued. The window lives in workflow_kv
      // per workflow and node, so it spans runs; 0 here or in Window turns it off.
      key: 'limit',
      label: 'Limit',
      type: 'number',
      required: false,
      default: 10,
    },
    {
      key: 'window_seconds',
      label: 'Window (seconds)',
      type: 'number',
      required: false,
      default: 60,
    },
  ],
  inputPorts: ['input'],
  outputPorts: ['output'],
};
