// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { cssVars } from '@resources/utils/cssVars';
import type { CSSProperties } from 'react';
import { cn } from '@resources/utils/cn';
import { placeholderKeys } from '@resources/utils/listKeys';

type SkeletonProps = {
  className?: string;
  rounded?: 'sm' | 'md' | 'lg' | 'full';
  style?: CSSProperties;
};

const roundedClasses = {
  sm: 'rounded-sm',
  md: 'rounded-md',
  lg: 'rounded-lg',
  full: 'rounded-full',
};

export function Skeleton({ className, rounded = 'md', style }: SkeletonProps) {
  return (
    <div
      className={cn('animate-pulse bg-muted', roundedClasses[rounded], className)}
      style={style}
      aria-busy="true"
      aria-live="polite"
    />
  );
}

type CardSkeletonProps = {
  className?: string;
  lines?: number;
};

export function CardSkeleton({ className, lines = 3 }: CardSkeletonProps) {
  const lineIds = placeholderKeys('line', lines);
  return (
    <div className={cn('mc-glass space-y-3 rounded-lg p-5', className)}>
      <Skeleton className="h-5 w-2/3" />
      {lineIds.map((id, i) => (
        <Skeleton key={id} className={cn('h-3', i === lines - 1 ? 'w-2/3' : 'w-full')} />
      ))}
    </div>
  );
}

type DataGridDensity = 'compact' | 'default' | 'comfortable';

type TableSkeletonProps = {
  className?: string;
  rows?: number;
  columns?: number;
  density?: DataGridDensity;
};

const densityPadding: Record<DataGridDensity, string> = {
  compact: 'p-2',
  default: 'p-3',
  comfortable: 'p-4',
};

export function TableSkeleton({ className, rows = 5, columns = 4, density = 'default' }: TableSkeletonProps) {
  const rowIds = placeholderKeys('row', rows);
  const cellIds = placeholderKeys('cell', columns);
  return (
    <div className={cn('mc-glass rounded-lg', className)}>
      <div className={cn('border-b border-border', densityPadding[density])}>
        <Skeleton className="h-4 w-1/4" />
      </div>
      <div className="divide-y divide-border">
        {rowIds.map((rowId) => (
          <div key={rowId} className={cn('flex items-center gap-4', densityPadding[density])}>
            {cellIds.map((cellId, c) => (
              <Skeleton key={cellId} className={cn('h-3 flex-1', c === 0 ? 'max-w-[40%]' : '')} />
            ))}
          </div>
        ))}
      </div>
    </div>
  );
}

const BAR_HEIGHTS = [40, 65, 50, 80, 70, 55, 90, 60].map((h, n) => ({ id: `bar-${n}`, h }));

type ChartSkeletonProps = {
  className?: string;
  height?: number;
};

export function ChartSkeleton({ className, height = 200 }: ChartSkeletonProps) {
  const barHeights = BAR_HEIGHTS;
  return (
    <div
      className={cn('mc-glass min-h-(--h) space-y-3 rounded-lg p-5', className)}
      style={cssVars({ h: `${height}px` })}
    >
      <Skeleton className="h-4 w-1/3" />
      <div className="flex h-(--h) items-end gap-2" style={cssVars({ h: `${height - 60}px` })}>
        {barHeights.map(({ id, h }) => (
          <Skeleton key={id} className="h-(--h) flex-1" style={cssVars({ h: `${h}%` })} />
        ))}
      </div>
    </div>
  );
}

type WidgetSkeletonProps = {
  className?: string;
};

export function WidgetSkeleton({ className }: WidgetSkeletonProps) {
  return (
    <div className={cn('mc-glass space-y-2 rounded-lg p-4', className)}>
      <Skeleton className="h-3 w-1/2" />
      <Skeleton className="h-8 w-3/4" />
      <Skeleton className="h-3 w-1/3" />
    </div>
  );
}
