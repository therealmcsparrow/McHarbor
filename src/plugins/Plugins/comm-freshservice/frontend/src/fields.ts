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
  wide?: boolean;
  onlyWhen?: { key: string; equals: string };
};

export const FIELDS: FieldDecl[] = [
  { key: 'name', label: 'config.name.label', kind: 'string', required: true },
  {
    key: 'instance_url',
    label: 'config.instance_url.label',
    kind: 'string',
    required: true,
    help: 'config.instance_url.help',
    placeholder: 'https://acme.freshservice.com',
  },
  { key: 'api_key', label: 'config.api_key.label', kind: 'secret', required: true, help: 'config.api_key.help' },
  {
    key: 'requester_email',
    label: 'config.requester_email.label',
    kind: 'string',
    required: true,
    help: 'config.requester_email.help',
    placeholder: 'mcharbor@example.com',
  },
  { key: 'default_assignment_group', label: 'config.default_assignment_group.label', kind: 'string', help: 'config.default_assignment_group.help' },
  { key: 'category', label: 'config.category.label', kind: 'string' },
  { key: 'source_id', label: 'config.source_id.label', kind: 'int', help: 'config.source_id.help', defaultValue: '2' },
  {
    key: 'correlation_mode',
    label: 'config.correlation_mode.label',
    kind: 'select',
    help: 'config.correlation_mode.help',
    defaultValue: 'tag',
  },
  {
    key: 'correlation_field',
    label: 'config.correlation_field.label',
    kind: 'string',
    placeholder: 'mcharbor_key',
    help: 'config.correlation_field.help',
    onlyWhen: { key: 'correlation_mode', equals: 'custom_field' },
  },
  {
    key: 'ack_status_ids',
    label: 'config.ack_status_ids.label',
    kind: 'string',
    placeholder: '6,7',
    help: 'config.ack_status_ids.help',
  },
  { key: 'cancel_status_ids', label: 'config.cancel_status_ids.label', kind: 'string', help: 'config.cancel_status_ids.help' },
  {
    key: 'poll_interval_minutes',
    label: 'config.poll_interval_minutes.label',
    kind: 'int',
    help: 'config.poll_interval_minutes.help',
    defaultValue: '5',
    max: 60,
  },
  {
    key: 'reopen_window_minutes',
    label: 'config.reopen_window_minutes.label',
    kind: 'int',
    help: 'config.reopen_window_minutes.help',
    defaultValue: '0',
    max: 1440,
  },
  {
    key: 'update_on_repeat',
    label: 'config.update_on_repeat.label',
    kind: 'bool',
    help: 'config.update_on_repeat.help',
    defaultValue: 'true',
  },
  {
    key: 'resolve_fields',
    label: 'config.resolve_fields.label',
    kind: 'json',
    help: 'config.resolve_fields.help',
    placeholder: '{"custom_fields":{"resolution_code":"Monitoring"}}',
    wide: true,
  },
  {
    key: 'severity_map',
    label: 'config.severity_map.label',
    kind: 'json',
    help: 'config.severity_map.help',
    placeholder: '{"critical":{"priority":4,"urgency":3,"impact":3}}',
    wide: true,
  },
];
