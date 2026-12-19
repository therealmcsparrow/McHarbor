// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { Secret } from './types';

/** Mirrors core/secrets ExpiringWithinDays: how close an expiry has to be to count as expiring. */
export const EXPIRING_WITHIN_DAYS = 14;

/** The "Rotate every" presets the form offers, in days. */
export const ROTATE_EVERY_PRESETS = [30, 90, 180, 365] as const;

export type DueFilter = 'all' | 'rotation' | 'expiring' | 'expired';

export const DUE_FILTERS: DueFilter[] = ['all', 'rotation', 'expiring', 'expired'];

const DAY_MS = 24 * 60 * 60 * 1000;

/** The lifecycle state the badges and filters read, from the server's dates. */
export function dueState(secret: Secret, now: Date = new Date()) {
  const at = now.getTime();
  const due = secret.rotationDueAt ? Date.parse(secret.rotationDueAt) : NaN;
  const expires = secret.expiresAt ? Date.parse(secret.expiresAt) : NaN;
  const expired = !Number.isNaN(expires) && expires <= at;
  return {
    rotationDue: !Number.isNaN(due) && due <= at,
    expired,
    expiring: !expired && !Number.isNaN(expires) && expires - at <= EXPIRING_WITHIN_DAYS * DAY_MS,
  };
}

export function matchesDue(secret: Secret, filter: DueFilter, now: Date = new Date()): boolean {
  if (filter === 'all') return true;
  const state = dueState(secret, now);
  if (filter === 'rotation') return state.rotationDue;
  if (filter === 'expiring') return state.expiring;
  return state.expired;
}

/** A secret is in a folder when its path is the folder or below it ("" is every secret). */
export function inFolder(secret: Secret, folder: string): boolean {
  if (!folder) return true;
  const group = (secret.group ?? '').toLowerCase();
  const f = folder.toLowerCase();
  return group === f || group.startsWith(`${f}/`);
}

/** Every tag used in the list, sorted, for the tag filter. */
export function tagsOf(secrets: Secret[]): string[] {
  return [...new Set(secrets.flatMap((s) => s.tags ?? []))].sort((a, b) => a.localeCompare(b));
}

/** Mirrors the server's tag grammar so the form can refuse a tag before the request. */
export const TAG_PATTERN = /^[a-z0-9][a-z0-9_.-]{0,31}$/;

/** Splits a comma or space separated tag field into normalised tags. */
export function parseTags(text: string): string[] {
  return [
    ...new Set(
      text
        .split(/[\s,]+/)
        .map((tag) => tag.trim().toLowerCase())
        .filter(Boolean),
    ),
  ];
}

/** The date part (YYYY-MM-DD) of a stored expiry, for a date input. */
export function expiryDateValue(expiresAt?: string): string {
  return expiresAt ? expiresAt.slice(0, 10) : '';
}

/** The editable lifecycle of a secret: an expiry date, a rotation interval and tags. */
export type LifecycleDraft = {
  /** YYYY-MM-DD or "" for none. */
  expiresAt: string;
  /** Days; 0 is none. */
  rotateEveryDays: number;
  /** Comma or space separated. */
  tagsText: string;
};

export const EMPTY_LIFECYCLE: LifecycleDraft = { expiresAt: '', rotateEveryDays: 0, tagsText: '' };

/** The tags in a draft that break the grammar; the form refuses to submit while there are any. */
export function invalidTags(draft: LifecycleDraft): string[] {
  return parseTags(draft.tagsText).filter((tag) => !TAG_PATTERN.test(tag));
}

export function draftFromSecret(secret: Secret | null | undefined): LifecycleDraft {
  if (!secret) return EMPTY_LIFECYCLE;
  return {
    expiresAt: expiryDateValue(secret.expiresAt),
    rotateEveryDays: secret.rotateEveryDays ?? 0,
    tagsText: (secret.tags ?? []).join(', '),
  };
}

/** The request fields for a draft: "" and 0 clear a date and an interval on PATCH. */
export function lifecyclePayload(draft: LifecycleDraft) {
  return { expiresAt: draft.expiresAt, rotateEveryDays: draft.rotateEveryDays, tags: parseTags(draft.tagsText) };
}

/** Only the lifecycle fields a draft changed, so a PATCH and its audit row name nothing else. */
export function lifecycleChanges(before: LifecycleDraft, after: LifecycleDraft) {
  const next = lifecyclePayload(after);
  const prev = lifecyclePayload(before);
  return {
    ...(next.expiresAt !== prev.expiresAt ? { expiresAt: next.expiresAt } : {}),
    ...(next.rotateEveryDays !== prev.rotateEveryDays ? { rotateEveryDays: next.rotateEveryDays } : {}),
    ...(next.tags.join(',') !== prev.tags.join(',') ? { tags: next.tags } : {}),
  };
}

/** Counts the due states across a list, for the header banner. */
export function dueCounts(secrets: Secret[], now: Date = new Date()) {
  let rotation = 0;
  let expiring = 0;
  let expired = 0;
  for (const secret of secrets) {
    const state = dueState(secret, now);
    if (state.rotationDue) rotation += 1;
    if (state.expiring) expiring += 1;
    if (state.expired) expired += 1;
  }
  return { rotation, expiring, expired };
}
