// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { ConfigExportCard } from './ConfigExportCard';
import { ConfigGitSourceCard } from './ConfigGitSourceCard';
import { ConfigImportCard } from './ConfigImportCard';
import { ConfigRunsCard } from './ConfigRunsCard';
import { StackGitBackupCard } from './StackGitBackupCard';

export function ConfigSyncTab() {
  return (
    <div className="space-y-6">
      <ConfigExportCard />
      <ConfigImportCard />
      <ConfigGitSourceCard />
      <ConfigRunsCard />
      <StackGitBackupCard />
    </div>
  );
}
