// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export type FieldKind = 'string' | 'secret' | 'int' | 'bool' | 'json' | 'select';

export type FieldDecl = {
  key: string;
  label: string;
  kind: FieldKind;
  required?: boolean;
  help?: string;
  defaultValue?: string;
  placeholder?: string;
  max?: number;
  min?: number;
  wide?: boolean;
};

export const FIELDS: FieldDecl[] = [
  { key: 'name', label: 'config.name.label', kind: 'string', required: true },
  {
    key: 'instance_url',
    label: 'config.instance_url.label',
    kind: 'string',
    required: true,
    help: 'config.instance_url.help',
    placeholder: 'https://eu1-smax.saas.microfocus.com',
  },
  {
    key: 'tenant_id',
    label: 'config.tenant_id.label',
    kind: 'string',
    required: true,
    help: 'config.tenant_id.help',
    placeholder: '100000002',
  },
  {
    key: 'username',
    label: 'config.username.label',
    kind: 'string',
    required: true,
    help: 'config.username.help',
    placeholder: 'mcharbor.integration',
  },
  { key: 'password', label: 'config.password.label', kind: 'secret', required: true, help: 'config.password.help' },
  {
    key: 'external_system',
    label: 'config.external_system.label',
    kind: 'string',
    required: true,
    help: 'config.external_system.help',
    placeholder: 'McHarbor',
  },
  {
    key: 'service_id',
    label: 'config.service_id.label',
    kind: 'string',
    required: true,
    help: 'config.service_id.help',
    placeholder: '11639',
  },
  {
    key: 'default_assignment_group',
    label: 'config.default_assignment_group.label',
    kind: 'string',
    help: 'config.default_assignment_group.help',
  },
  {
    key: 'completion_code',
    label: 'config.completion_code.label',
    kind: 'string',
    required: true,
    help: 'config.completion_code.help',
    placeholder: 'NoFaultFound',
  },
  {
    key: 'resolve_phase',
    label: 'config.resolve_phase.label',
    kind: 'select',
    help: 'config.resolve_phase.help',
    defaultValue: 'Review',
  },
  {
    key: 'poll_interval_minutes',
    label: 'config.poll_interval_minutes.label',
    kind: 'int',
    help: 'config.poll_interval_minutes.help',
    defaultValue: '5',
    max: 60,
  },
  {
    key: 'dedup_lookback_hours',
    label: 'config.dedup_lookback_hours.label',
    kind: 'int',
    help: 'config.dedup_lookback_hours.help',
    defaultValue: '24',
    min: 1,
    max: 168,
  },
  {
    key: 'update_on_repeat',
    label: 'config.update_on_repeat.label',
    kind: 'bool',
    help: 'config.update_on_repeat.help',
    defaultValue: 'true',
  },
  {
    key: 'severity_map',
    label: 'config.severity_map.label',
    kind: 'json',
    help: 'config.severity_map.help',
    placeholder: '{"critical":{"ImpactScope":"Enterprise","Urgency":"TotalLossOfService"}}',
    wide: true,
  },
];
