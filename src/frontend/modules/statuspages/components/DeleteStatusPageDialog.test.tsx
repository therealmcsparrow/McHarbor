// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { DeleteStatusPageDialog } from './DeleteStatusPageDialog';
import { describeDestructiveDialog } from '../../../test/destructive';

describeDestructiveDialog({
  name: 'DeleteStatusPageDialog',
  method: 'delete',
  path: '*/api/status-pages/page-1',
  permission: 'status_pages.manage',
  confirmLabel: 'Delete',
  render: ({ onOpenChange, onSuccess }) => (
    <DeleteStatusPageDialog page={{ id: 'page-1', title: 'Main' }} onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});
