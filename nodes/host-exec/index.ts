// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { NodeDefinition } from '@modules/workflows/types';

export const hostExec: NodeDefinition = {
  key: 'host-exec',
  label: 'Host Exec',
  category: 'action',
  description: 'Run a host command through a temporary container',
  icon: 'IconTerminal2',
  configSchema: [
    {
      key: 'environment',
      label: 'Environment',
      type: 'environment-select',
      required: true,
    },
    // Runs with `sh -c` in an alpine:3.20 container that shares only the host PID namespace
    // (hostExecHostConfig): host processes are visible, the host filesystem is not.
    {
      key: 'command',
      label: 'Command',
      type: 'textarea',
      required: true,
    },
    // executeHostExec clamps this to 1..300.
    {
      key: 'timeout',
      label: 'Timeout (seconds)',
      type: 'number',
      required: false,
      default: 30,
    },
  ],
  inputPorts: ['input'],
  outputPorts: ['output', 'error'],
};
