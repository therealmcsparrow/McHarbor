// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** The bounds the server enforces on a sleep policy. */
export const SLEEP_MIN_IDLE_MINUTES = 1;
export const SLEEP_MAX_IDLE_MINUTES = 7 * 24 * 60;
export const SLEEP_MIN_HOLD_SECONDS = 5;
export const SLEEP_MAX_HOLD_SECONDS = 300;

export type SleepState = 'awake' | 'asleep' | 'waking';

export type SleepPolicy = {
  stackName: string;
  enabled: boolean;
  idleMinutes: number;
  holdSeconds: number;
  wakeUrl: string;
};

export type SleepView = SleepPolicy & {
  id: string;
  environmentId: string;
  state: SleepState;
  lastRequestAt: string;
  sleptAt: string;
  wokeAt: string;
  /** A note code (no_route, self, deploy_in_progress, no_ingress) or the cause of a failed sleep or wake. */
  lastError: string;
  updatedBy: string;
  updatedAt: string;
  configured: boolean;
  hosts: string[];
  ingressAvailable: boolean;
  self: boolean;
  defaultWakeUrl: string;
};

export type SleepProblem = 'idle' | 'hold' | 'wakeUrl' | null;

/** What the server would refuse in a draft, checked before it is sent. */
export function sleepProblem(p: SleepPolicy, defaultWakeUrl: string): SleepProblem {
  if (
    !Number.isInteger(p.idleMinutes) ||
    p.idleMinutes < SLEEP_MIN_IDLE_MINUTES ||
    p.idleMinutes > SLEEP_MAX_IDLE_MINUTES
  ) {
    return 'idle';
  }
  if (
    !Number.isInteger(p.holdSeconds) ||
    p.holdSeconds < SLEEP_MIN_HOLD_SECONDS ||
    p.holdSeconds > SLEEP_MAX_HOLD_SECONDS
  ) {
    return 'hold';
  }
  const wake = p.wakeUrl.trim();
  if (wake !== '' && !/^https?:\/\/[A-Za-z0-9][A-Za-z0-9_.-]*(:\d{1,5})?\/?$/.test(wake)) {
    return 'wakeUrl';
  }
  if (p.enabled && wake === '' && defaultWakeUrl === '') {
    return 'wakeUrl';
  }
  return null;
}
