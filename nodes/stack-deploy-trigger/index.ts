// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { NodeDefinition } from '@modules/workflows/types';

export const stackDeployTrigger: NodeDefinition = {
  key: 'stack-deploy-trigger',
  label: 'Stack Deploy',
  category: 'trigger',
  description: 'Start when a stack deploy starts, succeeds or fails',
  icon: 'IconRocket',
  configSchema: [
    {
      key: 'phase',
      label: 'Phase',
      type: 'select',
      required: false,
      default: 'deployed',
      options: [
        { value: 'started', label: 'Started' },
        { value: 'deployed', label: 'Deployed' },
        { value: 'failed', label: 'Failed' },
      ],
    },
    {
      // Optional on purpose: StackDeployMatches treats an empty stack or environment as any.
      key: 'stack',
      label: 'Stack name',
      type: 'text',
      required: false,
    },
    {
      key: 'environment',
      label: 'Environment',
      type: 'environment-select',
      required: false,
    },
  ],
  inputPorts: [],
  outputPorts: ['output'],
};
