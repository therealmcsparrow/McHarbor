// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export const ACK_ACTION = 'ack';

export type AckRequest = { path: string; body: Record<string, string>; label?: string };

export type AckOutcome = 'acknowledged' | 'fallback';

/** Accepts only a same-origin API path, so a crafted payload cannot aim the worker's cookie-bearing POST elsewhere. */
export function parseAck(raw: unknown): AckRequest | null {
  if (typeof raw !== 'object' || raw === null) return null;
  const { path, body, label } = raw as { path?: unknown; body?: unknown; label?: unknown };
  if (typeof path !== 'string' || !path.startsWith('/api/') || path.includes('//') || path.includes('..')) return null;
  if (typeof body !== 'object' || body === null) return null;
  const clean: Record<string, string> = {};
  for (const [k, v] of Object.entries(body)) {
    if (typeof v === 'string') clean[k] = v;
  }
  return { path, body: clean, label: typeof label === 'string' && label ? label : undefined };
}

export function ackActions(ack: AckRequest | null): { action: string; title: string }[] {
  return ack ? [{ action: ACK_ACTION, title: ack.label ?? 'Acknowledge' }] : [];
}

/** Any refusal or network failure falls back, so the operator lands on the item instead of a silent miss. */
export async function performAck(ack: AckRequest, send: typeof fetch = fetch): Promise<AckOutcome> {
  try {
    const res = await send(ack.path, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(ack.body),
    });
    return res.ok ? 'acknowledged' : 'fallback';
  } catch {
    return 'fallback';
  }
}
