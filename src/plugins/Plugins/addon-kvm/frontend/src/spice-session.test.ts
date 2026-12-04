// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AGENT_MOVED_CLOSE_CODE } from '@resources/utils/agentMoved';
import { openSpice } from './spice-session';

// Stands in for the browser socket spice-html5 opens; only the socket is faked, so the real
// session module and the real spice-html5 connection run.
class FakeSocket extends EventTarget {
  static opened: FakeSocket[] = [];
  binaryType = 'arraybuffer';
  readyState = 0;
  constructor(public url: string) {
    super();
    FakeSocket.opened.push(this);
  }
  send() {}
  close() {
    this.readyState = 3;
  }
}

beforeEach(() => {
  // spice-html5's bundled RNG reads jsdom's navigator (appVersion 4.0) as Netscape 4 and calls
  // the long-gone window.crypto.random; a real browser reports 5.0.
  vi.spyOn(navigator, 'appVersion', 'get').mockReturnValue('5.0');
  FakeSocket.opened = [];
  vi.stubGlobal('WebSocket', FakeSocket);
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('openSpice', () => {
  it('hands the main channel socket close code to onClosed', async () => {
    const onClosed = vi.fn();
    const screenEl = document.createElement('div');
    await openSpice({
      screenEl,
      urls: ['wss://host/spice/main'],
      onConnected: () => {},
      onError: () => {},
      onClosed,
    });
    expect(FakeSocket.opened).toHaveLength(1);
    FakeSocket.opened[0]?.dispatchEvent(new CloseEvent('close', { code: AGENT_MOVED_CLOSE_CODE }));
    expect(onClosed).toHaveBeenCalledWith(AGENT_MOVED_CLOSE_CODE);
  });
});
