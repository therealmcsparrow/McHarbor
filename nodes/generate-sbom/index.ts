// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { NodeDefinition } from '@modules/workflows/types';

export const generateSbom: NodeDefinition = {
  key: 'generate-sbom',
  label: 'Generate SBOM',
  category: 'action',
  description: 'Generate and store a software bill of materials for a container image',
  icon: 'IconFileText',
  configSchema: [
    {
      key: 'environment',
      label: 'Environment',
      type: 'environment-select',
      required: true,
    },
    {
      key: 'image',
      label: 'Image',
      type: 'image-select',
      allowCustom: true,
      required: true,
    },
    {
      key: 'format',
      label: 'Format',
      type: 'select',
      required: false,
      default: 'cyclonedx',
      options: [
        { value: 'cyclonedx', label: 'CycloneDX' },
        { value: 'spdx', label: 'SPDX' },
      ],
    },
  ],
  inputPorts: ['input'],
  outputPorts: ['output', 'error'],
};
