// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useState, type RefObject } from 'react';
import {
  consoleBox,
  consolePicture,
  nudgeConsole,
  observeConsolePicture,
  requestGuestSize,
  setConsoleDisplayMode,
  type ConsoleStatus,
} from '../console-sessions';
import { RESIZE_DEBOUNCE_MS, debounce, type ConsoleDisplayMode } from '../console-resize';
import { watchVncResize } from '../vnc-resize';

/**
 * Keeps a VNC console fitted to its box and reports a guest that does not follow it.
 *
 * The picture is refitted in both modes; only resize mode asks the guest to change. Entering
 * fullscreen, collapsing the sidebar or resizing a split pane all reach this through the box.
 */
export function useVncResize(
  vmId: string,
  screenRef: RefObject<HTMLDivElement | null>,
  consoleStatus: ConsoleStatus,
  mode: ConsoleDisplayMode,
): boolean {
  const [guestUnanswered, setGuestUnanswered] = useState(false);
  const following = consoleStatus === 'connected' && mode === 'resize';

  useEffect(() => {
    setConsoleDisplayMode(vmId, mode);
  }, [vmId, mode]);

  if (guestUnanswered && !following) setGuestUnanswered(false);

  useEffect(() => {
    const screenEl = screenRef.current;
    if (!screenEl || typeof ResizeObserver === 'undefined') return;
    const refit = debounce(() => nudgeConsole(vmId), RESIZE_DEBOUNCE_MS);
    const observer = new ResizeObserver(() => refit.call());
    observer.observe(screenEl);
    refit.call();
    return () => {
      refit.cancel();
      observer.disconnect();
    };
  }, [vmId, screenRef, consoleStatus]);

  useEffect(() => {
    const screenEl = screenRef.current;
    if (!following || !screenEl) return;
    const watcher = watchVncResize({
      box: () => consoleBox(vmId),
      picture: () => consolePicture(vmId),
      request: (size) => requestGuestSize(vmId, size),
      onUnanswered: setGuestUnanswered,
    });
    const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(() => watcher.boxChanged());
    observer?.observe(screenEl);
    const stopPicture = observeConsolePicture(vmId, watcher.pictureChanged);
    watcher.boxChanged();
    return () => {
      watcher.dispose();
      observer?.disconnect();
      stopPicture();
    };
  }, [vmId, screenRef, following]);

  return guestUnanswered;
}
