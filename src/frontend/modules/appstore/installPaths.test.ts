// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { appServiceName, stackFolderName } from './installPaths';

describe('stackFolderName', () => {
  it.each([
    ['send', 'send'],
    ['My App', 'my-app'],
    ['web.v2', 'web-v2'],
    ['--Nextcloud--', 'nextcloud'],
    ['', 'stack'],
    ['!!!', 'stack'],
  ])('%j -> %j', (input, want) => {
    expect(stackFolderName(input)).toBe(want);
  });
});

describe('appServiceName', () => {
  it.each([
    ['send', 'send'],
    ['My App', 'my-app'],
    ['web.v2', 'webv2'],
    ['_db_', 'db'],
    ['', 'app'],
    ['!!!', 'app'],
  ])('%j -> %j', (input, want) => {
    expect(appServiceName(input)).toBe(want);
  });
});
