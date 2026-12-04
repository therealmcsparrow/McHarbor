// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it, vi } from 'vitest';
import { ackActions, parseAck, performAck } from './ackAction';

const valid = {
  path: '/api/alerts/a1/acknowledge',
  body: { environmentId: 'e1', subjectId: 'c1' },
  label: 'Bevestigen',
};

function request() {
  const ack = parseAck(valid);
  if (!ack) throw new Error('fixture must parse');
  return ack;
}

describe('notification acknowledge action', () => {
  it('accepts only a same-origin API path', () => {
    expect(parseAck(valid)).toEqual(valid);
    for (const path of ['https://evil.example/api/x', '//evil.example/api/x', '/api/../admin', '/oncall', '/api//x']) {
      expect(parseAck({ ...valid, path })).toBeNull();
    }
    expect(parseAck(null)).toBeNull();
    expect(parseAck({ path: valid.path })).toBeNull();
  });

  it('offers the action only when the payload carries an ack, titled in the recipient language', () => {
    expect(ackActions(null)).toEqual([]);
    expect(ackActions(parseAck(valid))).toEqual([{ action: 'ack', title: 'Bevestigen' }]);
  });

  it('posts the body with the session cookie and reports success without opening the app', async () => {
    const send = vi.fn().mockResolvedValue(new Response('{}', { status: 200 }));
    await expect(performAck(request(), send)).resolves.toBe('acknowledged');
    expect(send).toHaveBeenCalledWith(
      valid.path,
      expect.objectContaining({ method: 'POST', credentials: 'same-origin' }),
    );
    const init = send.mock.calls[0]?.[1] as { body: string };
    expect(JSON.parse(init.body)).toEqual(valid.body);
  });

  it('falls back to opening the item on a refusal or a network failure', async () => {
    const refused = vi.fn().mockResolvedValue(new Response('{}', { status: 403 }));
    await expect(performAck(request(), refused)).resolves.toBe('fallback');
    const offline = vi.fn().mockRejectedValue(new TypeError('offline'));
    await expect(performAck(request(), offline)).resolves.toBe('fallback');
  });
});
