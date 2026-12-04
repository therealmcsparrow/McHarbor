// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useRef } from 'react';

export type Translate = (key: string, vars?: Record<string, unknown>) => string;

export type Mode = 'create' | 'edit';

const REQUIRED = ['name', 'instance_url', 'tenant_id', 'username', 'external_system', 'service_id', 'completion_code'] as const;
const WATCHED = [...REQUIRED, 'password', 'default_assignment_group', 'resolve_phase', 'dedup_lookback_hours', 'severity_map'] as const;

const IMPACT = ['SingleUser', 'MultipleUsers', 'SiteOrDepartment', 'Enterprise'];
const URGENCY = ['NoDisruption', 'SlightDisruption', 'SevereDisruption', 'TotalLossOfService'];
const SEVERITIES = ['critical', 'warning', 'info'];

function parseObject(raw: string): Record<string, unknown> | null {
  try {
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) return null;
    return parsed as Record<string, unknown>;
  } catch {
    return null;
  }
}

function severityMapValid(obj: Record<string, unknown>): boolean {
  return Object.entries(obj).every(([key, v]) => {
    if (!SEVERITIES.includes(key) || typeof v !== 'object' || v === null) return false;
    const pair = v as Record<string, unknown>;
    return IMPACT.includes(String(pair.ImpactScope)) && URGENCY.includes(String(pair.Urgency));
  });
}

// Mirrors parseConfig in backend/config.go; the backend stays the authority, this only spares a round trip.
export function validateOpenText(value: Record<string, string>, mode: Mode, t: Translate): Record<string, string> {
  const errors: Record<string, string> = {};
  for (const key of REQUIRED) {
    if (!(value[key] ?? '').trim()) errors[key] = t('form.required');
  }
  if (mode === 'create' && !(value.password ?? '').trim()) errors.password = t('form.required');
  const url = (value.instance_url ?? '').trim();
  if (url && !/^https:\/\/[^/?#@\s]+\/?$/i.test(url)) {
    errors.instance_url = url.toLowerCase().startsWith('https://') ? t('form.bareHost') : t('form.httpsOnly');
  }
  for (const key of ['tenant_id', 'service_id', 'default_assignment_group'] as const) {
    const v = (value[key] ?? '').trim();
    if (v && !/^\d{1,20}$/.test(v)) errors[key] = t('form.digitsOnly');
  }
  const phase = (value.resolve_phase ?? '').trim().toLowerCase();
  if (phase && phase !== 'review' && phase !== 'close') errors.resolve_phase = t('form.badPhase');
  const lookback = (value.dedup_lookback_hours ?? '').trim();
  if (lookback && (!/^\d+$/.test(lookback) || Number(lookback) < 1 || Number(lookback) > 168)) {
    errors.dedup_lookback_hours = t('form.badLookback');
  }
  const raw = (value.severity_map ?? '').trim();
  if (raw) {
    const obj = parseObject(raw);
    if (!obj) errors.severity_map = t('form.badJson');
    else if (!severityMapValid(obj)) errors.severity_map = t('form.badSeverityMap');
  }
  return errors;
}

export function useOpenTextValidation(
  value: Record<string, string>,
  mode: Mode,
  t: Translate,
  onError?: (field: string, msg: string | null) => void,
): Record<string, string> {
  const errors = validateOpenText(value, mode, t);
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
