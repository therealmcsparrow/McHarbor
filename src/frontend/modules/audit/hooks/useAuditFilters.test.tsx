// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ReactNode } from 'react';
import { act, renderHook } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { describe, expect, it } from 'vitest';
import { parseAuditSearch, writeAuditSearch } from './auditSearch';
import { useAuditFilters } from './useAuditFilters';

describe('parseAuditSearch', () => {
  it('reads every filter a link may set', () => {
    const parsed = parseAuditSearch(
      new URLSearchParams(
        'q=restart&mode=regex&actor=ada&severity=warning&severity=error&action=a.one&action=a.two&entityType=update_channels&range=last7Days',
      ),
    );
    expect(parsed).toEqual({
      query: 'restart',
      mode: 'regex',
      actor: 'ada',
      severities: ['warning', 'error'],
      actionFilters: ['a.one', 'a.two'],
      entityTypeFilter: 'update_channels',
      preset: 'last7Days',
    });
  });

  it('falls back to the defaults for unknown or blank values', () => {
    const parsed = parseAuditSearch(new URLSearchParams('mode=fuzzy&range=custom&severity=&action=%20'));
    expect(parsed).toMatchObject({ mode: 'contains', preset: null, severities: [], actionFilters: [] });
  });
});

describe('writeAuditSearch', () => {
  it('drops defaults and keeps unrelated parameters', () => {
    const next = writeAuditSearch(new URLSearchParams('tab=x&q=old&range=today'), {
      query: '',
      mode: 'contains',
      preset: 'all',
    });
    expect(next.toString()).toBe('tab=x');
  });

  it('round-trips through parse', () => {
    const filters = {
      query: 'a b',
      mode: 'exact' as const,
      actor: 'ada',
      severities: ['error'],
      actionFilters: ['x', 'y'],
      entityTypeFilter: 'update_channels',
      preset: 'thisWeek' as const,
    };
    expect(parseAuditSearch(writeAuditSearch(new URLSearchParams(), filters))).toEqual(filters);
  });
});

function wrap(initial: string) {
  return function Wrapper({ children }: { children: ReactNode }) {
    return <MemoryRouter initialEntries={[initial]}>{children}</MemoryRouter>;
  };
}

function useBoth() {
  return { filters: useAuditFilters(), location: useLocation() };
}

describe('useAuditFilters and the URL', () => {
  it('starts from the URL', () => {
    const { result } = renderHook(useBoth, {
      wrapper: wrap('/audit?entityType=update_channels&actor=ada&range=last7Days'),
    });
    expect(result.current.filters.entityTypeFilter).toBe('update_channels');
    expect(result.current.filters.actor).toBe('ada');
    expect(result.current.filters.dateRange.preset).toBe('last7Days');
    expect(result.current.filters.isPristine).toBe(false);
  });

  it('writes a changed filter back to the URL, several at once, and clears them', () => {
    const { result } = renderHook(useBoth, { wrapper: wrap('/audit') });
    act(() => {
      result.current.filters.setActor('ada');
      result.current.filters.setActionFilters(['a.one']);
      result.current.filters.setActionFilters((current) => [...current, 'a.two']);
    });
    expect(result.current.location.search).toBe('?actor=ada&action=a.one&action=a.two');
    act(() => result.current.filters.setDateRange({ preset: 'today', custom: { from: null, to: null } }));
    expect(result.current.location.search).toContain('range=today');
    const from = new Date(2026, 0, 1);
    act(() => result.current.filters.setDateRange({ preset: 'custom', custom: { from, to: null } }));
    expect(result.current.location.search).not.toContain('range=');
    expect(result.current.filters.dateRange.preset).toBe('custom');
    act(() => result.current.filters.clearAll());
    expect(result.current.location.search).toBe('');
    expect(result.current.filters.isPristine).toBe(true);
  });
  it('builds one removable chip per active filter, in order, and each chip clears only its own filter', () => {
    const { result } = renderHook(useBoth, {
      wrapper: wrap('/audit?actor=ada&severity=error&entityType=update_channels&action=a.one&range=last7Days'),
    });
    expect(result.current.filters.chips.map((chip) => chip.id)).toEqual([
      'actor',
      'severity:error',
      'entityType',
      'action:a.one',
      'range',
    ]);
    act(() => result.current.filters.chips.find((chip) => chip.id === 'action:a.one')?.onRemove());
    expect(result.current.filters.actionFilters).toEqual([]);
    expect(result.current.filters.actor).toBe('ada');
    act(() => result.current.filters.chips.find((chip) => chip.id === 'range')?.onRemove());
    expect(result.current.filters.chips.map((chip) => chip.id)).toEqual(['actor', 'severity:error', 'entityType']);
  });
});
