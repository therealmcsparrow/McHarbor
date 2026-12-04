// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { FieldDecl } from './fields';

export const COMMON: FieldDecl[] = [
  { key: 'name', kind: 'string', required: true },
  { key: 'instance_url', kind: 'string', required: true, placeholder: 'https://acme.atlassian.net' },
];
export const EMAIL: FieldDecl = { key: 'email', kind: 'string', required: true };
export const AUTH: FieldDecl[] = [{ key: 'api_token', kind: 'secret', required: true }];
export const REQUEST: FieldDecl[] = [
  { key: 'service_desk_id', kind: 'string', required: true },
  { key: 'request_type_id', kind: 'string', required: true },
  { key: 'project_key', kind: 'string', required: true },
  { key: 'raise_on_behalf_of', kind: 'string' },
  { key: 'resolve_transition', kind: 'string', defaultValue: 'Resolve' },
  { key: 'resolution_name', kind: 'string', defaultValue: 'Done' },
  { key: 'cancel_resolutions', kind: 'string', defaultValue: "Won't Do,Declined,Cancelled,Duplicate", wide: true },
  { key: 'send_priority', kind: 'bool', defaultValue: 'true' },
  { key: 'reopen_window_minutes', kind: 'int', defaultValue: '0', max: 1440 },
];
export const ALERTS: FieldDecl[] = [
  { key: 'cloud_id', kind: 'string' },
  { key: 'default_assignment_group', kind: 'string' },
];
export const TAIL: FieldDecl[] = [
  { key: 'update_on_repeat', kind: 'bool', defaultValue: 'true' },
  { key: 'poll_interval_minutes', kind: 'int', defaultValue: '5', max: 60 },
  { key: 'verify_signature', kind: 'bool', defaultValue: 'true' },
  { key: 'severity_map', kind: 'string', placeholder: '{"critical":{"priority":"Blocker","alert":"P2"}}', wide: true },
];

/** Every field key the form renders a label and a help line for; the bundle test reads it. */
export const CONFIG_FIELD_KEYS = [...COMMON, EMAIL, ...AUTH, ...REQUEST, ...ALERTS, ...TAIL].map((f) => f.key);
