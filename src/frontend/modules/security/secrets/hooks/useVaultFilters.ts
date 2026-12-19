// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { FOLDER_ALL, FOLDER_NONE } from '../folderPath';
import { dueCounts, inFolder, matchesDue, tagsOf, type DueFilter } from '../lifecycle';
import type { Secret } from '../types';

/** The vault page's folder, due, tag and unused filters over the loaded list. */
export function useVaultFilters(secrets: Secret[]) {
  const [folder, setFolder] = useState<string>(FOLDER_ALL);
  const [due, setDue] = useState<DueFilter>('all');
  const [tag, setTag] = useState('');
  const [unusedOnly, setUnusedOnly] = useState(false);

  const tags = useMemo(() => tagsOf(secrets), [secrets]);
  const counts = useMemo(() => dueCounts(secrets), [secrets]);
  const ungrouped = useMemo(() => secrets.filter((s) => !s.group).length, [secrets]);
  const visible = useMemo(
    () =>
      secrets.filter(
        (secret) =>
          (folder === FOLDER_NONE ? !secret.group : inFolder(secret, folder)) &&
          matchesDue(secret, due) &&
          (!tag || (secret.tags ?? []).includes(tag)) &&
          (!unusedOnly || secret.unused),
      ),
    [secrets, folder, due, tag, unusedOnly],
  );

  return { folder, setFolder, due, setDue, tag, setTag, unusedOnly, setUnusedOnly, tags, counts, ungrouped, visible };
}
