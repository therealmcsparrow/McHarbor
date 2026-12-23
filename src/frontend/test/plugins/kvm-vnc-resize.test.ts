// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  VNC_ANSWER_MS,
  VNC_ASKS,
  VNC_OWN_CHANGE_MS,
  watchVncResize,
  type Size,
  type VncResizeWatcher,
} from '../../../plugins/Plugins/addon-kvm/frontend/src/vnc-resize';

const size = (width: number, height: number): Size => ({ width, height });

// A console on a page: the guest decides what a request turns into.
function consoleWith(start: Size, box: Size, answer: (asked: Size, now: Size) => Size) {
  const state = { picture: start, box, asked: [] as Size[], unanswered: false };
  let watcher: VncResizeWatcher | null = null;
  const show = (next: Size) => {
    const changed = next.width !== state.picture.width || next.height !== state.picture.height;
    state.picture = next;
    if (changed) watcher?.pictureChanged();
  };
  watcher = watchVncResize({
    box: () => state.box,
    picture: () => state.picture,
    request: (asked) => {
      state.asked.push(asked);
      setTimeout(() => show(answer(asked, state.picture)), 50);
    },
    onUnanswered: (unanswered) => {
      state.unanswered = unanswered;
    },
  });
  watcher.boxChanged();
  return { state, watcher, show };
}

// Debian's text installer on virtio-gpu: it takes sizes up to the framebuffer it booted
// with, and falls back to 800x600 for anything larger.
const textConsole = (max: Size) => (asked: Size) =>
  asked.width <= max.width && asked.height <= max.height ? asked : size(800, 600);

describe('a VNC guest asked to follow the window', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it('follows, and is asked once per change of the window', () => {
    const { state, watcher } = consoleWith(size(1280, 800), size(1400, 900), (asked) => asked);
    vi.advanceTimersByTime(10_000);
    expect(state.asked).toEqual([size(1400, 900)]);
    expect(state.unanswered).toBe(false);

    state.box = size(1600, 1000);
    watcher.boxChanged();
    watcher.boxChanged();
    vi.advanceTimersByTime(10_000);
    expect(state.asked).toHaveLength(2);
    expect(state.picture).toEqual(size(1600, 1000));
  });

  it('puts a text console back on the size it had, and leaves it alone', () => {
    const { state, watcher } = consoleWith(size(640, 480), size(1348, 622), textConsole(size(1348, 622)));
    vi.advanceTimersByTime(5_000);
    expect(state.picture).toEqual(size(1348, 622));

    state.box = size(1348, 666);
    watcher.boxChanged();
    vi.advanceTimersByTime(5_000);
    expect(state.asked.slice(1)).toEqual([size(1348, 666), size(1348, 622)]);
    expect(state.picture).toEqual(size(1348, 622));
    expect(state.unanswered).toBe(true);

    state.box = size(1348, 700);
    watcher.boxChanged();
    vi.advanceTimersByTime(60_000);
    expect(state.asked).toHaveLength(3);
  });

  it('stops asking a guest that never answers, such as a boot menu', () => {
    const { state } = consoleWith(size(640, 480), size(1348, 666), (_, now) => now);
    vi.advanceTimersByTime(60_000);
    expect(state.asked).toHaveLength(VNC_ASKS);
    expect(state.unanswered).toBe(true);
  });

  it('asks again once the guest changes by itself, such as a driver that loads', () => {
    let driver = false;
    const { state, show } = consoleWith(size(640, 480), size(1348, 666), (asked, now) => (driver ? asked : now));
    vi.advanceTimersByTime(VNC_ANSWER_MS * VNC_ASKS + VNC_OWN_CHANGE_MS + 1_000);
    expect(state.unanswered).toBe(true);

    driver = true;
    show(size(800, 600));
    vi.advanceTimersByTime(5_000);
    expect(state.picture).toEqual(size(1348, 666));
    expect(state.unanswered).toBe(false);
  });

  it('says nothing more after it is disposed', () => {
    const { state, watcher } = consoleWith(size(640, 480), size(1348, 666), (_, now) => now);
    watcher.dispose();
    vi.advanceTimersByTime(10_000);
    expect(state.asked).toHaveLength(0);
  });
});
