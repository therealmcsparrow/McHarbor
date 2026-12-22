// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconKey } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Tooltip, TooltipContent, TooltipTrigger } from '@resources/components/ui/Tooltip';
import { TooltipFocusTarget } from '@resources/components/ui/TooltipFocusTarget';
import { PERM } from '@core/auth/permissionKeys';
import { useAllPermissions } from '@core/auth/usePermission';
import type { CreateAPIKeyResult } from '../hooks/useAPIKeys';
import { ON_BEHALF_SUDO_SCOPE, useAllowOnBehalf, useOnBehalfStatus } from '../hooks/useOnBehalfKeys';
import { APIKeyTokenDialog } from './APIKeyTokenDialog';
import { OnBehalfKeyDialog } from './OnBehalfKeyDialog';
import { StopOnBehalfDialog } from './StopOnBehalfDialog';
import { WorkloadStepUpDialog } from './WorkloadStepUpDialog';

type OnBehalfKeysPanelProps = {
  /** The service principal. */
  userId: string;
};

type Pending = 'allow' | 'stop' | 'create';

/**
 * On a service principal's page: whether it may hold on-behalf approval keys (the Home Assistant
 * flow), the switch an admin flips after a step-up, and, only once allowed, "Create API key".
 */
export function OnBehalfKeysPanel({ userId }: OnBehalfKeysPanelProps) {
  const { t } = useTranslation('security');
  const allowed = useAllPermissions([PERM.USERS_MANAGE, PERM.API_KEYS_MANAGE]);
  const { data: flag } = useOnBehalfStatus(userId, allowed);
  const allow = useAllowOnBehalf(userId);
  const [stepUpFor, setStepUpFor] = useState<Pending | null>(null);
  const [active, setActive] = useState<Pending | null>(null);
  const [created, setCreated] = useState<CreateAPIKeyResult | null>(null);
  const stepUpUntil = useRef(0);

  const run = (action: Pending) => {
    if (action === 'allow') allow.mutate();
    else setActive(action);
  };
  const request = (action: Pending) => {
    if (Date.now() < stepUpUntil.current) run(action);
    else setStepUpFor(action);
  };

  if (!allowed) {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <TooltipFocusTarget>
            <Button variant="outline" size="sm" disabled aria-disabled>
              <IconKey className="mr-1 size-3.5" />
              {t('onBehalf.title')}
            </Button>
          </TooltipFocusTarget>
        </TooltipTrigger>
        <TooltipContent>
          {t('apiKeys.createKeyForPrincipalRequires', {
            usersManage: PERM.USERS_MANAGE,
            apiKeysManage: PERM.API_KEYS_MANAGE,
          })}
        </TooltipContent>
      </Tooltip>
    );
  }
  if (!flag) return null;

  return (
    <section className="w-full space-y-2 rounded-md border border-border p-3" aria-label={t('onBehalf.title')}>
      <div className="text-sm font-medium">{t('onBehalf.title')}</div>
      <p className="text-xs text-muted-foreground">
        {!flag.eligible ? t('onBehalf.notEligible') : flag.enabled ? t('onBehalf.enabled') : t('onBehalf.disabled')}
      </p>
      {flag.eligible && (
        <div className="flex flex-wrap gap-2">
          {flag.enabled ? (
            <>
              <Button permission={PERM.APPROVALS_DECIDE} size="sm" variant="outline" onClick={() => request('create')}>
                <IconKey className="mr-1 size-3.5" />
                {t('apiKeys.createKeyForPrincipal')}
              </Button>
              <Button size="sm" variant="outline" onClick={() => request('stop')}>
                {t('onBehalf.stop')}
              </Button>
            </>
          ) : (
            <Button
              permission={PERM.APPROVALS_DECIDE}
              size="sm"
              variant="outline"
              disabled={allow.isPending}
              onClick={() => request('allow')}
            >
              {t('onBehalf.allow')}
            </Button>
          )}
        </div>
      )}

      <WorkloadStepUpDialog
        open={stepUpFor !== null}
        onOpenChange={(next) => !next && setStepUpFor(null)}
        scope={ON_BEHALF_SUDO_SCOPE}
        description={t('onBehalf.stepUpDescription')}
        permission={PERM.USERS_MANAGE}
        onConfirmed={() => {
          stepUpUntil.current = Date.now() + 4 * 60_000;
          if (stepUpFor) run(stepUpFor);
          setStepUpFor(null);
        }}
      />
      <OnBehalfKeyDialog
        userId={userId}
        open={active === 'create'}
        onOpenChange={(next) => !next && setActive(null)}
        onCreated={(result) => {
          setActive(null);
          setCreated(result);
        }}
      />
      <StopOnBehalfDialog
        userId={userId}
        open={active === 'stop'}
        onOpenChange={(next) => !next && setActive(null)}
        onSuccess={() => setActive(null)}
      />
      {created && <APIKeyTokenDialog open onOpenChange={(next) => !next && setCreated(null)} keyResult={created} />}
    </section>
  );
}
