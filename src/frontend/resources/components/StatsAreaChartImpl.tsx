// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { AreaChart, Area, XAxis, Tooltip } from 'recharts';
import type { StatsAreaChartProps } from './StatsAreaChart';
import { MeasuredResponsiveContainer } from './MeasuredResponsiveContainer';

export function StatsAreaChartImpl({
  data,
  dataKey,
  secondaryDataKey,
  xAxisKey = 'timestamp',
  color = 'var(--primary)',
  secondaryColor = 'var(--chart-2)',
  formatValue,
  label,
  secondaryLabel,
  compact,
}: StatsAreaChartProps) {
  return (
    <div className={compact ? 'h-full min-h-0 min-w-0' : 'my-2 min-h-[120px] min-w-0 flex-1'}>
      <MeasuredResponsiveContainer>
        <AreaChart data={data} margin={{ top: 0, right: 0, bottom: 0, left: 0 }}>
          {/* SVG ids are document-wide, so two charts with the same dataKey (ContainerStatsPanel's
              CPU and memory charts both pass "value") both fill with the first one's gradient. */}
          <defs>
            <linearGradient id={`gradient-${dataKey}`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="5%" stopColor={color} stopOpacity={0.3} />
              <stop offset="95%" stopColor={color} stopOpacity={0} />
            </linearGradient>
            {secondaryDataKey && (
              <linearGradient id={`gradient-${secondaryDataKey}`} x1="0" y1="0" x2="0" y2="1">
                <stop offset="5%" stopColor={secondaryColor} stopOpacity={0.3} />
                <stop offset="95%" stopColor={secondaryColor} stopOpacity={0} />
              </linearGradient>
            )}
          </defs>
          {!compact && (
            <XAxis dataKey={xAxisKey} tick={false} axisLine={{ stroke: 'var(--border)' }} tickLine={false} />
          )}
          <Tooltip
            contentStyle={{
              backgroundColor: 'var(--card)',
              border: '1px solid var(--border)',
              borderRadius: '0.375rem',
              color: 'var(--foreground)',
              fontSize: '0.75rem',
            }}
            formatter={(value, itemName) => [
              formatValue ? formatValue(Number(value ?? 0)) : (value ?? 0),
              label && itemName === dataKey
                ? label
                : secondaryLabel && itemName === secondaryDataKey
                  ? secondaryLabel
                  : itemName,
            ]}
          />
          <Area
            type="monotone"
            dataKey={dataKey}
            stroke={color}
            fill={`url(#gradient-${dataKey})`}
            strokeWidth={compact ? 1.5 : 2}
          />
          {secondaryDataKey && (
            <Area
              type="monotone"
              dataKey={secondaryDataKey}
              stroke={secondaryColor}
              fill={`url(#gradient-${secondaryDataKey})`}
              strokeWidth={compact ? 1.5 : 2}
            />
          )}
        </AreaChart>
      </MeasuredResponsiveContainer>
    </div>
  );
}
