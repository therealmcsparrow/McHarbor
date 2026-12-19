// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconKey } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { PERM } from '@core/auth/permissionKeys';
import { usePermission } from '@core/auth/usePermission';
import type { CreateAPIKeyResult } from '../hooks/useAPIKeys';
import { APIKeyFormDialog } from './APIKeyFormDialog';
import { APIKeyTokenDialog } from './APIKeyTokenDialog';

type ServicePrincipalKeyActionProps = {
  /** The service principal the key is minted for. */
  userId: string;
};

/**
 * ServicePrincipalKeyAction is the "Create API key" button on a service
 * principal's page. A service principal has no password and no session, so
 * an API key is the only way it ever authenticates. The key is shown once,
 * in the same token dialog as every other key; the server stores only its
 * hash. The grants are checked against the principal's roles, so the key can
 * never exceed what the principal itself may do.
 */
export function ServicePrincipalKeyAction({ userId }: ServicePrincipalKeyActionProps) {
  const { t } = useTranslation('security');
  const [formOpen, setFormOpen] = useState(false);
  const [created, setCreated] = useState<CreateAPIKeyResult | null>(null);
  const canManageKeys = usePermission(PERM.API_KEYS_MANAGE);

  return (
    <>
      {/* The route needs both grants. The gate names users.manage; a caller
          who has it but not api_keys.manage still sees the button disabled. */}
      <Button
        permission={PERM.USERS_MANAGE}
        variant="outline"
        size="sm"
        disabled={!canManageKeys}
        onClick={() => setFormOpen(true)}
      >
        <IconKey className="mr-1 size-3.5" />
        {t('apiKeys.createKeyForPrincipal')}
      </Button>

      <APIKeyFormDialog
        open={formOpen}
        onOpenChange={setFormOpen}
        existing={null}
        principalId={userId}
        onCreated={(result) => {
          setFormOpen(false);
          setCreated(result);
        }}
      />
      {created && (
        <APIKeyTokenDialog
          open
          onOpenChange={(next) => {
            if (!next) setCreated(null);
          }}
          keyResult={created}
        />
      )}
    </>
  );
}
