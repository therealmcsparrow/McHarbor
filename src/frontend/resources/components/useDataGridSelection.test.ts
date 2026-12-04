// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { act, renderHook } from '@testing-library/react';
import { useDataGridSelection } from './useDataGridSelection';

type Row = { name: string; locked: boolean };
const rows: Row[] = [
  { name: 'a', locked: true },
  { name: 'b', locked: false },
  { name: 'c', locked: false },
];

describe('useDataGridSelection without getRowId', () => {
  it('keeps a selectable row and drops a disabled one, by their index in the full data', () => {
    const { result } = renderHook(() =>
      useDataGridSelection<Row>({ data: rows, selectable: true, isRowDisabled: (r) => r.locked }),
    );
    act(() => result.current.handleRowSelectionChange({ '0': true, '1': true, '2': true }));
    expect(result.current.rowSelection).toEqual({ '1': true, '2': true });
  });

  it('resolves selectedRows from index ids', () => {
    const { result } = renderHook(() => useDataGridSelection<Row>({ data: rows, selectable: true }));
    act(() => result.current.handleRowSelectionChange({ '2': true }));
    expect(result.current.selectedRows).toEqual([rows[2]]);
  });
});
