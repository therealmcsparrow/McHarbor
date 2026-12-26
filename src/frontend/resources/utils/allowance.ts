// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { TFunction } from 'i18next';

/** One promised percentage: how many minutes it leaves free over the window, and how many are used. */
export type Allowance = {
  targetPercent: number;
  percent: number;
  allowedMinutes: number;
  usedMinutes: number;
  met: boolean;
};

export const ALLOWANCE_FIGURES = ['uptime', 'availability'] as const;

export type AllowanceFigure = (typeof ALLOWANCE_FIGURES)[number];

export type FigureAllowance = { figure: AllowanceFigure; allowance: Allowance };

/** The picked figure, or the other one when only that has a target, so a target is never hidden by the switch. */
export function pickAllowance(
  figures: Record<AllowanceFigure, Allowance | null> | null,
  figure: AllowanceFigure,
): FigureAllowance | null {
  const other = figure === 'uptime' ? 'availability' : 'uptime';
  for (const candidate of [figure, other] as const) {
    const allowance = figures?.[candidate];
    if (allowance) return { figure: candidate, allowance };
  }
  return null;
}

/** Minutes as "14 h 5 min"; `t` must resolve the common namespace. */
export function minutesText(t: TFunction, minutes: number): string {
  const total = Math.max(0, Math.round(minutes));
  const h = Math.floor(total / 60);
  const m = total % 60;
  if (h === 0) return t('allowance.minutes', { m, ns: 'common' });
  if (m === 0) return t('allowance.hours', { h, ns: 'common' });
  return t('allowance.hoursMinutes', { h, m, ns: 'common' });
}

/** Rounded towards failure: a figure just under its target never prints as the target. */
export function percentText(percent: number): string {
  return String(Math.floor(percent * 1000 + 1e-6) / 1000);
}

/** "3 h left" or "2 h over the limit". `met` decides, so whole minutes cannot turn a breach into "0 min left". */
export function remainingText(t: TFunction, a: Allowance): string {
  const gap = a.allowedMinutes - a.usedMinutes;
  return a.met
    ? t('allowance.left', { time: minutesText(t, gap), ns: 'common' })
    : t('allowance.over', { time: minutesText(t, Math.max(1, -gap)), ns: 'common' });
}

export function usedText(t: TFunction, a: Allowance): string {
  const allowed = minutesText(t, a.allowedMinutes);
  return a.usedMinutes === 0
    ? t('allowance.unused', { allowed, ns: 'common' })
    : t('allowance.used', { used: minutesText(t, a.usedMinutes), allowed, ns: 'common' });
}
