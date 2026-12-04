// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { RemoveStatusPageHostnameDialog } from './RemoveStatusPageHostnameDialog';
import { describeDestructiveDialog } from '../../../test/destructive';

describeDestructiveDialog({
  name: 'RemoveStatusPageHostnameDialog',
  method: 'delete',
  path: '*/api/status-pages/page-1/hostname',
  permission: 'status_pages.manage',
  confirmLabel: 'Remove domain',
  render: ({ onOpenChange, onSuccess }) => (
    <RemoveStatusPageHostnameDialog
      page={{ id: 'page-1', customHostname: 'status.example.com' }}
      onOpenChange={onOpenChange}
      onSuccess={onSuccess}
    />
  ),
});
