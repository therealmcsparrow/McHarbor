// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useRef } from 'react';
import { FIELDS, isVisible } from './fields';

export type Translate = (key: string, vars?: Record<string, unknown>) => string;

export type Mode = 'create' | 'edit';

const SEVERITIES = ['critical', 'warning', 'info'];
const WATCHED = FIELDS.map((f) => f.key);
const SECRETS = new Set(['password', 'client_secret']);

function parseObject(raw: string): Record<string, unknown> | null {
  try {
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) return null;
    return parsed as Record<string, unknown>;
  } catch {
    return null;
  }
}

function severityMapError(obj: Record<string, unknown>): boolean {
  const range = (v: unknown, re: RegExp) => v === undefined || (typeof v === 'string' && re.test(v));
  return Object.entries(obj).some(([sev, fields]) => {
    if (!SEVERITIES.includes(sev) || typeof fields !== 'object' || fields === null || Array.isArray(fields)) return true;
    const f = fields as Record<string, unknown>;
    return !range(f.impact, /^[1-3]$/) || !range(f.urgency, /^[1-3]$/) || !range(f.severity, /^[1-5]$/);
  });
}

function wholeNumber(raw: string, max: number): boolean {
  return /^\d+$/.test(raw) && Number(raw) <= max;
}

/** Mirrors parseConfig in backend/config.go for the fields the form shows; hidden fields never report. */
export function validateServiceNow(value: Record<string, string>, mode: Mode, t: Translate): Record<string, string> {
  const errors: Record<string, string> = {};
  const text = (key: string) => (value[key] ?? '').trim();
  for (const f of FIELDS) {
    if (!f.required || !isVisible(f, value)) continue;
    const secretKept = SECRETS.has(f.key) && mode === 'edit';
    if (!text(f.key) && !secretKept) errors[f.key] = t('form.required');
  }
  const url = text('instance_url');
  if (url && !/^https:\/\//i.test(url)) errors.instance_url = t('form.httpsOnly');
  else if (url && !/^https:\/\/[^/\s?#@]+\/?$/i.test(url)) errors.instance_url = t('form.hostOnly');
  for (const f of FIELDS) {
    if (f.kind !== 'int' || !isVisible(f, value)) continue;
    const raw = text(f.key);
    if (raw && !wholeNumber(raw, f.max ?? 0)) errors[f.key] = t('form.badNumber', { max: f.max });
  }
  const closeCode = FIELDS.find((f) => f.key === 'close_code');
  if (closeCode && isVisible(closeCode, value) && text('close_code').includes('^')) {
    errors.close_code = t('form.badCloseCode');
  }
  const map = text('severity_map');
  if (map) {
    const obj = parseObject(map);
    if (!obj) errors.severity_map = t('form.badJson');
    else if (severityMapError(obj)) errors.severity_map = t('form.badSeverityMap');
  }
  return errors;
}

export function useServiceNowValidation(
  value: Record<string, string>,
  mode: Mode,
  t: Translate,
  onError?: (field: string, msg: string | null) => void,
): Record<string, string> {
  const errors = validateServiceNow(value, mode, t);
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
