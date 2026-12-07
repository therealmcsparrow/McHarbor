// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/**
 * The folder a stack claims under the data root. Must stay in sync with `dataRootName` in
 * `src/backend/modules/appstore/catalog_dataroot.go`, or the preview names a folder the install never uses.
 */
export function stackFolderName(stackName: string): string {
  const folder = stackName
    .replace(/[^a-zA-Z0-9_-]/g, '-')
    .replace(/^-+|-+$/g, '')
    .toLowerCase();
  return folder === '' ? 'stack' : folder;
}

/**
 * The Compose service an App Store install renders, which is also its data folder below the stack.
 * Must stay in sync with `sanitizeServiceName` in `src/backend/modules/appstore/catalog.go`.
 */
export function appServiceName(stackName: string): string {
  const service = stackName
    .toLowerCase()
    .replace(/ /g, '-')
    .replace(/[^a-z0-9_-]/g, '')
    .replace(/^[-_]+|[-_]+$/g, '');
  return service === '' ? 'app' : service;
}
