// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@resources/utils/cn';
import { cssVars } from '@resources/utils/cssVars';
import {
  ALLOWANCE_FIGURES,
  percentText,
  remainingText,
  usedText,
  type Allowance,
  type AllowanceFigure,
} from '@resources/utils/allowance';
import { PlainButton } from './ui/PlainButton';

/** The part of an allowance still free, solid; the part used, hatched; a broken one, all red. */
export function AllowanceBar({ allowance, className }: { allowance: Allowance; className?: string }) {
  const { allowedMinutes, usedMinutes, met } = allowance;
  const left = !met ? 0 : allowedMinutes === 0 ? 100 : Math.max(0, 100 - (usedMinutes / allowedMinutes) * 100);
  return (
    <span
      aria-hidden="true"
      className={cn('flex h-9 w-full overflow-hidden rounded-md', met ? 'bg-primary/15' : 'bg-destructive', className)}
    >
      <span
        style={cssVars({ left: `${left}%` })}
        className="w-(--left) rounded-r-sm bg-primary transition-[width] duration-300 motion-reduce:transition-none"
      />
      {met && left < 100 && (
        <span className="ml-0.5 flex-1 bg-[repeating-linear-gradient(120deg,var(--primary)_0_3px,transparent_3px_9px)] opacity-35" />
      )}
    </span>
  );
}

type AllowanceRowProps = {
  name: string;
  /** Under the name: a state, a type or where the target comes from. */
  meta?: ReactNode;
  allowance: Allowance | null;
  /** Stands where the bar would be when there is no target. */
  fallback?: ReactNode;
  /** Stands where the remaining time would be when there is no target. */
  fallbackText?: ReactNode;
  expanded?: boolean;
  onToggle?: () => void;
  actions?: ReactNode;
  children?: ReactNode;
};

/** One line of the allowance layout, shared by the public status page and the SLA page so both read alike. */
export function AllowanceRow({
  name: label,
  meta,
  allowance,
  fallback,
  fallbackText,
  expanded: isExpanded,
  onToggle,
  actions,
  children,
}: AllowanceRowProps) {
  const { t } = useTranslation('common');
  const body = (
    <>
      <span className="min-w-0">
        <span className="block font-medium break-words text-foreground sm:truncate">{label}</span>
        {meta && <span className="block text-sm text-muted-foreground">{meta}</span>}
      </span>
      <span className="order-last col-span-2 sm:order-none sm:col-span-1">
        {allowance ? <AllowanceBar allowance={allowance} /> : fallback}
      </span>
      <span className="text-right tabular-nums">
        {allowance ? (
          <>
            <span className={cn('block font-semibold', allowance.met ? 'text-foreground' : 'text-destructive')}>
              {remainingText(t, allowance)}
            </span>
            <span className="block text-sm text-muted-foreground">{usedText(t, allowance)}</span>
          </>
        ) : (
          <span className="text-sm text-muted-foreground">{fallbackText}</span>
        )}
      </span>
    </>
  );
  const grid =
    'grid w-full flex-1 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-6 gap-y-3 py-4 text-left sm:grid-cols-[14rem_minmax(0,1fr)_13rem]';
  return (
    <li className="border-t border-border first:border-t-0">
      <div className="flex items-center gap-3">
        {onToggle ? (
          <PlainButton
            className={cn(grid, 'rounded-md transition-colors hover:bg-accent/40')}
            aria-expanded={isExpanded}
            onClick={onToggle}
          >
            {body}
          </PlainButton>
        ) : (
          <div className={grid}>{body}</div>
        )}
        {actions}
      </div>
      {isExpanded && <div className="pb-5 sm:pl-[15.5rem]">{children}</div>}
    </li>
  );
}

/** Names the figure, because a row falls back to its other one when the picked one has no target. */
export function AllowanceTargetText({ allowance, figure }: { allowance: Allowance; figure: AllowanceFigure }) {
  const { t } = useTranslation('common');
  return (
    <>
      {t(`allowance.${figure}`)}:{' '}
      {t('allowance.against', {
        percent: percentText(allowance.percent),
        target: percentText(allowance.targetPercent),
      })}
    </>
  );
}

/** Switches a list between the two promised figures. */
export function AllowanceFigurePicker({
  value,
  onChange,
}: {
  value: AllowanceFigure;
  onChange: (next: AllowanceFigure) => void;
}) {
  const { t } = useTranslation('common');
  return (
    <fieldset aria-label={t('allowance.measure')} className="flex gap-1 rounded-lg bg-muted p-1">
      {ALLOWANCE_FIGURES.map((figure) => (
        <PlainButton
          key={figure}
          aria-pressed={value === figure}
          onClick={() => onChange(figure)}
          className={cn(
            'flex-1 rounded-md px-4 py-2 text-left transition-colors',
            value === figure ? 'bg-card text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground',
          )}
        >
          <span className="block text-sm font-medium">{t(`allowance.${figure}`)}</span>
          <span className="block text-xs whitespace-nowrap">{t(`allowance.${figure}Hint`)}</span>
        </PlainButton>
      ))}
    </fieldset>
  );
}
