// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useRef } from 'react';

export type Translate = (key: string, vars?: Record<string, unknown>) => string;

export type Mode = 'create' | 'edit';

const JSON_FIELDS = ['severity_map'] as const;
const WATCHED = [
  'name',
  'instance_url',
  'email',
  'api_token',
  'service_desk_id',
  'request_type_id',
  'project_key',
  'mode',
  ...JSON_FIELDS,
] as const;

function isJsonObject(raw: string): boolean {
  try {
    const parsed: unknown = JSON.parse(raw);
    return typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed);
  } catch {
    return false;
  }
}

// Mirrors parseConfig in backend/config.go; the backend stays the authority, this only
// reports the same refusals before the operator saves.
export function validateJsm(value: Record<string, string>, mode: Mode, t: Translate): Record<string, string> {
  const errors: Record<string, string> = {};
  const get = (k: string) => (value[k] ?? '').trim();
  const cloud = (get('deployment') || 'cloud') === 'cloud';
  const alerts = (get('mode') || 'request') === 'alerts';
  const required = ['name', 'instance_url', ...(cloud ? ['email'] : []), ...(alerts ? [] : ['service_desk_id', 'request_type_id', 'project_key'])];
  for (const key of required) {
    if (!get(key)) errors[key] = t('form.required');
  }
  if (mode === 'create' && !get('api_token')) errors.api_token = t('form.required');
  const url = get('instance_url');
  if (url && !url.toLowerCase().startsWith('https://')) errors.instance_url = t('form.httpsOnly');
  if (alerts && !cloud) errors.mode = t('form.alertsCloudOnly');
  for (const key of JSON_FIELDS) {
    const raw = get(key);
    if (raw && !isJsonObject(raw)) errors[key] = t('form.badJson');
  }
  return errors;
}

export function useJsmValidation(
  value: Record<string, string>,
  mode: Mode,
  t: Translate,
  onError?: (field: string, msg: string | null) => void,
): Record<string, string> {
  const errors = validateJsm(value, mode, t);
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
