// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useRef } from 'react';

export type Translate = (key: string, vars?: Record<string, unknown>) => string;

export type Mode = 'create' | 'edit';

const REQUIRED = ['name', 'instance_url', 'login_name'] as const;
const WATCHED = [
  ...REQUIRED,
  'application_token',
  'caller_email',
  'default_assignment_group',
  'reopen_window_minutes',
  'poll_interval_minutes',
  'severity_map',
] as const;
const RANGES: Record<string, [number, number]> = {
  reopen_window_minutes: [0, 1440],
  poll_interval_minutes: [0, 60],
};
const SEVERITIES = ['critical', 'warning', 'info'];
const LEVEL_FIELDS = ['impact', 'urgency', 'priority'];

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

function severityMapValid(raw: string): boolean {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return false;
  }
  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) return false;
  return Object.entries(parsed).every(
    ([severity, levels]) =>
      SEVERITIES.includes(severity) &&
      typeof levels === 'object' &&
      levels !== null &&
      !Array.isArray(levels) &&
      Object.entries(levels).every(([field, levelName]) => LEVEL_FIELDS.includes(field) && typeof levelName === 'string'),
  );
}

// Mirrors parseConfig in backend/config.go: the backend stays the authority, this only
// saves a round trip, so the two must accept and refuse the same values.
export function validateTopdesk(value: Record<string, string>, mode: Mode, t: Translate): Record<string, string> {
  const errors: Record<string, string> = {};
  for (const key of REQUIRED) {
    if (!(value[key] ?? '').trim()) errors[key] = t('form.required');
  }
  if (mode === 'create' && !(value.application_token ?? '').trim()) errors.application_token = t('form.required');
  const url = (value.instance_url ?? '').trim();
  if (url && !url.toLowerCase().startsWith('https://')) errors.instance_url = t('form.httpsOnly');
  const email = (value.caller_email ?? '').trim();
  if (email && !EMAIL.test(email)) errors.caller_email = t('form.badEmail');
  const group = (value.default_assignment_group ?? '').trim();
  if (group && !UUID.test(group)) errors.default_assignment_group = t('form.badUuid');
  for (const [key, [min, max]] of Object.entries(RANGES)) {
    const raw = (value[key] ?? '').trim();
    if (raw && (!/^\d+$/.test(raw) || Number(raw) < min || Number(raw) > max)) {
      errors[key] = t('form.badRange', { min, max });
    }
  }
  const map = (value.severity_map ?? '').trim();
  if (map && !severityMapValid(map)) errors.severity_map = t('form.badSeverityMap');
  return errors;
}

export function useTopdeskValidation(
  value: Record<string, string>,
  mode: Mode,
  t: Translate,
  onError?: (field: string, msg: string | null) => void,
): Record<string, string> {
  const errors = validateTopdesk(value, mode, t);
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
