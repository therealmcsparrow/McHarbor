// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { DateRangePresetId } from '@resources/utils/date-range';
import { DATE_RANGE_PRESETS } from '@resources/utils/date-range';
import type { SearchMode } from '@resources/utils/search-filter';

/** The audit filters a URL can carry. A custom date range has no URL form, so only presets travel. */
export type AuditUrlFilters = {
  query: string;
  mode: SearchMode;
  actor: string;
  severities: string[];
  actionFilters: string[];
  entityTypeFilter: string;
  preset: DateRangePresetId | null;
};

const MODES: readonly SearchMode[] = ['contains', 'exact', 'regex'];
const PRESETS = new Set<string>(DATE_RANGE_PRESETS.filter((entry) => entry.id !== 'custom').map((entry) => entry.id));

function nonBlank(values: string[]): string[] {
  return values.filter((value) => value.trim() !== '');
}

/** parseAuditSearch reads the filters a link may set; anything unknown or malformed falls back to the default. */
export function parseAuditSearch(params: URLSearchParams): AuditUrlFilters {
  const mode = params.get('mode');
  const range = params.get('range');
  return {
    query: params.get('q') ?? '',
    mode: MODES.find((entry) => entry === mode) ?? 'contains',
    actor: params.get('actor') ?? '',
    severities: nonBlank(params.getAll('severity')),
    actionFilters: nonBlank(params.getAll('action')),
    entityTypeFilter: params.get('entityType') ?? '',
    preset: range !== null && PRESETS.has(range) ? (range as DateRangePresetId) : null,
  };
}

function put(params: URLSearchParams, key: string, value: string) {
  if (value === '') params.delete(key);
  else params.set(key, value);
}

function putAll(params: URLSearchParams, key: string, values: string[]) {
  params.delete(key);
  for (const value of values) params.append(key, value);
}

/**
 * writeAuditSearch returns a copy of params with the given filters applied. A default value removes its
 * parameter, so a pristine page keeps a bare `/audit` URL and unrelated parameters survive untouched.
 */
export function writeAuditSearch(params: URLSearchParams, patch: Partial<AuditUrlFilters>): URLSearchParams {
  const next = new URLSearchParams(params);
  if (patch.query !== undefined) put(next, 'q', patch.query);
  if (patch.mode !== undefined) put(next, 'mode', patch.mode === 'contains' ? '' : patch.mode);
  if (patch.actor !== undefined) put(next, 'actor', patch.actor);
  if (patch.severities !== undefined) putAll(next, 'severity', patch.severities);
  if (patch.actionFilters !== undefined) putAll(next, 'action', patch.actionFilters);
  if (patch.entityTypeFilter !== undefined) put(next, 'entityType', patch.entityTypeFilter);
  if (patch.preset !== undefined)
    put(next, 'range', patch.preset === null || patch.preset === 'all' ? '' : patch.preset);
  return next;
}
