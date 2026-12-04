// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export type FieldKind = 'string' | 'secret' | 'int' | 'bool' | 'json';

export type FieldDecl = {
  key: string;
  kind: FieldKind;
  required?: boolean;
  help?: boolean;
  defaultValue?: string;
  placeholder?: string;
  placeholderKey?: string;
  max?: number;
  wide?: boolean;
};

export const SECTIONS: { id: 'connection' | 'incident' | 'lifecycle'; fields: FieldDecl[] }[] = [
  {
    id: 'connection',
    fields: [
      { key: 'name', kind: 'string', required: true, placeholderKey: 'config.name.placeholder' },
      { key: 'instance_url', kind: 'string', required: true, help: true, placeholder: 'https://example.topdesk.net' },
      { key: 'login_name', kind: 'string', required: true, help: true, placeholder: 'mcharbor-api' },
      { key: 'application_token', kind: 'secret', required: true, help: true },
    ],
  },
  {
    id: 'incident',
    fields: [
      { key: 'caller_email', kind: 'string', help: true, placeholder: 'noc@example.org' },
      { key: 'caller_name', kind: 'string', help: true, placeholder: 'McHarbor' },
      { key: 'default_assignment_group', kind: 'string', help: true, placeholder: '00000000-0000-0000-0000-000000000000' },
      { key: 'entry_type', kind: 'string' },
      { key: 'call_type', kind: 'string' },
      { key: 'category', kind: 'string' },
      { key: 'subcategory', kind: 'string' },
      { key: 'closure_code', kind: 'string', help: true },
      { key: 'resolved_status', kind: 'string' },
      { key: 'reopen_status', kind: 'string' },
      { key: 'ack_status', kind: 'string', help: true },
      { key: 'action_invisible_for_caller', kind: 'bool', defaultValue: 'true' },
    ],
  },
  {
    id: 'lifecycle',
    fields: [
      { key: 'update_on_repeat', kind: 'bool', defaultValue: 'true' },
      { key: 'reopen_window_minutes', kind: 'int', help: true, defaultValue: '0', max: 1440 },
      { key: 'poll_interval_minutes', kind: 'int', help: true, defaultValue: '5', max: 60 },
      {
        key: 'severity_map',
        kind: 'json',
        help: true,
        wide: true,
        placeholder: '{"critical":{"impact":"Organisation","urgency":"High","priority":"P1"}}',
      },
    ],
  },
];
