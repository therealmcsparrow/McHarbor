// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** Mirrors `validateGuestName` in the backend's scan.go and returns its error codes, so the form refuses what the server would. */
export function guestNameErrorKey(nameValue: string): string | null {
  if (nameValue === '') return 'err.vm.name_required';
  if (Array.from(nameValue).length > 120) return 'err.vm.name_too_long';
  for (const char of nameValue) {
    const code = char.codePointAt(0) ?? 0;
    if (code < 0x20 || code === 0x7f) return 'err.vm.name_invalid';
  }
  return null;
}
