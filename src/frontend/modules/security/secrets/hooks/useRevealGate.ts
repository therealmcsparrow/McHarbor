// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useState } from 'react';
import type { Secret } from '../types';
import type { ApprovalRequest } from '../../hooks/useApprovals';
import { REVEAL_REDEEM_WINDOW_MS, useMyRevealRequest } from './useSecretPolicy';

/**
 * Where a reveal stands under the secret's policy: `open` reveals as before, `never` cannot,
 * `request` must ask a second person, `waiting` has asked, and `approved` may reveal once
 * within the redeem window that started with the last approval.
 */
export type RevealGateState = 'open' | 'never' | 'request' | 'waiting' | 'approved';

export type RevealGate = {
  state: RevealGateState;
  request: ApprovalRequest | null;
  /** Seconds left to reveal an approved request. */
  secondsLeft: number;
};

function windowLeft(request: ApprovalRequest | null, now: number): number {
  if (!request || request.status !== 'approved' || !request.decidedAt) return 0;
  const end = new Date(request.decidedAt).getTime() + REVEAL_REDEEM_WINDOW_MS;
  return Math.max(0, Math.floor((end - now) / 1000));
}

export function useRevealGate(isOpen: boolean, secret: Secret | null): RevealGate {
  const mode = secret?.policy?.revealMode ?? 'default';
  const twoPerson = isOpen && mode === 'two_person';
  const { data: request = null } = useMyRevealRequest(twoPerson ? (secret?.id ?? null) : null);
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    if (!twoPerson || request?.status !== 'approved') return;
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [twoPerson, request?.status]);

  if (mode === 'never') return { state: 'never', request: null, secondsLeft: 0 };
  if (mode !== 'two_person') return { state: 'open', request: null, secondsLeft: 0 };
  if (request?.status === 'pending') return { state: 'waiting', request, secondsLeft: 0 };
  const secondsLeft = windowLeft(request, now);
  if (request && secondsLeft > 0) return { state: 'approved', request, secondsLeft };
  // An approval whose window has lapsed is still open on the server until it expires; keep it so
  // the dialog can withdraw it while the user asks again.
  return { state: 'request', request, secondsLeft: 0 };
}

/** Formats seconds as m:ss for the "reveal within" countdown. */
export function formatCountdown(seconds: number): string {
  const m = Math.floor(seconds / 60);
  const s = seconds % 60;
  return `${m}:${String(s).padStart(2, '0')}`;
}
