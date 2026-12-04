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
  placeholderKey?: string;
  max?: number;
  wide?: boolean;
  options?: { value: string; label: string }[];
  /** `fallback` is the field's default, which applies while the operator has not touched it. */
  onlyWhen?: { key: string; equals: string; fallback: string };
};

const incidentOnly = { key: 'mode', equals: 'incident', fallback: 'incident' };
const basicOnly = { key: 'auth_type', equals: 'basic', fallback: 'basic' };
const oauthOnly = { key: 'auth_type', equals: 'oauth', fallback: 'basic' };

export const FIELDS: FieldDecl[] = [
  { key: 'name', label: 'config.name.label', kind: 'string', required: true, placeholderKey: 'config.name.placeholder' },
  {
    key: 'instance_url',
    label: 'config.instance_url.label',
    kind: 'string',
    required: true,
    help: 'config.instance_url.help',
    placeholder: 'https://acme.service-now.com',
  },
  {
    key: 'mode',
    label: 'config.mode.label',
    kind: 'select',
    help: 'config.mode.help',
    defaultValue: 'incident',
    options: [
      { value: 'incident', label: 'form.modeIncident' },
      { value: 'event', label: 'form.modeEvent' },
    ],
  },
  {
    key: 'auth_type',
    label: 'config.auth_type.label',
    kind: 'select',
    help: 'config.auth_type.help',
    defaultValue: 'basic',
    options: [
      { value: 'basic', label: 'form.authBasic' },
      { value: 'oauth', label: 'form.authOAuth' },
    ],
  },
  { key: 'username', label: 'config.username.label', kind: 'string', required: true, help: 'config.username.help', onlyWhen: { ...basicOnly } },
  { key: 'password', label: 'config.password.label', kind: 'secret', required: true, onlyWhen: { ...basicOnly } },
  { key: 'client_id', label: 'config.client_id.label', kind: 'string', required: true, onlyWhen: { ...oauthOnly } },
  { key: 'client_secret', label: 'config.client_secret.label', kind: 'secret', required: true, onlyWhen: { ...oauthOnly } },
  { key: 'caller_id', label: 'config.caller_id.label', kind: 'string', help: 'config.caller_id.help', onlyWhen: { ...incidentOnly } },
  { key: 'default_assignment_group', label: 'config.default_assignment_group.label', kind: 'string', onlyWhen: { ...incidentOnly } },
  { key: 'category', label: 'config.category.label', kind: 'string', defaultValue: 'software', onlyWhen: { ...incidentOnly } },
  {
    key: 'close_code',
    label: 'config.close_code.label',
    kind: 'string',
    help: 'config.close_code.help',
    defaultValue: 'Solution provided',
    onlyWhen: { ...incidentOnly },
  },
  {
    key: 'event_source',
    label: 'config.event_source.label',
    kind: 'string',
    defaultValue: 'McHarbor',
    onlyWhen: { key: 'mode', equals: 'event', fallback: 'incident' },
  },
  {
    key: 'reopen_window_minutes',
    label: 'config.reopen_window_minutes.label',
    kind: 'int',
    help: 'config.reopen_window_minutes.help',
    defaultValue: '0',
    max: 1440,
    onlyWhen: { ...incidentOnly },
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
    key: 'update_on_repeat',
    label: 'config.update_on_repeat.label',
    kind: 'bool',
    help: 'config.update_on_repeat.help',
    defaultValue: 'true',
  },
  {
    key: 'verify_signature',
    label: 'config.verify_signature.label',
    kind: 'bool',
    help: 'config.verify_signature.help',
    defaultValue: 'true',
  },
  {
    key: 'severity_map',
    label: 'config.severity_map.label',
    kind: 'json',
    help: 'config.severity_map.help',
    placeholder: '{"critical":{"impact":"1","urgency":"2"}}',
    wide: true,
  },
];

export function isVisible(f: FieldDecl, value: Record<string, string>): boolean {
  if (!f.onlyWhen) return true;
  return (value[f.onlyWhen.key] || f.onlyWhen.fallback) === f.onlyWhen.equals;
}
