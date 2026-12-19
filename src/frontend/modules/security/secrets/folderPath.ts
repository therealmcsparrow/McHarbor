// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { SecretFolder } from './types';

/** The tree's two pseudo-folders: every secret, and the ones in no folder. */
export const FOLDER_ALL = '';
export const FOLDER_NONE = '__none__';

/** Mirrors core/secrets ValidateFolderPath: at most four segments, each a letter or digit then
 *  letters, digits, spaces, dots, dashes or underscores, 64 characters in all. "" is no folder. */
const SEGMENT = /^[A-Za-z0-9][A-Za-z0-9 ._-]{0,31}$/;

export function normalizeFolderPath(path: string): string {
  return path
    .trim()
    .replace(/^\/+|\/+$/g, '')
    .split('/')
    .map((segment) => segment.trim())
    .join('/');
}

export function folderPathValid(path: string): boolean {
  const normalized = normalizeFolderPath(path);
  if (normalized === '') return true;
  if (normalized.length > 64) return false;
  const segments = normalized.split('/');
  return segments.length <= 4 && segments.every((segment) => SEGMENT.test(segment));
}

export function folderDepth(path: string): number {
  return path ? path.split('/').length - 1 : 0;
}

export function folderLeaf(path: string): string {
  const i = path.lastIndexOf('/');
  return i >= 0 ? path.slice(i + 1) : path;
}

/** Whether path is folder or below it. Folder paths compare case-insensitively, as on the server. */
export function underFolder(path: string, folder: string): boolean {
  const p = path.toLowerCase();
  const f = folder.toLowerCase();
  return p === f || p.startsWith(`${f}/`);
}

/** Whether a path sits under a folder that carries grants (itself included), for the lock badge
 *  and the move warning. A new subfolder of a restricted folder is restricted too. */
export function isRestrictedPath(folders: SecretFolder[], path: string | undefined): boolean {
  if (!path) return false;
  return folders.some((folder) => folder.hasGrants && underFolder(path, folder.path));
}

/** The folder a path counts towards when it lists everything under a folder: itself and below. */
export function countUnder(folders: SecretFolder[], path: string): number {
  return folders
    .filter((folder) => underFolder(folder.path, path))
    .reduce((sum, folder) => sum + folder.secretCount, 0);
}
