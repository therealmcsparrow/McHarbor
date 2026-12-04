// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { NodeDefinition } from '@modules/workflows/types';

export const ping: NodeDefinition = {
  key: 'ping',
  label: 'Ping',
  category: 'integration',
  description: 'Check whether a host is reachable over TCP',
  icon: 'IconWifi',
  configSchema: [
    {
      // executePing dials port 80, then 443, so a host listening on neither reads as
      // unreachable, and a value that already carries a port breaks the dial.
      key: 'host',
      label: 'Host',
      type: 'text',
      required: true,
    },
    {
      key: 'timeout',
      label: 'Timeout (seconds)',
      type: 'number',
      required: false,
      default: 5,
    },
  ],
  inputPorts: ['input'],
  outputPorts: ['output', 'error'],
};
