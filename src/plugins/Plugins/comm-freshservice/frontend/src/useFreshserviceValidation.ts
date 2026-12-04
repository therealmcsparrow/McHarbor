// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useRef } from 'react';

export type Translate = (key: string, vars?: Record<string, unknown>) => string;

export type Mode = 'create' | 'edit';

const REQUIRED = ['name', 'instance_url', 'requester_email'] as const;
const JSON_FIELDS = ['resolve_fields', 'severity_map'] as const;
const ID_LISTS = ['ack_status_ids', 'cancel_status_ids'] as const;
const WATCHED = [
  ...REQUIRED,
  'api_key',
  'correlation_field',
  'default_assignment_group',
  ...JSON_FIELDS,
  ...ID_LISTS,
] as const;

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const FIELD_NAME = /^[a-z][a-z0-9_]{0,63}$/;
const RESERVED_RESOLVE_KEYS = ['status', 'tags', 'id'];

function parseObject(raw: string): Record<string, unknown> | null {
  try {
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) return null;
    return parsed as Record<string, unknown>;
  } catch {
    return null;
  }
}

export function validateFreshservice(
  value: Record<string, string>,
  mode: Mode,
  t: Translate,
): Record<string, string> {
  const errors: Record<string, string> = {};
  for (const key of REQUIRED) {
    if (!(value[key] ?? '').trim()) errors[key] = t('form.required');
  }
  if (mode === 'create' && !(value.api_key ?? '').trim()) errors.api_key = t('form.required');
  // Mirrors baseURL in backend/config.go: the API key travels in a header, so plain http is refused.
  const url = (value.instance_url ?? '').trim();
  if (url && !url.toLowerCase().startsWith('https://')) errors.instance_url = t('form.httpsOnly');
  const email = (value.requester_email ?? '').trim();
  if (email && !EMAIL.test(email)) errors.requester_email = t('form.badEmail');
  if (value.correlation_mode === 'custom_field' && !FIELD_NAME.test((value.correlation_field ?? '').trim())) {
    errors.correlation_field = t('form.badFieldName');
  }
  const group = (value.default_assignment_group ?? '').trim();
  if (group && !/^\d+$/.test(group)) errors.default_assignment_group = t('form.badNumber');
  for (const key of JSON_FIELDS) {
    const raw = (value[key] ?? '').trim();
    if (!raw) continue;
    const obj = parseObject(raw);
    if (!obj) errors[key] = t('form.badJson');
    else if (key === 'resolve_fields' && RESERVED_RESOLVE_KEYS.some((k) => k in obj)) {
      errors[key] = t('form.reservedResolveKey');
    }
  }
  for (const key of ID_LISTS) {
    const raw = (value[key] ?? '').trim();
    if (raw && !/^\d+(\s*,\s*\d+)*$/.test(raw)) errors[key] = t('form.badIdList');
  }
  return errors;
}

export function useFreshserviceValidation(
  value: Record<string, string>,
  mode: Mode,
  t: Translate,
  onError?: (field: string, msg: string | null) => void,
): Record<string, string> {
  const errors = validateFreshservice(value, mode, t);
  // Reports run when the error set changes, not when onError's identity does, so a host
  // passing a fresh callback each render does not re-report every field.
  const signature = JSON.stringify(errors);
  const report = useRef(onError);
  useEffect(() => {
    report.current = onError;
  });
  useEffect(() => {
    const current: Record<string, string> = JSON.parse(signature);
    for (const key of WATCHED) report.current?.(key, current[key] ?? null);
  }, [signature]);
  return errors;
}
