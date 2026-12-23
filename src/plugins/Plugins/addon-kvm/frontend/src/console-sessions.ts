// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import RFBModule from '@novnc/novnc/lib/rfb.js';
import { AGENT_MOVED_REOPEN_DELAY_MS, shouldReopenAfterMove } from '@resources/utils/agentMoved';
import type { ConsoleDisplayMode } from './console-resize';
import type { Size } from './vnc-resize';

// `lib/rfb.js` is Babel-transpiled CommonJS and esbuild's node-mode interop
// puts the whole exports object on `.default`, so the import lands one level
// above the class and `new RFB(...)` throws 'is not a constructor'.
// eslint-disable-next-line mcharbor/no-restricted-syntax -- unavoidable cast: CJS interop shape that noVNC's typings do not describe
const RFB = ((RFBModule as unknown as { default?: typeof RFBModule }).default ?? RFBModule) as typeof RFBModule;

type RFBInstance = InstanceType<typeof RFBModule>;

export type ConsoleStatus = 'idle' | 'connecting' | 'connected' | 'disconnected' | 'error';

export interface ConsoleSnapshot {
  status: ConsoleStatus;
  detail: string;
  viewers: number;
}

interface Session {
  container: HTMLDivElement;
  rfb: RFBInstance | null;
  /** Bumped by every start and teardown, so events from a replaced socket are dropped. */
  generation: number;
  mode: ConsoleDisplayMode;
  snapshot: ConsoleSnapshot;
  listeners: Set<() => void>;
  /** Reopens in a row after the agent moved; reset by a connect that succeeds. */
  reopens: number;
  reopenTimer: number;
}

const IDLE: ConsoleSnapshot = { status: 'idle', detail: '', viewers: 0 };

const closeGrace = 1500;

const sessions = new Map<string, Session>();

function session(vmId: string): Session {
  let found = sessions.get(vmId);
  if (!found) {
    const container = document.createElement('div');
    container.className = 'h-full w-full';
    found = {
      container,
      rfb: null,
      generation: 0,
      mode: 'resize',
      snapshot: IDLE,
      listeners: new Set(),
      reopens: 0,
      reopenTimer: 0,
    };
    sessions.set(vmId, found);
  }
  return found;
}

function update(vmId: string, patch: Partial<ConsoleSnapshot>): void {
  const current = session(vmId);
  current.snapshot = { ...current.snapshot, ...patch };
  for (const listener of current.listeners) listener();
}

let parkingLot: HTMLDivElement | null = null;

function parking(): HTMLDivElement {
  if (!parkingLot) {
    const lot = document.createElement('div');
    lot.setAttribute('aria-hidden', 'true');
    lot.style.position = 'fixed';
    lot.style.left = '-10000px';
    lot.style.top = '0';
    lot.style.width = '0';
    lot.style.height = '0';
    lot.style.pointerEvents = 'none';
    document.body.appendChild(lot);
    parkingLot = lot;
  }
  return parkingLot;
}

export function attachConsole(vmId: string, host: HTMLElement): void {
  const current = session(vmId);
  current.container.style.width = '';
  current.container.style.height = '';
  host.appendChild(current.container);
  nudgeConsole(vmId);
}

export function detachConsole(vmId: string): void {
  const current = sessions.get(vmId);
  if (!current) return;

  // The parking lot is zero-sized and noVNC still reacts to window resizes
  // while parked, so the container keeps its last on-screen size.
  const rect = current.container.getBoundingClientRect();
  if (rect.width > 0 && rect.height > 0) {
    current.container.style.width = `${Math.round(rect.width)}px`;
    current.container.style.height = `${Math.round(rect.height)}px`;
  }
  parking().appendChild(current.container);
}

export function subscribeConsole(vmId: string, listener: () => void): () => void {
  const current = session(vmId);
  current.listeners.add(listener);
  return () => {
    current.listeners.delete(listener);
  };
}

export function consoleSnapshot(vmId: string): ConsoleSnapshot {
  return sessions.get(vmId)?.snapshot ?? IDLE;
}

export function consoleRFB(vmId: string): RFBInstance | null {
  return sessions.get(vmId)?.rfb ?? null;
}

export function isConsoleLive(vmId: string): boolean {
  const statusValue = consoleSnapshot(vmId).status;
  return statusValue === 'connected' || statusValue === 'connecting';
}

/**
 * Opens the console on url. `reopen`, when given, is called after the server closed the socket
 * because the guest's agent moved to another node: it issues a fresh ticket and starts again,
 * which reaches the agent where it reconnected.
 */
export function startConsole(vmId: string, url: string, viewers: number, reopen?: () => void): void {
  const current = session(vmId);
  const generation = ++current.generation;
  cancelReopen(current);
  update(vmId, { status: 'connecting', detail: '', viewers });

  current.container.replaceChildren();

  try {
    // The socket is opened here rather than by noVNC so its close code can be read: noVNC's
    // disconnect event only says whether the close was clean.
    const socket = new WebSocket(url);
    let socketClose: CloseEvent | null = null;
    socket.addEventListener('close', (evt) => {
      socketClose = evt;
    });
    const rfb = new RFB(current.container, socket, {});
    applyScale(rfb);
    rfb.addEventListener('connect', () => {
      if (current.generation !== generation) return;
      current.reopens = 0;
      update(vmId, { status: 'connected', detail: '' });
      nudgeConsole(vmId);
    });
    rfb.addEventListener('disconnect', (evt) => {
      if (current.generation !== generation) return;
      const clean = (evt as CustomEvent<{ clean?: boolean }>).detail?.clean;
      current.rfb = null;
      const serverClose: CloseEvent | null = socketClose;
      if (reopen && serverClose && shouldReopenAfterMove(serverClose.code, current.reopens)) {
        current.reopens += 1;
        update(vmId, { status: 'connecting', detail: serverClose.reason });
        current.reopenTimer = window.setTimeout(() => {
          current.reopenTimer = 0;
          if (current.generation === generation) reopen();
        }, AGENT_MOVED_REOPEN_DELAY_MS);
        return;
      }
      update(vmId, { status: clean ? 'disconnected' : 'error' });
    });
    current.rfb = rfb;
  } catch (error) {
    update(vmId, {
      status: 'error',
      detail: error instanceof Error ? error.message : String(error),
    });
  }
}

export function failConsole(vmId: string, detail: string): void {
  update(vmId, { status: 'error', detail });
}

export function closeConsole(vmId: string): Promise<void> {
  const current = sessions.get(vmId);
  if (!current) return Promise.resolve();
  return teardown(current);
}

export function stopConsole(vmId: string): void {
  const current = sessions.get(vmId);
  if (!current) return;
  cancelReopen(current);
  current.reopens = 0;
  void teardown(current);
  update(vmId, { status: 'idle', detail: '', viewers: 0 });
}

function cancelReopen(current: Session): void {
  if (current.reopenTimer) {
    window.clearTimeout(current.reopenTimer);
    current.reopenTimer = 0;
  }
}

function teardown(current: Session): Promise<void> {
  const rfb = current.rfb;
  if (!rfb) return Promise.resolve();

  current.rfb = null;
  current.generation += 1;

  return new Promise<void>((resolve) => {
    let timer = 0;
    let settled = false;
    const done = () => {
      if (settled) return;
      settled = true;
      window.clearTimeout(timer);
      resolve();
    };

    rfb.addEventListener('disconnect', done);
    timer = window.setTimeout(done, closeGrace);
    try {
      rfb.disconnect();
    } catch {
      done();
    }
  });
}

/**
 * Scaling is on in both modes, so the picture always fits. noVNC's own resizing stays off: it
 * asks again after every answer and every window event, which a text console cannot keep up
 * with, so requestGuestSize is the only thing that asks (see vnc-resize.ts).
 */
function applyScale(rfb: RFBInstance): void {
  rfb.scaleViewport = true;
  rfb.resizeSession = false;
}

/** Sets how one console fits its window; a live session switches at once. */
export function setConsoleDisplayMode(vmId: string, mode: ConsoleDisplayMode): void {
  const current = session(vmId);
  if (current.mode === mode) return;
  current.mode = mode;
  nudgeConsole(vmId);
}

/**
 * The guest's resolution, or null without a live picture. noVNC sizes its canvas to the
 * framebuffer and scales it with CSS, so the canvas attributes are the guest's.
 */
export function consolePicture(vmId: string): Size | null {
  const current = sessions.get(vmId);
  if (!current?.rfb || current.snapshot.status !== 'connected') return null;
  const canvas = current.container.querySelector('canvas');
  return canvas && canvas.width > 0 && canvas.height > 0 ? { width: canvas.width, height: canvas.height } : null;
}

/** The box the console is drawn in, or null while it has no size. */
export function consoleBox(vmId: string): Size | null {
  const box = sessions.get(vmId)?.container.getBoundingClientRect();
  return box && box.width > 0 && box.height > 0
    ? { width: Math.floor(box.width), height: Math.floor(box.height) }
    : null;
}

/** Calls back whenever the guest changes resolution. */
export function observeConsolePicture(vmId: string, onChange: () => void): () => void {
  const observer = new MutationObserver(onChange);
  observer.observe(session(vmId).container, { subtree: true, attributes: true, attributeFilter: ['width', 'height'] });
  return () => observer.disconnect();
}

/**
 * Asks the guest for one resolution, once.
 *
 * noVNC (pinned in package.json) only ever asks for the size of its own element, through
 * _screenSize, and does so when resizeSession is switched on. The size is swapped in for that
 * one call, so a guest can also be put back on a size that is not the window's.
 */
export function requestGuestSize(vmId: string, size: Size): void {
  const rfb = sessions.get(vmId)?.rfb as (RFBInstance & { _screenSize?: () => { w: number; h: number } }) | null;
  if (!rfb || consoleSnapshot(vmId).status !== 'connected') return;
  rfb._screenSize = () => ({ w: size.width, h: size.height });
  try {
    rfb.resizeSession = true;
  } finally {
    delete rfb._screenSize;
    rfb.resizeSession = false;
  }
}

/**
 * Make noVNC recompute its scale.
 *
 * `scaleViewport` recalculates on the window's resize event and nothing else —
 * it does not watch the element. The console container settles to its real
 * height after the socket connects, which fires no window resize, so the canvas
 * kept the size it had at connect time and the screen looked blank until a
 * fullscreen round trip finally produced one. Re-assigning the two properties
 * reaches one connection where a window event would reach every parked one too.
 */
export function nudgeConsole(vmId: string): void {
  const current = sessions.get(vmId);
  if (!current?.rfb || current.snapshot.status !== 'connected') return;
  const rfb = current.rfb;

  requestAnimationFrame(() => {
    if (current.rfb !== rfb) return;
    try {
      applyScale(rfb);
    } catch {
      // noVNC throws when the session closed between the frame request and here; the next connect re-applies both.
    }
  });
}
