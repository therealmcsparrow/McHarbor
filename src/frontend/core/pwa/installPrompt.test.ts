// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { act, renderHook } from '@testing-library/react';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { captureInstallPrompt, resetInstallPromptForTests, useInstallPrompt } from './installPrompt';

function installEvent(outcome: 'accepted' | 'dismissed') {
  const evt = new Event('beforeinstallprompt', { cancelable: true }) as Event & {
    prompt: () => Promise<void>;
    userChoice: Promise<{ outcome: string }>;
  };
  evt.prompt = vi.fn().mockResolvedValue(undefined);
  evt.userChoice = Promise.resolve({ outcome });
  return evt;
}

describe('install prompt capture', () => {
  beforeAll(() => captureInstallPrompt());
  beforeEach(() => resetInstallPromptForTests());

  it('is unavailable until the browser offers an install', () => {
    const { result } = renderHook(() => useInstallPrompt());
    expect(result.current.canInstall).toBe(false);
  });

  it('keeps an event that fired before the page mounted and suppresses the mini-infobar', () => {
    const evt = installEvent('accepted');
    window.dispatchEvent(evt);
    expect(evt.defaultPrevented).toBe(true);
    const { result } = renderHook(() => useInstallPrompt());
    expect(result.current.canInstall).toBe(true);
  });

  it('prompts once, reports the choice and then hides the button', async () => {
    const evt = installEvent('dismissed');
    const { result } = renderHook(() => useInstallPrompt());
    act(() => {
      window.dispatchEvent(evt);
    });
    expect(result.current.canInstall).toBe(true);
    let outcome = '';
    await act(async () => {
      outcome = await result.current.install();
    });
    expect(outcome).toBe('dismissed');
    expect(evt.prompt).toHaveBeenCalledTimes(1);
    expect(result.current.canInstall).toBe(false);
    await expect(result.current.install()).resolves.toBe('unavailable');
  });

  it('forgets the event once the app is installed', () => {
    const { result } = renderHook(() => useInstallPrompt());
    act(() => {
      window.dispatchEvent(installEvent('accepted'));
    });
    act(() => {
      window.dispatchEvent(new Event('appinstalled'));
    });
    expect(result.current.canInstall).toBe(false);
  });
});
