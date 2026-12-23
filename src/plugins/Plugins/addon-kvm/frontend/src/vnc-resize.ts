// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { RESIZE_DEBOUNCE_MS, debounce, followsWindow } from './console-resize';

export interface Size {
  width: number;
  height: number;
}

/** How long a guest gets to answer one request before it is judged. */
export const VNC_ANSWER_MS = 1500;

/** noVNC drops a request made while an earlier one is in flight, so a silent guest is asked twice. */
export const VNC_ASKS = 2;

/** A picture that changes this long after the last request changed on the guest's own account. */
export const VNC_OWN_CHANGE_MS = 4000;

export interface VncResizeOptions {
  /** The console's box on the page, or null while it has no size. */
  box: () => Size | null;
  /** The guest's current resolution, or null without a live picture. */
  picture: () => Size | null;
  request: (size: Size) => void;
  /** True once the guest is known not to follow the window. */
  onUnanswered: (unanswered: boolean) => void;
}

export interface VncResizeWatcher {
  boxChanged: () => void;
  pictureChanged: () => void;
  dispose: () => void;
}

const same = (a: Size | null, b: Size | null) => a?.width === b?.width && a?.height === b?.height;
const fits = (a: Size, b: Size) => followsWindow(a.width, a.height, b.width, b.height);

/**
 * Asks a VNC guest to follow the window, and knows when to stop.
 *
 * A desktop takes any size. A text console (an installer menu, a login prompt) keeps the
 * framebuffer it booted with: asked for more, it falls back to a small mode that cuts its
 * screen off. So a guest that answers with another size than asked is put back on the last
 * size it did take and left alone, and the picture is scaled. It is asked again only after it
 * changes resolution by itself, which is what loading a driver or a desktop looks like.
 */
export function watchVncResize({ box, picture, request, onUnanswered }: VncResizeOptions): VncResizeWatcher {
  let lastGood: Size | null = null;
  let before: Size | null = null;
  let asks = 0;
  let askedAt = Number.NEGATIVE_INFINITY;
  let gaveUp = false;
  let judging: ReturnType<typeof setTimeout> | undefined;

  const accept = (size: Size) => {
    lastGood = size;
    asks = 0;
    gaveUp = false;
    clearTimeout(judging);
    onUnanswered(false);
  };

  const ask = () => {
    const wanted = box();
    const shown = picture();
    if (!wanted || !shown || gaveUp) return;
    if (fits(shown, wanted)) {
      accept(shown);
      return;
    }
    before = shown;
    asks += 1;
    askedAt = Date.now();
    request(wanted);
    clearTimeout(judging);
    judging = setTimeout(judge, VNC_ANSWER_MS);
  };

  const judge = () => {
    const wanted = box();
    const shown = picture();
    if (!wanted || !shown) return;
    if (fits(shown, wanted)) {
      accept(shown);
      return;
    }
    if (same(shown, before)) {
      if (asks < VNC_ASKS) ask();
      else onUnanswered(true);
      return;
    }
    gaveUp = true;
    onUnanswered(true);
    if (lastGood && !same(shown, lastGood)) {
      askedAt = Date.now();
      request(lastGood);
    }
  };

  const settled = debounce(() => {
    asks = 0;
    ask();
  }, RESIZE_DEBOUNCE_MS);

  return {
    boxChanged: settled.call,
    pictureChanged: () => {
      const wanted = box();
      const shown = picture();
      if (!wanted || !shown) return;
      if (fits(shown, wanted)) {
        accept(shown);
        return;
      }
      if (Date.now() - askedAt < VNC_OWN_CHANGE_MS) return;
      gaveUp = false;
      settled.call();
    },
    dispose: () => {
      settled.cancel();
      clearTimeout(judging);
    },
  };
}
